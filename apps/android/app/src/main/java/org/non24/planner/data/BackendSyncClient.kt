package org.non24.planner.data

import java.net.HttpURLConnection
import javax.net.ssl.HttpsURLConnection
import java.net.URI
import java.net.URL
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put

/** What a server tells a device it lets in. */
data class JoinedServer(
    val deviceId: String,
    val token: String,
    val serverId: String,
    val serverName: String,
    /** The home time zone, when the computer that made the code said it. */
    val homeZoneId: String?,
)

interface BackendSyncClient {
    /** Spends a code on this phone (ADR-0090). */
    suspend fun join(server: SyncServer, code: PairingCode, label: String): Result<JoinedServer>

    /** Has the server forget this phone. */
    suspend fun leave(server: SyncServer, token: String, deviceId: String): Result<Unit> = Result.success(Unit)

    suspend fun push(server: SyncServer, token: String, records: List<OutboxRecord>): Result<List<String>>

    suspend fun pull(server: SyncServer, token: String, since: Long): Result<PullPage>

    suspend fun companion(server: SyncServer, token: String): Result<JsonObject>

    suspend fun sleepReview(server: SyncServer, token: String, observationId: String): Result<JsonObject>

    /** The time-request notice feed after a cursor, or "latest" for its head. */
    suspend fun notifications(server: SyncServer, token: String, after: String): Result<JsonObject> =
        Result.failure(UnsupportedOperationException("This client does not read notices."))
}

class BackendSyncException(val status: Int, message: String) : Exception(message)

const val SYNC_BATCH_LIMIT = 100
internal const val MAX_SYNC_RESPONSE_BYTES = 64 * 1024

/** Credentials, query strings and fragments never belong in configuration. */
internal fun normalizeSyncUrl(value: String): String {
    val uri = URI(value.trim())
    val host = uri.host?.lowercase() ?: error("Enter the server's HTTPS address.")
    val protocol = uri.scheme?.lowercase()
    require(protocol == "https" || (protocol == "http" && host in setOf("localhost", "127.0.0.1", "[::1]"))) {
        "The address has to start with https://."
    }
    require(uri.rawUserInfo == null && uri.rawQuery == null && uri.rawFragment == null && uri.port in -1..65535) {
        "Use a server address without credentials, a query or a fragment."
    }
    require(uri.port != 0 && uri.normalize().rawPath == uri.rawPath) { "Enter a valid server address." }
    require(uri.path.orEmpty().split('/').none { it == "." || it == ".." }) { "Enter a valid server path." }
    val port = if ((protocol == "https" && uri.port == 443) || (protocol == "http" && uri.port == 80)) -1 else uri.port
    return "$protocol://$host" + (if (port == -1) "" else ":$port") + uri.rawPath.orEmpty().trimEnd('/')
}

/** Cancellation is control flow; never turn a stopped worker into a retryable failure. */
internal suspend fun <T> syncResult(block: suspend () -> T): Result<T> = try {
    Result.success(block())
} catch (cancelled: CancellationException) {
    throw cancelled
} catch (error: Exception) {
    Result.failure(error)
}

internal fun JsonObject.string(name: String): String =
    (get(name) as? JsonPrimitive)?.takeIf { it.isString }?.content
        ?: throw BackendSyncException(200, "The server returned an invalid response.")

