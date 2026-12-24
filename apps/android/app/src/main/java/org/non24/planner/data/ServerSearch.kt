package org.non24.planner.data

import android.annotation.SuppressLint
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.Inet4Address
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.NetworkInterface
import java.net.Socket
import java.net.SocketTimeoutException
import java.nio.ByteBuffer
import java.security.SecureRandom
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.concurrent.LinkedBlockingQueue
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory
import javax.net.ssl.X509TrustManager
import kotlin.concurrent.thread
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runInterruptible

// Finding the owner's computer (ADR-0090): from what a QR Code says, or by
// asking everyone on this network. A server answers with its port and a random
// name it gave itself, and nothing about the person.

/** Where a server may be, not yet known to be the right one. */
data class ServerPlace(val host: String, val port: Int, val serverId: String = "")

/** A place whose certificate says it is the right one. */
data class FoundServer(
    val place: ServerPlace,
    /** What to know it by, or null when the system vouches for its public name. */
    val certificate: String?,
    /** What it showed just now, to hold it to while joining. */
    val shown: String,
) {
    val url: String get() = "https://${place.host}:${place.port}"
}

interface ServerSearch {
    /** The server a code was made for, or null when none of them answers. */
    suspend fun forCode(link: PairingLink): FoundServer?

    /** Where a server this phone joined is now, or null. */
    suspend fun again(serverId: String, certificate: String): String?
}

