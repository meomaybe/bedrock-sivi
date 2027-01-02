package com.bedrock.localbds.data

import com.bedrock.localbds.core.RemoteEntry
import com.bedrock.localbds.core.ValidationResult
import com.bedrock.localbds.root.BdsRootClient
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

class WorldManager(
    private val client: BdsRootClient,
    private val props: ServerPropertiesRepository,
) {
    data class WorldInfo(
        val folder: String,
        val displayName: String,
        val active: Boolean,
    )

    private sealed class ActiveResult {
        data class Known(val folder: String?) : ActiveResult()
        data class Failed(val error: String) : ActiveResult()
    }

    private fun stamp(): String = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())

    private suspend fun activeWorldResult(): ActiveResult = withContext(Dispatchers.IO) {
        when (val read = client.readTextResult(ServerPropertiesRepository.REMOTE_PATH)) {
            is BdsRootClient.TextReadResult.Ok -> ActiveResult.Known(
                props.map(read.text)["level-name"]?.trim()?.takeIf { it.isNotBlank() }
            )
            BdsRootClient.TextReadResult.Missing -> ActiveResult.Known(null)
            is BdsRootClient.TextReadResult.Error -> ActiveResult.Failed(read.message)
        }
    }

    private suspend fun deleteQuietly(relPath: String) {
        try {
            client.delete(relPath)
        } catch (_: Throwable) {
        }
    }

    suspend fun activeWorld(): String? =
        when (val active = activeWorldResult()) {
            is ActiveResult.Known -> active.folder
            is ActiveResult.Failed -> null
        }

    suspend fun listWorlds(): List<WorldInfo> = withContext(Dispatchers.IO) {
        val active = activeWorld()
        val entries = client.listResult("worlds").entries?.filter { it.isDir } ?: emptyList()
        entries.map { e ->
            val lvl = client.readText("worlds/${e.name}/levelname.txt")?.lineSequence()?.firstOrNull()?.trim()
            WorldInfo(
                folder = e.name,
                displayName = if (lvl.isNullOrBlank()) e.name else lvl,
                active = e.name == active,
            )
        }.sortedWith(compareBy({ !it.active }, { it.folder.lowercase() }))
    }

    suspend fun setActiveWorld(folder: String): ServerPropertiesRepository.SaveResult = withContext(Dispatchers.IO) {
        if (!isValidPathComponent(folder)) {
            return@withContext ServerPropertiesRepository.SaveResult(
                false,
                "invalid world folder name",
                ValidationResult(false, listOf("invalid world folder name"), emptyList()),
                false,
            )
        }
        // Fall back to the repository's cached copy (or template) when the
        // daemon is offline, so unrelated keys are not dropped.
        val raw = client.readText(ServerPropertiesRepository.REMOTE_PATH) ?: props.load().raw
        val updated = props.upsert(raw, "level-name", folder)
        props.save(updated)
    }

    suspend fun backupWorld(folder: String): JSONObject = withContext(Dispatchers.IO) {
        if (!isValidPathComponent(folder)) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid world folder name")
        }
        val base = "backups/worlds/${folder}-${stamp()}"
        var dest = base
        var n = 2
        var resp = client.copyPath("worlds/$folder", dest)
        // A second backup within the same second would collide; pick a suffix.
        while (!resp.optBoolean("ok", false) &&
            resp.optString("error").startsWith("destination already exists") && n < 100
        ) {
            dest = "$base-$n"
            n++
            resp = client.copyPath("worlds/$folder", dest)
        }
        if (resp.optBoolean("ok", false)) {
            resp.put("backup_rel", dest)
        } else if (!resp.optString("error").startsWith("destination already exists")) {
            deleteQuietly(dest)
        }
        resp
    }

    suspend fun cloneWorld(folder: String): JSONObject = withContext(Dispatchers.IO) {
        if (!isValidPathComponent(folder)) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid world folder name")
        }
        val listed = client.listResult("worlds")
        val existing = listed.entries?.map { it.name }?.toSet()
            ?: return@withContext JSONObject().put("ok", false)
                .put("error", "cannot list worlds: ${listed.error}")
        val base = "$folder-copy-${stamp()}"
        var candidate = base
        var n = 2
        while (existing.contains(candidate)) {
            candidate = "$base-$n"
            n++
        }
        val resp = client.copyPath("worlds/$folder", "worlds/$candidate")
        if (resp.optBoolean("ok", false)) {
            resp.put("new_world", candidate)
        } else if (!resp.optString("error").startsWith("destination already exists")) {
            deleteQuietly("worlds/$candidate")
        }
        resp
    }

    suspend fun deleteWorld(folder: String): JSONObject = withContext(Dispatchers.IO) {
        if (!isValidPathComponent(folder)) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid world folder name")
        }
        when (val active = activeWorldResult()) {
            is ActiveResult.Failed -> return@withContext JSONObject().put("ok", false)
                .put("error", "cannot verify active world: ${active.error}")
            is ActiveResult.Known -> if (active.folder == folder) {
                return@withContext JSONObject().put("ok", false)
                    .put("error", "refusing to delete the active world '$folder'")
            }
        }
        client.delete("worlds/$folder")
    }

    /**
     * Exports a Helix world into a .mcworld (BDS world format zipped) at
     * [destFile] (inside the app cache dir). rootd writes and owns the file;
     * the caller then copies it to the user-selected SAF URI and deletes it.
     */
    suspend fun exportMcWorld(folder: String, destFile: File): JSONObject = withContext(Dispatchers.IO) {
        if (!isValidPathComponent(folder)) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid world folder name")
        }
        destFile.parentFile?.mkdirs()
        try { if (destFile.exists()) destFile.delete() } catch (_: Exception) {}
        val resp = client.exportBds(folder, destFile.absolutePath)
        if (resp.optBoolean("ok", false)) {
            resp.put("cache_file", destFile.absolutePath)
        }
        resp
    }

    suspend fun renameWorld(folder: String, newFolder: String): JSONObject = withContext(Dispatchers.IO) {
        if (!isValidPathComponent(folder)) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid world folder name")
        }
        val clean = newFolder.trim()
        if (!isValidPathComponent(clean)) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid world folder name")
        }
        if (clean == folder) {
            return@withContext JSONObject().put("ok", false).put("error", "new folder name is unchanged")
        }
        val activeResult = activeWorldResult()
        if (activeResult is ActiveResult.Failed) {
            return@withContext JSONObject().put("ok", false)
                .put("error", "cannot read server.properties: ${activeResult.error}")
        }
        val active = (activeResult as ActiveResult.Known).folder
        val listed = client.listResult("worlds")
        val existing = listed.entries?.map { it.name }?.toSet()
            ?: return@withContext JSONObject().put("ok", false)
                .put("error", "cannot list worlds: ${listed.error}")
        if (existing.contains(clean)) {
            return@withContext JSONObject().put("ok", false).put("error", "world folder already exists: $clean")
        }
        val resp = client.rename("worlds/$folder", "worlds/$clean")
        if (resp.optBoolean("ok", false)) {
            if (active == folder) {
                val saved = setActiveWorld(clean)
                if (saved.ok && saved.remoteWritten) {
                    resp.put("active_world_updated", true)
                } else {
                    resp.put("active_world_updated", false)
                    resp.put("active_world_error", saved.message)
                }
            }
        }
        resp
    }

    suspend fun listBackups(): List<RemoteEntry> = withContext(Dispatchers.IO) {
        client.list("backups/worlds").filter { it.isDir }.sortedByDescending { it.name }
    }

    suspend fun restoreBackup(backupName: String, targetFolder: String): JSONObject = withContext(Dispatchers.IO) {
        val cleanBackup = backupName.trim()
        if (!isValidPathComponent(cleanBackup)) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid backup name")
        }
        val baseTarget = targetFolder.trim().ifEmpty { "restored-world" }
        if (!isValidPathComponent(baseTarget)) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid target world folder name")
        }
        val listed = client.listResult("worlds")
        val existing = listed.entries?.map { it.name }?.toSet()
            ?: return@withContext JSONObject().put("ok", false)
                .put("error", "cannot list worlds: ${listed.error}")
        var target = baseTarget
        var n = 2
        while (existing.contains(target)) {
            target = "$baseTarget-restored-$n"
            n++
        }
        val resp = client.copyPath("backups/worlds/$cleanBackup", "worlds/$target")
        if (resp.optBoolean("ok", false)) {
            resp.put("restored_as", target)
        } else if (!resp.optString("error").startsWith("destination already exists")) {
            deleteQuietly("worlds/$target")
        }
        resp
    }
}
