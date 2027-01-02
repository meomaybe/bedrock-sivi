package com.bedrock.localbds.root

import android.content.Context
import android.util.Base64
import android.util.Log
import com.bedrock.localbds.core.DaemonStatus
import com.bedrock.localbds.core.FileOpResult
import com.bedrock.localbds.core.LogEntry
import com.bedrock.localbds.core.PackInfo
import com.bedrock.localbds.core.RemoteEntry
import com.bedrock.localbds.core.parseJsonObject
import com.bedrock.localbds.nativebridge.NativeBridge
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/**
 * Client for the privileged helper daemon `bds_rootd` (and optionally the
 * loader control socket directly).
 *
 * Transport: AF_UNIX SOCK_STREAM via `NativeBridge.nativeSocketExchange`
 * (JNI). Every request is authenticated with the per-install token stored in
 * the app's private files dir (root man daemon chowns the same token/socket).
 *
 * Candidate socket/token pairs tried in order:
 *   1. <filesDir>/rootd.sock + <filesDir>/rootd.token   (normal, SELinux-safe)
 *   2. /data/local/tmp/native_bds/run/rootd.sock (+token) (manual installs)
 */
class BdsRootClient(private val context: Context) {
    private val prefs = context.getSharedPreferences("bds_root_client", Context.MODE_PRIVATE)
    val localSocketFile: File = RootLauncher.localSocketFile(context)
    val localTokenFile: File = RootLauncher.localTokenFile(context)
    private val legacySocket = "${RootLauncher.BASE_DIR}/run/rootd.sock"
    private val legacyToken = "${RootLauncher.BASE_DIR}/run/rootd.token"

    sealed class TextReadResult {
        data class Ok(val text: String) : TextReadResult()
        object Missing : TextReadResult()
        data class Error(val message: String) : TextReadResult()
    }

    /** Result of LIST: entries == null means the request failed (error explains why). */
    data class ListResult(val entries: List<RemoteEntry>?, val error: String?)

    companion object {
        private const val TAG = "BdsRootClient"
        fun parseError(jo: JSONObject): String = jo.optString("error").ifEmpty { "unknown error" }

        /** rootd op_read/op_list reports a missing path as "stat: <strerror>" / "opendir: <strerror>". */
        internal fun isMissingPathError(err: String): Boolean {
            val isStatOrOpen = err.startsWith("stat: ") || err.startsWith("opendir: ")
            return isStatOrOpen && (err.contains("No such file") || err.contains("Not a directory"))
        }
    }

    @Volatile
    var lastSocketUsed: String = ""
        private set

    private fun readToken(file: File): String? = try {
        if (file.exists()) file.readText().trim().takeIf { it.isNotEmpty() } else null
    } catch (_: Exception) {
        null
    }

    private fun candidates(): List<Pair<String, String>> {
        val list = ArrayList<Pair<String, String>>()
        val localToken = ensureLocalToken(context)
        list.add(localSocketFile.absolutePath to localToken)
        val prefSock = prefs.getString("custom_socket", null)
        val prefTok = prefs.getString("custom_token", null)
        if (!prefSock.isNullOrBlank() && !prefTok.isNullOrBlank()) list.add(prefSock to prefTok)
        val legacyT = readToken(File(legacyToken))
        if (!legacyT.isNullOrBlank()) {
            list.add(legacySocket to legacyT)
        } else {
            // PING works without token, so still attempt STATUS with the local token as a fallback.
            list.add(legacySocket to localToken)
        }
        return list
    }

    private fun ensureLocalToken(context: Context): String = RootLauncher.ensureLocalToken(context)

