package org.non24.planner.data

import android.annotation.SuppressLint
import java.io.ByteArrayInputStream
import java.security.cert.CertificateException
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.util.Base64
import java.util.concurrent.ConcurrentHashMap
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.HttpsURLConnection
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocketFactory
import javax.net.ssl.X509TrustManager

/**
 * The owner's server: its address, and the one certificate it is known by
 * (ADR-0090). Without one, the system checks it by its public name.
 */
data class SyncServer(val baseUrl: String, val certificate: String? = null)

/**
 * Knowing the owner's own server again. It makes its own certificate, and
 * joining it by a code says which one that is. From then on that very
 * certificate is trusted at whatever address, and nothing else is.
 */
internal object ServerTrust {
    private class Kept(val factory: SSLSocketFactory, val verifier: HostnameVerifier)

    private val kept = ConcurrentHashMap<String, Kept>()

    fun encode(certificate: X509Certificate): String =
        "-----BEGIN CERTIFICATE-----\n" +
            Base64.getMimeEncoder(64, "\n".toByteArray()).encodeToString(certificate.encoded) +
            "\n-----END CERTIFICATE-----\n"

    fun decode(pem: String): X509Certificate =
        CertificateFactory.getInstance("X.509")
            .generateCertificate(ByteArrayInputStream(pem.toByteArray(Charsets.US_ASCII))) as X509Certificate

    /** Has a connection accept the kept certificate and no other. */
    fun apply(connection: HttpsURLConnection, pem: String) {
        val trust = kept.getOrPut(pem) {
            val certificate = decode(pem)
            Kept(
                SSLContext.getInstance("TLS").apply { init(null, arrayOf(OneCertificate(certificate)), null) }.socketFactory,
                // The certificate names no address, and needs none: this asks
                // whether it is the one, which is stricter than asking its name.
                { _, session -> runCatching { session.peerCertificates.first() == certificate }.getOrDefault(false) },
            )
        }
        connection.sslSocketFactory = trust.factory
        connection.hostnameVerifier = trust.verifier
    }
}

/** Trusts one certificate, compared whole. */
@SuppressLint("CustomX509TrustManager") // Stricter than the system's: exactly one passes.
internal class OneCertificate(private val certificate: X509Certificate) : X509TrustManager {
    override fun checkClientTrusted(chain: Array<out X509Certificate>, authType: String) =
        throw CertificateException("This phone is no server.")

    override fun checkServerTrusted(chain: Array<out X509Certificate>, authType: String) {
        if (chain.firstOrNull() != certificate) throw CertificateException("Another server answers at this address.")
    }

    override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
}
