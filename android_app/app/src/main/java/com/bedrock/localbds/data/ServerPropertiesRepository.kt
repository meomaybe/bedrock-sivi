package com.bedrock.localbds.data

import android.content.Context
import com.bedrock.localbds.core.PropEntry
import com.bedrock.localbds.core.RemoteEntry
import com.bedrock.localbds.core.ValidationResult
import com.bedrock.localbds.core.optStringList
import com.bedrock.localbds.core.parseJsonObject
import com.bedrock.localbds.nativebridge.NativeBridge
import com.bedrock.localbds.root.BdsRootClient
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

class ServerPropertiesRepository(
    private val context: Context,
    private val client: BdsRootClient,
) {
    enum class FieldType { TEXT, INT, OPTIONS }

    data class CommonKey(
        val key: String,
        val label: String,
        val type: FieldType,
        val options: List<String> = emptyList(),
        val placeholder: String = "",
    )

    data class LoadResult(val raw: String, val fromRemote: Boolean, val error: String? = null)

    data class SaveResult(
        val ok: Boolean,
        val message: String,
        val validation: ValidationResult,
        val remoteWritten: Boolean,
    )

    private val cacheFile = File(context.filesDir, "cache/server.properties")
    private val backupsDir = File(context.filesDir, "cache/server_properties_backups")

    companion object {
        const val REMOTE_PATH = "data/server.properties"
        const val BACKUP_DIR = "data/backups"
        const val DEFAULT_TEMPLATE = """# Bedrock local server configuration
server-name=Dedicated Server
gamemode=survival
difficulty=easy
max-players=10
view-distance=10
tick-distance=4
level-name=Bedrock level
server-port=19132
online-mode=false
mob-spawning=true
"""
        val COMMON_KEYS = listOf(
            CommonKey("server-name", "Server name", FieldType.TEXT, placeholder = "My Bedrock Server"),
            CommonKey("gamemode", "Game mode", FieldType.OPTIONS, listOf("survival", "creative", "adventure", "spectator")),
            CommonKey("difficulty", "Difficulty (Helix: live ở tab Live)", FieldType.OPTIONS, listOf("peaceful", "easy", "normal", "hard")),
            CommonKey("max-players", "Max players", FieldType.INT, placeholder = "1..1000"),
            CommonKey("view-distance", "View distance", FieldType.INT, placeholder = "4..32"),
            CommonKey("tick-distance", "Tick distance", FieldType.INT, placeholder = "4..12"),
            CommonKey("mob-spawning", "Natural mob spawning (cần cho farm sắt)", FieldType.OPTIONS, listOf("true", "false")),
            CommonKey("level-name", "Active world (level-name)", FieldType.TEXT, placeholder = "world folder name"),
            CommonKey("server-port", "Server port", FieldType.INT, placeholder = "19132"),
        )
    }

    /** Reads config from daemon; falls back to JNI-cached local copy when offline. */
    suspend fun load(): LoadResult = withContext(Dispatchers.IO) {
        val remote = client.readText(REMOTE_PATH)
        if (remote != null) {
            cacheWrite(remote)
            return@withContext LoadResult(remote, fromRemote = true)
        }
        val cached = cacheRead()
        if (cached != null) {
            return@withContext LoadResult(
                cached, fromRemote = false,
                error = "Daemon offline — showing cached copy. Edits will be saved locally only."
            )
        }
        LoadResult(DEFAULT_TEMPLATE, fromRemote = false, error = "Daemon offline — showing default template.")
    }

    suspend fun save(raw: String): SaveResult = withContext(Dispatchers.IO) {
        val validation = validate(raw)
        if (!validation.ok) {
            return@withContext SaveResult(false, "Validation failed", validation, false)
        }
        var daemonOnline = false
        var backedUp = false
        try {
            var current: String? = null
            when (val read = client.readTextResult(REMOTE_PATH)) {
                is BdsRootClient.TextReadResult.Ok -> {
                    daemonOnline = true
                    current = read.text
                }
                BdsRootClient.TextReadResult.Missing -> daemonOnline = true
                is BdsRootClient.TextReadResult.Error -> {
                    // Only fall back to the local cache when the daemon is really offline;
                    // never overwrite the remote file after an online read error.
                    if (!client.pingAny()) {
                        cacheWrite(raw)
                        return@withContext SaveResult(
                            true,
                            "Saved locally only (daemon offline). Start the root daemon to push changes.",
                            validation,
                            false,
                        )
                    }
                    return@withContext SaveResult(
                        false, "Cannot read $REMOTE_PATH: ${read.message}", validation, false
                    )
                }
            }
            if (current != null) {
                val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())
                val bak = client.writeText("$BACKUP_DIR/server.properties.$stamp.bak", current)
                if (!bak.optBoolean("ok", false)) {
                    val err = bak.optString("error").ifEmpty { "unknown error" }
                    return@withContext SaveResult(false, "Backup failed: $err", validation, false)
                }
                backedUp = true
            }
            val resp = client.writeText(REMOTE_PATH, raw)
            if (resp.optBoolean("ok", false)) {
                cacheWrite(raw)
                val msg = if (backedUp) "Saved to $REMOTE_PATH (backup created in $BACKUP_DIR)"
                else "Saved to $REMOTE_PATH (no previous file to back up)"
                return@withContext SaveResult(true, msg, validation, true)
            }
            val err = resp.optString("error").ifEmpty { "unknown error" }
            return@withContext SaveResult(false, "Save failed: $err", validation, false)
        } catch (e: Throwable) {
            if (daemonOnline || client.pingAny()) {
                return@withContext SaveResult(
                    false, "Save failed: ${e.message ?: e.toString()}", validation, false
                )
            }
        }
        cacheWrite(raw)
        SaveResult(
            true,
            "Saved locally only (daemon offline). Start the root daemon to push changes.",
            validation,
            false,
        )
    }

    fun parse(raw: String): List<PropEntry> {
        val jo = parseJsonObject(NativeBridge.nativeParseProperties(raw)) ?: return emptyList()
        val arr = jo.optJSONArray("entries") ?: return emptyList()
        val out = ArrayList<PropEntry>(arr.length())
        for (i in 0 until arr.length()) {
            val o = arr.optJSONObject(i) ?: continue
            out.add(PropEntry(o.optString("key"), o.optString("value")))
        }
        return out
    }

    fun map(raw: String): Map<String, String> {
        val jo = parseJsonObject(NativeBridge.nativeParseProperties(raw)) ?: return emptyMap()
        val obj = jo.optJSONObject("map") ?: return emptyMap()
        val out = LinkedHashMap<String, String>()
        val it = obj.keys()
        while (it.hasNext()) {
            val k = it.next()
            out[k] = obj.optString(k)
        }
        return out
    }

    fun upsert(raw: String, key: String, value: String): String =
        NativeBridge.nativeUpsertProperty(raw, key, value)

    fun validate(raw: String): ValidationResult {
        val jo = parseJsonObject(NativeBridge.nativeValidateProperties(raw))
            ?: return ValidationResult(false, listOf("native validator failed"), emptyList())
        return ValidationResult(
            ok = jo.optBoolean("ok", false),
            errors = jo.optStringList("errors"),
            warnings = jo.optStringList("warnings"),
        )
    }

    suspend fun listBackups(): List<RemoteEntry> = withContext(Dispatchers.IO) {
        client.list(BACKUP_DIR)
            .filter { it.name.startsWith("server.properties.") && !it.isDir }
            .sortedByDescending { it.name }
    }

    suspend fun readBackup(name: String): String? = withContext(Dispatchers.IO) {
        if (name.contains("/") || name.contains("..")) return@withContext null
        client.readText("$BACKUP_DIR/$name")
    }

    suspend fun restoreBackup(name: String): SaveResult = withContext(Dispatchers.IO) {
        val content = readBackup(name)
            ?: return@withContext SaveResult(
                false, "Cannot read backup $name", ValidationResult(false, listOf("backup not found"), emptyList()), false
            )
        save(content)
    }

    // ---- local cache (uses the JNI file helpers) ----
    private fun cacheWrite(text: String) {
        try {
            cacheFile.parentFile?.mkdirs()
            NativeBridge.nativeWriteTextFile(cacheFile.absolutePath, text)
        } catch (_: Throwable) {
        }
    }

    private fun cacheRead(): String? {
        return try {
            val resp = parseJsonObject(NativeBridge.nativeReadTextFile(cacheFile.absolutePath))
            if (resp != null && resp.optBoolean("ok", false)) resp.optString("content") else null
        } catch (_: Throwable) {
            null
        }
    }

    /** Local backups helper retained for offline editing/debug (JNI text file API). */
    fun localBackup(raw: String): String? {
        return try {
            backupsDir.mkdirs()
            val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())
            val f = File(backupsDir, "server.properties.$stamp.bak")
            val resp = parseJsonObject(NativeBridge.nativeWriteTextFile(f.absolutePath, raw))
            if (resp?.optBoolean("ok", false) == true) f.name else null
        } catch (_: Throwable) {
            null
        }
    }
}
