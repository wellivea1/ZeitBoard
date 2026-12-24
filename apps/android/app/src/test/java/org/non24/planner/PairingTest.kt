package org.non24.planner

import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.qrcode.QRCodeWriter
import java.io.File
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.nio.ByteBuffer
import kotlin.concurrent.thread
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.non24.planner.data.NetworkServerSearch
import org.non24.planner.data.PairingCode
import org.non24.planner.data.PairingException
import org.non24.planner.data.PairingLink
import org.non24.planner.data.ServerPlace
import org.non24.planner.data.parseServerAddress
import org.non24.planner.data.string
import org.non24.planner.ui.QrCodeReader

class PairingTest {
    private fun shared(path: String): File =
        generateSequence(File("").absoluteFile) { it.parentFile }.map { File(it, "testdata/$path") }.first { it.isFile }

    /** The computer works its codes out in Go. Both read this file. */
    @Test
    fun `the phone and the computer agree on codes`() {
        val vectors = Json.parseToJsonElement(shared("pairing/codes.json").readText()).jsonObject.getValue("vectors").jsonArray.map { it.jsonObject }
        assertTrue(vectors.size >= 3)
        for (vector in vectors) {
            val code = PairingCode.parse(vector.string("code"))
            assertTrue("${vector.string("code")} for its own certificate", code.madeFor(vector.string("certificate").toByteArray()))
            assertFalse("${vector.string("code")} for another", code.madeFor("yet another certificate".toByteArray()))
        }
    }

    @Test
    fun `a code is read as people type it`() {
        for (typed in listOf("000G40R49SRMEEWC", "000g 40r4 9srm eewc", " OOOG-4OR4-9SRM-EEWC\n")) {
            assertEquals("000G40R49SRMEEWC", PairingCode.parse(typed).toString())
        }
        assertEquals("1111111111111111", PairingCode.parse("iIlL1111 1111 1111").toString())
        for (typed in listOf("", "K7QM", "000G40R49SRMEEWCC", "000G40R49SRMEEWU", "https://example.test")) {
            assertThrows(typed, PairingException::class.java) { PairingCode.parse(typed) }
        }
    }

    @Test
    fun `a QR Code says where the computer is`() {
        val link = PairingLink.parse("ZEITBOARD:1/000G40R49SRMEEWC/47116/192.168.1.24/HOME-PC.LOCAL")
        assertEquals("000G40R49SRMEEWC", link.code.toString())
        assertEquals(47116, link.port)
        assertEquals(listOf("192.168.1.24", "home-pc.local"), link.hosts)
        assertEquals(emptyList<String>(), PairingLink.parse("000G 40R4 9SRM EEWC").hosts)
        for (scanned in listOf(
            "https://github.com/wellivea1/ZeitBoard/releases/latest", "ZEITBOARD:2/000G40R49SRMEEWC/1/A", "ZEITBOARD:1/000G40R49SRMEEWC",
            "ZEITBOARD:1/000G40R49SRMEEWC/0/A", "ZEITBOARD:1/000G40R49SRMEEWC/1/A:B", "ZEITBOARD:1/000G40R49SRMEEWC/1/1.2.3", "ZEITBOARD:1/000G40R49SRMEEWC/1/A/B/C/D/E",
        )) assertThrows(scanned, PairingException::class.java) { PairingLink.parse(scanned) }
        assertFalse(PairingLink.isOne("https://github.com/wellivea1/ZeitBoard/releases/latest"))
        assertEquals(listOf("zeitboard.example.com"), PairingLink.parse("000G40R49SRMEEWC").at("https://ZeitBoard.example.com/").hosts)
    }

    @Test
    fun `an address is read as people type it`() {
        assertEquals("192.168.1.40" to 47115, parseServerAddress(" 192.168.1.40 "))
        assertEquals("zeitboard.example.com" to 443, parseServerAddress("https://zeitboard.example.com:443/"))
        for (typed in listOf("", "http://shelf", "a b", "shelf/path", "shelf:0", "shelf:x", "user@shelf", "999.1.1.1", "[::1]")) {
            assertThrows(typed, PairingException::class.java) { parseServerAddress(typed) }
        }
    }

    /** Drawn by the computer's own code in the shape its window draws, and read by the phone's reader. */
    @Test
    fun `the phone reads the QR Code that the computer draws`() {
        val drawn = Json.parseToJsonElement(shared("pairing/qr-code.json").readText()).jsonObject
        val size = drawn.getValue("size").toString().toInt()
        val scale = 6
        val side = (size + 8) * scale
        val pixels = IntArray(side * side) { WHITE }
        for (run in Regex("M(\\d+) (\\d+)h(\\d+)v1h-\\d+z").findAll(drawn.string("path"))) {
            val (x, y, wide) = run.destructured.toList().map(String::toInt)
            for (row in (y + 4) * scale until (y + 5) * scale) for (column in (x + 4) * scale until (x + 4 + wide) * scale) pixels[row * side + column] = BLACK
        }
        assertEquals(drawn.string("text"), QrCodeReader().read(RGBLuminanceSource(side, side, pixels)))
        assertNull(QrCodeReader().read(RGBLuminanceSource(side, side, IntArray(side * side) { WHITE })))
    }

    @Test
    fun `another QR Code in view is not taken for ZeitBoard's`() {
        val other = QRCodeWriter().encode("https://example.test/menu", BarcodeFormat.QR_CODE, 300, 300, mapOf(EncodeHintType.MARGIN to 4))
        val pixels = IntArray(300 * 300) { if (other[it % 300, it / 300]) BLACK else WHITE }
        val read = requireNotNull(QrCodeReader().read(RGBLuminanceSource(300, 300, pixels)))
        assertFalse(PairingLink.isOne(read))
    }

    /** One computer answers as core/pairing does, and others say things that are no answer. */
    @Test
    fun `computers on the network are found by their answer`() {
        DatagramSocket(0, InetAddress.getLoopbackAddress()).use { server ->
            server.soTimeout = 3_000
            thread(isDaemon = true) {
                runCatching {
                    while (true) {
                        val asked = DatagramPacket(ByteArray(64), 64).also(server::receive)
                        val question = asked.data.copyOf(asked.length)
                        check(question.copyOf(11).toString(Charsets.US_ASCII) == "ZEITBOARD?1" && question.size == 19)
                        val nonce = question.copyOfRange(11, 19)
                        fun answer(mark: String, of: ByteArray, port: Int) = ByteBuffer.allocate(29).put(mark.toByteArray()).put(of)
                            .putShort(port.toShort()).put(ByteArray(8) { (it * 17).toByte() }).array()
                        for (reply in listOf("noise".toByteArray(), answer("ZEITBOARD!2", nonce, 1), answer("ZEITBOARD!1", ByteArray(8), 2), answer("ZEITBOARD!1", nonce, 47116))) {
                            server.send(DatagramPacket(reply, reply.size, asked.socketAddress))
                        }
                    }
                }
            }
            val search = NetworkServerSearch(waitMillis = 500, everyone = { listOf(InetSocketAddress(server.localAddress, server.localPort)) })
            assertEquals(listOf(ServerPlace("127.0.0.1", 47116, "0011223344556677")), search.ask())
        }
        assertEquals(emptyList<ServerPlace>(), NetworkServerSearch(waitMillis = 100, everyone = { emptyList() }).ask())
    }

    private companion object {
        const val WHITE = 0xFFFFFF
        const val BLACK = 0
    }
}
