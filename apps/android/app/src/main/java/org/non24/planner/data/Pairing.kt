package org.non24.planner.data

import java.security.MessageDigest
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

// Connecting this phone to the owner's computer with a code used once
// (ADR-0090). core/pairing does the same in Go, and both read
// testdata/pairing/codes.json, so neither can drift from the other.

/** Something about connecting that the person can put right, in a sentence. */
class PairingException(message: String) : Exception(message)

/** The first port a server answers on; it takes one of the next when that one is in use. */
const val SERVER_PORT = 47115
const val LAST_SERVER_PORT = 47117

private const val ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ" // Without I, L, O and U.
private const val SECRET_BYTES = 5
private const val CHECK_BYTES = 5
private const val CODE_LENGTH = (SECRET_BYTES + CHECK_BYTES) * 8 / 5
private const val NOT_A_CODE = "That is not a ZeitBoard code. It has sixteen letters and digits."

/**
 * Sixteen characters. Half is a secret; the other half says which certificate
 * the code was made for, in a way only someone who knows the secret can work
 * out. So a computer in between, with a certificate of its own, is found out
 * before it is told anything.
 */
class PairingCode private constructor(private val text: String) {
    override fun toString(): String = text

    /** Whether the server showing this certificate, in DER, is the one the code is for. */
    fun madeFor(certificate: ByteArray): Boolean {
        val raw = decode(text)
        val secret = raw.copyOf(SECRET_BYTES)
        val mac = Mac.getInstance("HmacSHA256").run {
            init(SecretKeySpec(secret, algorithm))
            update("zeitboard-pairing-1\u0000".toByteArray(Charsets.US_ASCII))
            doFinal(MessageDigest.getInstance("SHA-256").digest(certificate))
        }
        return MessageDigest.isEqual(raw.copyOfRange(SECRET_BYTES, raw.size), mac.copyOf(CHECK_BYTES))
    }

    companion object {
        /** Reads a code as people type it: in any case, with spaces, and with letters it never has. */
        fun parse(typed: String): PairingCode {
            val clean = typed.uppercase().filterNot { it.isWhitespace() || it == '-' || it == '\u00a0' }
                .replace('O', '0').replace('I', '1').replace('L', '1')
            if (clean.length != CODE_LENGTH || clean.any { it !in ALPHABET }) throw PairingException(NOT_A_CODE)
            return PairingCode(clean)
        }

        private fun decode(text: String): ByteArray {
            var bits = java.math.BigInteger.ZERO
            for (character in text) bits = bits.shiftLeft(5).or(ALPHABET.indexOf(character).toBigInteger())
            return ByteArray(text.length * 5 / 8) { index -> bits.shiftRight((text.length * 5 / 8 - 1 - index) * 8).toByte() }
        }
    }
}

/** What a QR Code held: the code, and where the server is. A typed code has no place. */
data class PairingLink(val code: PairingCode, val port: Int = SERVER_PORT, val hosts: List<String> = emptyList()) {
    companion object {
        private const val PREFIX = "ZEITBOARD:1/"
        private const val MAX_HOSTS = 4

        fun parse(scanned: String): PairingLink {
            val text = scanned.trim().uppercase()
            if (!text.startsWith(PREFIX)) return PairingLink(PairingCode.parse(text))
            val parts = text.removePrefix(PREFIX).split('/')
            val port = parts.getOrNull(1)?.toIntOrNull()
            val hosts = parts.drop(2).map(String::lowercase)
            if (port == null || port !in 1..65535 || hosts.isEmpty() || hosts.size > MAX_HOSTS || !hosts.all(::validHost)) {
                throw PairingException(NOT_A_CODE)
            }
            return PairingLink(PairingCode.parse(parts[0]), port, hosts)
        }

        /** Whether this is a QR Code of ZeitBoard's at all; a camera sees many others. */
        fun isOne(scanned: String): Boolean = scanned.trim().uppercase().startsWith(PREFIX)
    }

    /** The same code for a server at an address someone typed. */
    fun at(typed: String): PairingLink {
        val (host, port) = parseServerAddress(typed)
        return copy(port = port, hosts = listOf(host))
    }
}

/** Where a server is, as people type it: with a port or without, and with or without "https://". */
internal fun parseServerAddress(typed: String): Pair<String, Int> {
    val invalid = PairingException("Enter your server's address, such as zeitboard.example.com or 192.168.1.40.")
    val address = typed.trim().lowercase().removePrefix("https://").removeSuffix("/")
    val host = address.substringBefore(':')
    val port = if (':' in address) address.substringAfter(':').toIntOrNull() ?: throw invalid else SERVER_PORT
    if (!validHost(host) || port !in 1..65535) throw invalid
    return host to port
}

private val number = Regex("[0-9.]+")
private val label = Regex("[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?", RegexOption.IGNORE_CASE)

/** An IPv4 address or a name of plain labels, and nothing that could turn into another kind of address. */
private fun validHost(host: String): Boolean = when {
    host.isEmpty() || host.length > 253 -> false
    number.matches(host) -> host.split('.').let { parts -> parts.size == 4 && parts.all { it.toIntOrNull() in 0..255 && it.length <= 3 } }
    else -> host.split('.').all(label::matches)
}