class NetworkServerSearch(
    private val waitMillis: Long = 1_500,
    private val dialMillis: Int = 5_000,
    private val everyone: () -> List<InetSocketAddress> = ::broadcastAddresses,
) : ServerSearch {
    override suspend fun forCode(link: PairingLink): FoundServer? = runInterruptible(Dispatchers.IO) {
        firstOf(link.hosts.map { ServerPlace(it, link.port) }, link.code) ?: firstOf(ask(), link.code)
    }

    override suspend fun again(serverId: String, certificate: String): String? = runInterruptible(Dispatchers.IO) {
        val kept = ServerTrust.decode(certificate)
        ask().firstOrNull { it.serverId == serverId && certificates(it).firstOrNull() == kept }?.let { "https://${it.host}:${it.port}" }
    }

    /** Looks at every place at once, and takes the first that is the right one. */
    private fun firstOf(places: List<ServerPlace>, code: PairingCode): FoundServer? {
        val answers = LinkedBlockingQueue<Result<FoundServer?>>()
        places.forEach { place -> thread(isDaemon = true, name = "find-server") { answers.put(runCatching { look(place, code) }) } }
        repeat(places.size) { answers.take().getOrNull()?.let { return it } }
        return null
    }

    private fun look(place: ServerPlace, code: PairingCode): FoundServer? {
        val chain = certificates(place)
        val shown = chain.firstOrNull() ?: return null
        val vouched = isPublicName(place.host) && systemTrusts(place)
        if (!vouched && !code.madeFor(shown.encoded)) return null
        return ServerTrust.encode(shown).let { FoundServer(place, if (vouched) null else it, it) }
    }

    /** What a server shows, whoever it is. The connection ends there: it is told nothing. */
    private fun certificates(place: ServerPlace): List<X509Certificate> {
        val curious = Curious()
        val factory = SSLContext.getInstance("TLS").apply { init(null, arrayOf(curious), null) }.socketFactory
        runCatching { shakeHands(factory, place) }
        return curious.shown
    }

    private fun systemTrusts(place: ServerPlace): Boolean =
        runCatching { shakeHands(SSLSocketFactory.getDefault() as SSLSocketFactory, place) }.isSuccess

    private fun shakeHands(factory: SSLSocketFactory, place: ServerPlace) {
        Socket().use { plain ->
            plain.connect(InetSocketAddress(place.host, place.port), dialMillis)
            plain.soTimeout = dialMillis
            (factory.createSocket(plain, place.host, place.port, true) as SSLSocket).use { secure ->
                secure.sslParameters = secure.sslParameters.apply { endpointIdentificationAlgorithm = "HTTPS" }
                secure.startHandshake()
            }
        }
    }

    /** Asks everyone, three times because Wi-Fi drops a broadcast easily. */
    internal fun ask(): List<ServerPlace> {
        val nonce = ByteArray(NONCE).also(SecureRandom()::nextBytes)
        val question = QUESTION + nonce
        val found = LinkedHashMap<String, ServerPlace>()
        runCatching {
            DatagramSocket().use { socket ->
                socket.broadcast = true
                socket.soTimeout = 50
                val started = System.nanoTime()
                fun passed() = (System.nanoTime() - started) / 1_000_000
                var asked = 0
                val buffer = ByteArray(64)
                while (passed() < waitMillis) {
                    if (Thread.interrupted()) throw InterruptedException()
                    if (asked < 3 && passed() >= asked * waitMillis / 4) {
                        asked++
                        everyone().forEach { target -> runCatching { socket.send(DatagramPacket(question, question.size, target)) } }
                    }
                    val packet = DatagramPacket(buffer, buffer.size)
                    try {
                        socket.receive(packet)
                    } catch (_: SocketTimeoutException) {
                        continue
                    }
                    read(packet, nonce)?.let { found.putIfAbsent(it.serverId, it) }
                }
            }
        }.onFailure { if (it is InterruptedException) throw it }
        return found.values.toList()
    }

    private fun read(packet: DatagramPacket, nonce: ByteArray): ServerPlace? {
        val answer = packet.data.copyOf(packet.length)
        if (answer.size != ANSWER.size + NONCE + 2 + SERVER_ID) return null
        if (!answer.copyOf(ANSWER.size).contentEquals(ANSWER)) return null
        if (!answer.copyOfRange(ANSWER.size, ANSWER.size + NONCE).contentEquals(nonce)) return null
        val rest = ByteBuffer.wrap(answer, ANSWER.size + NONCE, 2 + SERVER_ID)
        val port = rest.short.toInt() and 0xffff
        val id = ByteArray(SERVER_ID).also(rest::get).joinToString("") { "%02x".format(it.toInt() and 0xff) }
        return packet.address.hostAddress?.takeIf { port != 0 }?.let { ServerPlace(it, port, id) }
    }

    /** Looks at a certificate and ends the connection there. */
    @SuppressLint("CustomX509TrustManager") // It trusts nothing: every handshake ends in it.
    private class Curious : X509TrustManager {
        @Volatile var shown: List<X509Certificate> = emptyList()

        override fun checkClientTrusted(chain: Array<out X509Certificate>, authType: String) = throw CertificateException()
        override fun checkServerTrusted(chain: Array<out X509Certificate>, authType: String) {
            shown = chain.toList()
            throw CertificateException("Only looking.")
        }
        override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
    }

    private companion object {
        val QUESTION = "ZEITBOARD?1".toByteArray(Charsets.US_ASCII)
        val ANSWER = "ZEITBOARD!1".toByteArray(Charsets.US_ASCII)
        const val NONCE = 8
        const val SERVER_ID = 8
    }
}

/** A certificate for an address, or for a name of the home network, is never public. */
private fun isPublicName(host: String): Boolean =
    '.' in host && !host.endsWith(".local") && host.any { it.isLetter() }

/** The broadcast address of each network this phone is on, on every port a server may have. */
private fun broadcastAddresses(): List<InetSocketAddress> {
    val networks = runCatching { NetworkInterface.getNetworkInterfaces().toList() }.getOrDefault(emptyList())
        .filter { runCatching { it.isUp && !it.isLoopback && !it.isPointToPoint }.getOrDefault(false) }
        .flatMap { it.interfaceAddresses }
        .filter { it.address is Inet4Address }
        .mapNotNull { it.broadcast }
    return (networks + InetAddress.getByName("255.255.255.255")).distinct()
        .flatMap { address -> (SERVER_PORT..LAST_SERVER_PORT).map { InetSocketAddress(address, it) } }
}
