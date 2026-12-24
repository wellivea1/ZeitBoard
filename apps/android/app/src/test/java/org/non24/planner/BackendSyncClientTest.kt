package org.non24.planner

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.net.HttpURLConnection
import javax.net.ssl.HttpsURLConnection
import java.net.URL
import java.time.Instant
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.*
import org.junit.Test
import org.non24.planner.data.HttpBackendSyncClient
import org.non24.planner.data.JoinedServer
import org.non24.planner.data.MAX_SYNC_RESPONSE_BYTES
import org.non24.planner.data.OutboxRecord
import org.non24.planner.data.PairingCode
import org.non24.planner.data.PairingException
import org.non24.planner.data.normalizeSyncUrl
import org.non24.planner.data.SyncServer
import org.non24.planner.data.SyncServerResetException

class BackendSyncClientTest {
    @Test
    fun `a pull cursor beyond restored history requests reenrollment`() = runTest {
        val connection = Connection("", 409)
        val client = HttpBackendSyncClient(openConnection = { connection })
        assertTrue(client.pull(SyncServer("https://synthetic.test"), "synthetic-token", 42).exceptionOrNull() is SyncServerResetException)
        assertTrue(connection.closed)
    }
    private class Connection(val response: String, private val status: Int = 200) : HttpURLConnection(URL("https://synthetic.test")) {
        val body = ByteArrayOutputStream()
        var closed = false
        override fun connect() = Unit
        override fun disconnect() { closed = true }
        override fun usingProxy() = false
        override fun getOutputStream() = body
        override fun getInputStream() = ByteArrayInputStream(response.toByteArray(Charsets.UTF_8))
        override fun getResponseCode() = status
    }

    private val record = OutboxRecord("hc-synthetic", "observation", Instant.EPOCH, Instant.EPOCH, "{}")

    private class SecureConnection(private val response: String) : HttpsURLConnection(URL("https://synthetic.test")) {
        override fun connect() = Unit
        override fun disconnect() = Unit
        override fun usingProxy() = false
        override fun getOutputStream() = ByteArrayOutputStream()
        override fun getInputStream() = ByteArrayInputStream(response.toByteArray())
        override fun getResponseCode() = 200
        override fun getCipherSuite() = "synthetic"
        override fun getLocalCertificates() = null
        override fun getServerCertificates() = emptyArray<java.security.cert.Certificate>()
    }

    private val code = PairingCode.parse("000G40R49SRMEEWC")
    private val joined = """{"schema_version":"v1","deviceId":"device_1","token":"synthetic-token","server":{"id":"0011223344556677","name":"SHELF","version":"0.1.0"},"homeZoneId":"America/New_York"}"""

    // ADR-0090: exactly the certificate the code was made for, and no other.
    @Test
    fun `a server is held to the certificate it was joined with`() = runTest {
        val certificate = requireNotNull(javaClass.classLoader?.getResourceAsStream("certificates/owner.pem")).use { it.readBytes().toString(Charsets.US_ASCII) }
        val held = SecureConnection(joined)
        assertTrue(HttpBackendSyncClient(openConnection = { held }).join(SyncServer("https://synthetic.test", certificate), code, "phone").isSuccess)
        assertNotSame(HttpsURLConnection.getDefaultSSLSocketFactory(), held.sslSocketFactory)
        assertNotSame(HttpsURLConnection.getDefaultHostnameVerifier(), held.hostnameVerifier)
        // One with a public name is left to the system.
        val named = SecureConnection(joined)
        assertTrue(HttpBackendSyncClient(openConnection = { named }).join(SyncServer("https://synthetic.test"), code, "phone").isSuccess)
        assertSame(HttpsURLConnection.getDefaultSSLSocketFactory(), named.sslSocketFactory)
    }

