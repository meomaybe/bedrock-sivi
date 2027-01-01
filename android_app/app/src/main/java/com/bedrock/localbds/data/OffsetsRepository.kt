package com.bedrock.localbds.data

import android.content.Context
import com.bedrock.localbds.core.ValidationResult
import com.bedrock.localbds.nativebridge.NativeBridge
import com.bedrock.localbds.root.BdsRootClient
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

class OffsetsRepository(
    private val context: Context,
    private val client: BdsRootClient,
) {
    data class LoadResult(val raw: String, val fromRemote: Boolean, val error: String? = null)
    data class SaveResult(val ok: Boolean, val message: String, val validation: ValidationResult, val remoteWritten: Boolean)

    private val cacheFile = File(context.filesDir, "cache/bds_offsets.json")

    companion object {
        const val REMOTE_PATH = "bds_offsets.json"
        const val BACKUP_DIR = "data/backups"
        const val DEFAULT_TEMPLATE = """{
  "entry": "server_instance_initialize_server",
  "entry_mode": "sret_x8",
  "this_size": "0x3a0",
  "args_size": "0x800",
  "ret_size": "0x400",
  "call_ctor": false,
  "jni_onload": "0x7b9ac0c",
  "gameactivity_initialize_native": "0x74b1444",
  "server_instance_factory": "0x8e7588c",
  "server_instance_ctor": "0xecc88ec",
  "server_instance_bootstrap": "0x8e75920",
  "server_instance_initialize_server": "0xecca1bc"
}
"""
    }

    suspend fun load(): LoadResult = withContext(Dispatchers.IO) {
        val remote = client.readText(REMOTE_PATH)
        if (remote != null) {
            cacheWrite(remote)
            return@withContext LoadResult(remote, true)
        }
        val cached = cacheRead()
        if (cached != null) {
            return@withContext LoadResult(cached, false, "Daemon offline — showing cached bds_offsets.json")
        }
        LoadResult(DEFAULT_TEMPLATE, false, "Daemon offline — showing default offsets template")
    }

    fun validate(raw: String): ValidationResult {
        val errors = ArrayList<String>()
        val warnings = ArrayList<String>()
        val jo = try {
            JSONObject(raw)
        } catch (e: Exception) {
            return ValidationResult(false, listOf("Invalid JSON: ${e.message}"), emptyList())
        }
        val keys = jo.keys()
        var hexCount = 0
        while (keys.hasNext()) {
            val k = keys.next()
            if (k.startsWith("_")) continue
            val v = jo.opt(k)
            if (k.endsWith("_size") || k == "call_ctor" || k == "entry" || k == "entry_mode") continue
            if (v is String && v.startsWith("0x")) {
                hexCount++
                if (v.substring(2).toLongOrNull(16) == null) errors.add("$k: invalid hex offset '$v'")
                else if (v.length > 18) errors.add("$k: offset too large to be an ELF vaddr")
            } else if (k == "jni_onload" || k.startsWith("server_instance") || k.startsWith("gameactivity") ||
                k.startsWith("app_platform")
            ) {
                if (v == null) errors.add("$k: offset must be a hex string like \"0x...\"")
            }
        }
        if (hexCount == 0) warnings.add("No hex offsets found — is this really a bds_offsets.json file?")
        if (!jo.has("entry") && !jo.has("entry_override")) {
            warnings.add("Neither 'entry' nor 'entry_override' is set; --run will need --entry-offset")
        }
        return ValidationResult(errors.isEmpty(), errors, warnings)
    }

    suspend fun save(raw: String): SaveResult = withContext(Dispatchers.IO) {
        val validation = validate(raw)
        if (!validation.ok) return@withContext SaveResult(false, "Validation failed", validation, false)
        val remoteWritten = try {
            val current = client.readText(REMOTE_PATH)
            if (current != null) {
                val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())
                client.writeText("$BACKUP_DIR/bds_offsets.json.$stamp.bak", current)
            }
            client.writeText(REMOTE_PATH, raw).optBoolean("ok", false)
        } catch (_: Throwable) {
            false
        }
        cacheWrite(raw)
        if (remoteWritten) SaveResult(true, "Saved to $REMOTE_PATH (backup in $BACKUP_DIR)", validation, true)
        else SaveResult(true, "Saved locally only (daemon offline)", validation, false)
    }

    suspend fun listBackups() = withContext(Dispatchers.IO) {
        client.list(BACKUP_DIR)
            .filter { it.name.startsWith("bds_offsets.json.") && !it.isDir }
            .sortedByDescending { it.name }
    }

    private fun cacheWrite(text: String) {
        try {
            cacheFile.parentFile?.mkdirs()
            NativeBridge.nativeWriteTextFile(cacheFile.absolutePath, text)
        } catch (_: Throwable) {
        }
    }

    private fun cacheRead(): String? {
        return try {
            val resp = com.bedrock.localbds.core.parseJsonObject(NativeBridge.nativeReadTextFile(cacheFile.absolutePath))
            if (resp != null && resp.optBoolean("ok", false)) resp.optString("content") else null
        } catch (_: Throwable) {
            null
        }
    }
}