    /** Low-level synchronous exchange; returns the parsed JSON object (never null). */
    fun requestSync(command: String, timeoutMs: Int = 5000): JSONObject {
        if (command.contains('\n') || command.contains('\r')) {
            return JSONObject().put("ok", false).put("error", "command contains a newline")
        }
        val errors = StringBuilder()
        for ((sock, token) in candidates()) {
            val raw = try {
                NativeBridge.nativeSocketExchange(sock, token, command, timeoutMs)
            } catch (e: Throwable) {
                errors.append("$sock: ${e.message}; ")
                continue
            }
            val jo = parseJsonObject(raw)
            if (jo == null) {
                errors.append("$sock: invalid response '${raw.take(120)}'; ")
                continue
            }
            if (jo.optBoolean("ok", false)) {
                lastSocketUsed = sock
                return jo
            }
            val err = jo.optString("error")
            errors.append("$sock: $err; ")
            // Connect failures / invalid token: try next candidate.
            if (err.startsWith("connect ") || err.contains("invalid token") || err.contains("authentication")) {
                continue
            }
            return jo
        }
        return JSONObject().put("ok", false).put("error", errors.toString().trim())
    }

    /** Pings every candidate socket without authentication (blocking; run on an IO thread). */
    private fun pingAnyBlocking(): Boolean {
        val sockets = LinkedHashSet<String>()
        sockets.add(localSocketFile.absolutePath)
        sockets.add(legacySocket)
        prefs.getString("custom_socket", null)?.takeIf { it.isNotBlank() }?.let { sockets.add(it) }
        for (s in sockets) {
            val jo = try {
                parseJsonObject(NativeBridge.nativeSocketExchange(s, "", "PING", 1200))
            } catch (_: Throwable) {
                null
            }
            if (jo != null && jo.optBoolean("ok", false)) {
                lastSocketUsed = s
                return true
            }
        }
        return false
    }

    /** Pings every candidate socket without authentication on the IO dispatcher. */
    suspend fun pingAny(): Boolean = withContext(Dispatchers.IO) { pingAnyBlocking() }

    fun daemonReachableSync(): Boolean = pingAnyBlocking()

    suspend fun status(): DaemonStatus = withContext(Dispatchers.IO) {
        val jo = requestSync("STATUS", 4000)
        if (!jo.optBoolean("ok", false)) {
            val reachable = pingAny()
            return@withContext DaemonStatus(
                reachable = reachable,
                error = jo.optString("error").ifEmpty { if (reachable) "authentication failed" else "daemon not reachable" },
                socketUsed = lastSocketUsed,
            )
        }
        val temp = if (jo.has("temp_c") && !jo.isNull("temp_c")) {
            jo.optDouble("temp_c").takeIf { !it.isNaN() && !it.isInfinite() }
        } else {
            null
        }
        val load = if (jo.has("load1") && !jo.isNull("load1")) {
            jo.optDouble("load1").takeIf { !it.isNaN() && !it.isInfinite() }
        } else {
            null
        }
        DaemonStatus(
            reachable = true,
            daemonPid = jo.optInt("daemon_pid"),
            loaderRunning = jo.optBoolean("loader_running"),
            loaderPid = jo.optInt("loader_pid"),
            loaderMode = jo.optString("loader_mode", "helix"),
            lastExitCode = jo.optInt("last_exit_code", -1),
            loaderUptimeMs = jo.optLong("loader_uptime_ms"),
            rssKb = jo.optLong("rss_kb"),
            cpuTicks = jo.optLong("cpu_ticks"),
            utimeTicks = jo.optLong("utime_ticks"),
            stimeTicks = jo.optLong("stime_ticks"),
            threads = jo.optInt("threads"),
            tempC = temp,
            load1 = load,
            base = jo.optString("base"),
            dataDir = jo.optString("data_dir"),
            worldsDir = jo.optString("worlds_dir"),
            packsDir = jo.optString("packs_dir"),
            assetsDir = jo.optString("assets_dir"),
            libDir = jo.optString("lib_dir"),
            ctlSocket = jo.optString("ctl_socket"),
            socketPath = jo.optString("socket_path"),
            pairipPolicy = jo.optString("pairip_policy", "warn"),
            socketUsed = lastSocketUsed,
        )
    }