    @Test
    fun `joining sends the code once and reads who let the phone in`() = runTest {
        val connection = Connection(joined)
        val client = HttpBackendSyncClient(openConnection = { connection })
        assertEquals(
            JoinedServer("device_1", "synthetic-token", "0011223344556677", "SHELF", "America/New_York"),
            client.join(SyncServer("https://synthetic.test"), code, "Pixel \"10\"").getOrThrow(),
        )
        val request = Json.parseToJsonElement(connection.body.toString("UTF-8")).jsonObject
        assertEquals(setOf("code", "label", "kind"), request.keys)
        assertEquals("000G40R49SRMEEWC", request.getValue("code").jsonPrimitive.content)
        assertEquals("Pixel \"10\"", request.getValue("label").jsonPrimitive.content)
        assertEquals("phone", request.getValue("kind").jsonPrimitive.content)
        assertFalse(connection.instanceFollowRedirects)
        assertTrue(connection.closed)
    }

    @Test
    fun `a refusal says what to do about it`() = runTest {
        for ((status, words) in mapOf(403 to "no longer works", 429 to "Wait ten minutes", 404 to "Update both")) {
            val failure = HttpBackendSyncClient(openConnection = { Connection("", status) }).join(SyncServer("https://synthetic.test"), code, "phone").exceptionOrNull()
            assertTrue("$status said ${failure?.message}", failure is PairingException && words in failure.message.orEmpty())
        }
    }

    @Test
    fun `duplicate acknowledgment with zero new rows still acknowledges the full atomic batch`() = runTest {
        val connection = Connection("""{"schema_version":"v1","cursor":5,"accepted":0}""")
        val client = HttpBackendSyncClient(openConnection = { connection })
        assertEquals(listOf(record.recordId), client.push(SyncServer("https://synthetic.test"), "synthetic-token", listOf(record)).getOrNull())
        assertEquals("Bearer synthetic-token", connection.getRequestProperty("Authorization"))
    }

    @Test
    fun `HTML empty malformed and incompatible responses never acknowledge an upload`() = runTest {
        for (body in listOf("", "<html>proxy login</html>", "{}",
            """{"schema_version":"unsupported","cursor":1,"accepted":1}""",
            """{"schema_version":"v1","cursor":-1,"accepted":1}""",
            """{"schema_version":"v1","cursor":1,"accepted":2}""")) {
            val client = HttpBackendSyncClient(openConnection = { Connection(body) })
            assertTrue(client.push(SyncServer("https://synthetic.test"), "synthetic-token", listOf(record)).isFailure)
        }
    }

    @Test
    fun `redirects cannot carry enrollment or bearer credentials to another destination`() = runTest {
        val connection = Connection("", 302)
        val client = HttpBackendSyncClient(openConnection = { connection })
        assertTrue(client.push(SyncServer("https://synthetic.test"), "synthetic-token", listOf(record)).isFailure)
        assertFalse(connection.instanceFollowRedirects)
        assertTrue(connection.closed)
    }

    @Test
    fun `oversize server response fails within the bounded buffer`() = runTest {
        val connection = Connection(" ".repeat(MAX_SYNC_RESPONSE_BYTES + 2))
        val client = HttpBackendSyncClient(openConnection = { connection })
        assertTrue(client.join(SyncServer("https://synthetic.test"), code, "phone").isFailure)
        assertTrue(connection.closed)
    }

    @Test
    fun `only secure URLs and true device loopback are accepted`() {
        assertEquals("https://synthetic.test/api", normalizeSyncUrl(" https://SYNTHETIC.test:443/api/ "))
        assertEquals("http://127.0.0.1:8765", normalizeSyncUrl("http://127.0.0.1:8765/"))
        for (address in listOf("http://10.0.2.2", "http://192.168.1.2", "ftp://localhost", "https://user:secret@synthetic.test", "https://synthetic.test?secret=abc", "https://synthetic.test#fragment", "https://synthetic.test/../other")) {
            assertTrue(runCatching { normalizeSyncUrl(address) }.isFailure)
        }
    }
}