class HttpBackendSyncClient(
    private val connectTimeoutMillis: Int = 15_000,
    private val readTimeoutMillis: Int = 30_000,
    private val openConnection: (URL) -> HttpURLConnection = { it.openConnection() as HttpURLConnection },
) : BackendSyncClient {
    override suspend fun sleepReview(server: SyncServer, token: String, observationId: String): Result<JsonObject> = syncResult {
        require(validSyncId(observationId))
        request(server, "/v1/sleep/$observationId/review", token, null, 256 * 1024).also { require(parseSleepReview(it).observationId == observationId) }
    }

    override suspend fun pull(server: SyncServer, token: String, since: Long): Result<PullPage> = syncResult {
        require(since >= 0)
        try {
            parsePullPage(request(server, "/v1/sync/pull?since=$since&limit=$SYNC_PULL_LIMIT", token, null, 8 * 1024 * 1024), since)
        } catch (error: BackendSyncException) {
            if (error.status == 409) throw SyncServerResetException()
            throw error
        }
    }

    override suspend fun notifications(server: SyncServer, token: String, after: String): Result<JsonObject> = syncResult {
        require(after == "latest" || (after.toLongOrNull() ?: -1) >= 0)
        request(server, "/v1/notifications?after=$after", token, null, TimeRequestNotifier.FEED_LIMIT_BYTES)
            .also { parseNotificationFeed(it) }
    }

    override suspend fun companion(server: SyncServer, token: String): Result<JsonObject> = syncResult {
        request(server, "/v2/companion", token, null, 256 * 1024).also { parseCompanion(it) }
    }

    override suspend fun join(server: SyncServer, code: PairingCode, label: String): Result<JoinedServer> = syncResult {
        val body = buildJsonObject {
            put("code", code.toString())
            put("label", label)
            put("kind", "phone")
        }
        val response = try {
            request(server, "/v1/devices", null, body.toString())
        } catch (refused: BackendSyncException) {
            throw PairingException(when (refused.status) {
                403 -> "That code no longer works. Each works once, for ten minutes. Use the one shown now."
                429 -> "That was too many wrong codes. Wait ten minutes, then try the one shown then."
                else -> "That computer runs another version of ZeitBoard. Update both, then try again."
            })
        }
        require(response.string("schema_version") == "v1") { "The server uses another contract." }
        val self = response.getValue("server").jsonObject
        JoinedServer(
            deviceId = response.string("deviceId"),
            token = response.string("token").also {
                require(it.isNotBlank() && it.length <= 4096 && it.none(Char::isISOControl)) { "The server gave no valid token." }
            },
            serverId = self.string("id"),
            serverName = self.string("name"),
            homeZoneId = (response["homeZoneId"] as? JsonPrimitive)?.takeIf { it.isString }?.content?.takeIf(String::isNotBlank),
        )
    }

    override suspend fun leave(server: SyncServer, token: String, deviceId: String): Result<Unit> = syncResult {
        require(validSyncId(deviceId))
        request(server, "/v1/devices/$deviceId/revoke", token, "{}")
        Unit
    }

    override suspend fun push(server: SyncServer, token: String, records: List<OutboxRecord>): Result<List<String>> =
        syncResult {
            if (records.isEmpty()) return@syncResult emptyList()
            require(records.size <= SYNC_BATCH_LIMIT)
            val body = buildJsonObject {
                put("schema_version", SyncContract.SCHEMA_VERSION)
                put("records", buildJsonArray {
                    records.forEach { record ->
                        add(buildJsonObject {
                            put("recordId", record.recordId)
                            put("kind", record.kind)
                            put("createdAt", record.createdAt.toString())
                            put("payload", Json.parseToJsonElement(record.payload).jsonObject)
                        })
                    }
                })
            }
            val response = request(server, "/v1/sync/push", token, body.toString())
            val accepted = response["accepted"]?.jsonPrimitive?.takeUnless { it.isString }?.intOrNull
            val cursor = response["cursor"]?.jsonPrimitive?.takeUnless { it.isString }?.longOrNull
            require(response.string("schema_version") == SyncContract.SCHEMA_VERSION &&
                accepted != null && accepted in 0..records.size && cursor != null && cursor >= 0) {
                "The server returned an invalid upload acknowledgment."
            }
            // Append is atomic. Accepted counts newly inserted rows only, so zero
            // is valid when retrying an already committed batch.
            records.map { it.recordId }
        }

    private suspend fun request(server: SyncServer, path: String, token: String?, body: String?, responseLimit: Int = MAX_SYNC_RESPONSE_BYTES): JsonObject =
        withContext(Dispatchers.IO) {
            val bytes = body?.toByteArray(Charsets.UTF_8) ?: byteArrayOf()
            require(bytes.size <= 1024 * 1024) { "The upload exceeds the server's request limit." }
            val connection = openConnection(URL(normalizeSyncUrl(server.baseUrl) + path))
            try {
                server.certificate?.let { certificate ->
                    if (connection is HttpsURLConnection) ServerTrust.apply(connection, certificate)
                }
                connection.requestMethod = if (body == null) "GET" else "POST"
                connection.instanceFollowRedirects = false
                connection.connectTimeout = connectTimeoutMillis
                connection.readTimeout = readTimeoutMillis
                connection.doOutput = body != null
                connection.setRequestProperty("Content-Type", "application/json")
                connection.setRequestProperty("Accept", "application/json")
                if (token != null) connection.setRequestProperty("Authorization", "Bearer $token")
                if (body != null) {
                    connection.setFixedLengthStreamingMode(bytes.size)
                    connection.outputStream.use { it.write(bytes) }
                }
                val status = connection.responseCode
                if (status !in 200..299) throw BackendSyncException(status, describe(status))
                val response = connection.inputStream.use { stream ->
                    val output = java.io.ByteArrayOutputStream()
                    val buffer = ByteArray(8192)
                    while (true) {
                        val count = stream.read(buffer, 0, minOf(buffer.size, responseLimit + 1 - output.size()))
                        if (count < 0) break
                        output.write(buffer, 0, count)
                        require(output.size() <= responseLimit) { "The server response exceeds the size limit." }
                    }
                    output.toByteArray()
                }
                Json.parseToJsonElement(response.toString(Charsets.UTF_8)).jsonObject
            } finally {
                connection.disconnect()
            }
        }

    private fun describe(status: Int): String = when (status) {
        401, 403 -> "This phone was removed there. Connect it again with a new code."
        409 -> "Something recorded here clashes with what your computer has. It stays on this phone."
        404 -> "Your computer runs an older ZeitBoard. Update it."
        413 -> "That was more than your computer takes at once."
        429 -> "Your computer is busy. Try again in a minute."
        in 300..399 -> "That address leads somewhere else. Connect this phone again with a new code."
        in 500..599 -> "Your computer ran into a problem. Try again in a while."
        else -> "Your computer refused that."
    }
}