    suspend fun start(mode: String = "helix"): JSONObject = withContext(Dispatchers.IO) {
        requestSync("START $mode", 8000)
    }

    suspend fun stop(): JSONObject = withContext(Dispatchers.IO) {
        // Graceful Helix stop saves the world (normally ~1 s); keep margin.
        requestSync("STOP", 45000)
    }

    suspend fun kill(): JSONObject = withContext(Dispatchers.IO) {
        requestSync("KILL", 6000)
    }

    suspend fun restart(mode: String = "helix"): JSONObject = withContext(Dispatchers.IO) {
        requestSync("RESTART $mode", 60000)
    }

    suspend fun console(command: String): JSONObject = withContext(Dispatchers.IO) {
        // bds_rootd >= 1.2.0 collects the full console output (waits for 500 ms
        // of quiet, up to 8 s), so allow slightly more than that here.
        requestSync("CONSOLE $command", 12000)
    }

    /** Returns raw tail lines from loader.log. */
    suspend fun logTailRaw(lines: Int = 400): String = withContext(Dispatchers.IO) {
        val jo = requestSync("LOGTAIL $lines", 5000)
        if (!jo.optBoolean("ok", false)) return@withContext ""
        val arr = jo.optJSONArray("lines") ?: return@withContext ""
        val sb = StringBuilder()
        for (i in 0 until arr.length()) {
            if (i > 0) sb.append('\n')
            sb.append(arr.optString(i))
        }
        sb.toString()
    }

    suspend fun logTailEntries(lines: Int = 400): List<LogEntry> {
        val raw = logTailRaw(lines)
        if (raw.isBlank()) return emptyList()
        return withContext(Dispatchers.Default) {
            val jo = parseJsonObject(NativeBridge.nativeParseLog(raw))
            val arr = jo?.optJSONArray("lines") ?: return@withContext emptyList<LogEntry>()
            val out = ArrayList<LogEntry>(arr.length())
            for (i in 0 until arr.length()) {
                val o = arr.optJSONObject(i) ?: continue
                out.add(
                    LogEntry(
                        timestamp = o.optString("timestamp"),
                        level = o.optString("level"),
                        tag = o.optString("tag"),
                        message = o.optString("message"),
                        raw = o.optString("raw"),
                    )
                )
            }
            out
        }
    }

    suspend fun readBytes(relPath: String): FileOpResult = withContext(Dispatchers.IO) {
        val jo = requestSync("READ $relPath", 8000)
        if (!jo.optBoolean("ok", false)) return@withContext FileOpResult(false, jo.optString("error"))
        val b64 = jo.optString("base64")
        if (b64.isEmpty()) return@withContext FileOpResult(true, base64 = "", size = 0)
        FileOpResult(true, base64 = b64, size = jo.optLong("size"))
    }

    suspend fun readText(relPath: String): String? {
        val r = readBytes(relPath)
        if (!r.ok || r.base64 == null) return null
        return try {
            String(Base64.decode(r.base64, Base64.DEFAULT), Charsets.UTF_8)
        } catch (_: Exception) {
            null
        }
    }

    /**
     * Like [readText], but distinguishes a missing file from a daemon/transport error.
     * Callers that overwrite or guard against overwriting a file must not treat a
     * failed read as an empty/missing file.
     */
    suspend fun readTextResult(relPath: String, timeoutMs: Int = 8000): TextReadResult =
        withContext(Dispatchers.IO) {
            val jo = requestSync("READ $relPath", timeoutMs)
            if (!jo.optBoolean("ok", false)) {
                val err = jo.optString("error").ifEmpty { "read failed" }
                if (isMissingPathError(err)) TextReadResult.Missing else TextReadResult.Error(err)
            } else {
                val b64 = jo.optString("base64")
                if (b64.isEmpty()) {
                    TextReadResult.Ok("")
                } else {
                    try {
                        TextReadResult.Ok(String(Base64.decode(b64, Base64.DEFAULT), Charsets.UTF_8))
                    } catch (e: Exception) {
                        TextReadResult.Error("invalid base64 in response: ${e.message}")
                    }
                }
            }
        }

