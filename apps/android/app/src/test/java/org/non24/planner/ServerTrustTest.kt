package org.non24.planner

import java.security.cert.CertificateException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test
import org.non24.planner.data.OneCertificate
import org.non24.planner.data.ServerTrust

// Two made-up certificates for one name, of which only the public halves are
// kept (ADR-0090).
class ServerTrustTest {
    private fun certificate(name: String) = ServerTrust.decode(
        requireNotNull(javaClass.classLoader?.getResourceAsStream("certificates/$name")) { "missing $name" }.use { it.readBytes().toString(Charsets.US_ASCII) },
    )

    @Test
    fun `exactly one certificate is trusted, even among two with one name`() {
        val trust = OneCertificate(certificate("owner.pem"))
        trust.checkServerTrusted(arrayOf(certificate("owner.pem")), "ECDHE_ECDSA")
        for (chain in listOf(arrayOf(certificate("other.pem")), arrayOf(certificate("other.pem"), certificate("owner.pem")), emptyArray())) {
            assertThrows(CertificateException::class.java) { trust.checkServerTrusted(chain, "ECDHE_ECDSA") }
        }
    }

    @Test
    fun `a certificate is kept as it was shown`() {
        val shown = certificate("owner.pem")
        assertEquals(shown, ServerTrust.decode(ServerTrust.encode(shown)))
    }
}