    suspend fun writeBytes(relPath: String, data: ByteArray): JSONObject = withContext(Dispatchers.IO) {
        val b64 = Base64.encodeToString(data, Base64.NO_WRAP)
        requestSync("WRITE $relPath\t$b64", 10000)
    }

    suspend fun writeText(relPath: String, text: String): JSONObject =
        writeBytes(relPath, text.toByteArray(Charsets.UTF_8))

    /** Lists a directory; entries/error distinguish an empty directory from a failed LIST. */
    suspend fun listResult(relPath: String, timeoutMs: Int = 6000): ListResult =
        withContext(Dispatchers.IO) {
            val jo = requestSync("LIST $relPath", timeoutMs)
            if (!jo.optBoolean("ok", false)) {
                return@withContext ListResult(null, jo.optString("error").ifEmpty { "list failed" })
            }
            val arr = jo.optJSONArray("entries") ?: return@withContext ListResult(emptyList(), null)
            val out = ArrayList<RemoteEntry>(arr.length())
            for (i in 0 until arr.length()) {
                val o = arr.optJSONObject(i) ?: continue
                out.add(
                    RemoteEntry(
                        name = o.optString("name"),
                        isDir = o.optBoolean("is_dir"),
                        size = o.optLong("size"),
                        mtime = o.optLong("mtime"),
                    )
                )
            }
            ListResult(out, null)
        }

    suspend fun list(relPath: String): List<RemoteEntry> = listResult(relPath).entries ?: emptyList()

    suspend fun mkdir(relPath: String): JSONObject = withContext(Dispatchers.IO) {
        requestSync("MKDIR $relPath", 5000)
    }

    suspend fun delete(relPath: String): JSONObject = withContext(Dispatchers.IO) {
        requestSync("DELETE $relPath", 15000)
    }

    suspend fun rename(fromRel: String, toRel: String): JSONObject = withContext(Dispatchers.IO) {
        requestSync("RENAME $fromRel\t$toRel", 8000)
    }

    /** Recursively copies a file/directory inside the base dir (used for world backup/clone). */
    suspend fun copyPath(srcRel: String, dstRel: String): JSONObject = withContext(Dispatchers.IO) {
        requestSync("COPY $srcRel\t$dstRel", 60000)
    }

    suspend fun copyIn(absSrcPath: String, destRel: String): JSONObject = withContext(Dispatchers.IO) {
        requestSync("COPYIN $absSrcPath\t$destRel", 120000)
    }

    suspend fun export(srcRel: String, destAbsPath: String): JSONObject = withContext(Dispatchers.IO) {
        requestSync("EXPORT $srcRel\t$destAbsPath", 120000)
    }

    /**
     * Asks rootd 1.4.0+ to convert a Helix world to a BDS world and zip it into
     * [destAbsPath] (.mcworld under the app sandbox or /sdcard). The running
     * active world is exported live without stopping the server; other worlds
     * (or when the server is stopped) use a short-lived offline export.
     * Usually takes 10-20 s; allow 5 minutes for slow devices/large worlds.
     */
    suspend fun exportBds(worldFolder: String, destAbsPath: String): JSONObject = withContext(Dispatchers.IO) {
        requestSync("EXPORTBDS $worldFolder\t$destAbsPath", 300000)
    }

    suspend fun env(): JSONObject = withContext(Dispatchers.IO) {
        requestSync("ENV", 5000)
    }

    fun forgetCustomEndpoint() {
        prefs.edit().remove("custom_socket").remove("custom_token").apply()
    }
}
