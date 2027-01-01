package com.bedrock.localbds.data

import com.bedrock.localbds.core.RemoteEntry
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

    private fun stamp(): String = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())

    suspend fun activeWorld(): String? = withContext(Dispatchers.IO) {
        val raw = client.readText(ServerPropertiesRepository.REMOTE_PATH) ?: return@withContext null
        props.map(raw)["level-name"]?.takeIf { it.isNotBlank() }
    }

    suspend fun listWorlds(): List<WorldInfo> = withContext(Dispatchers.IO) {
        val active = activeWorld()
        val entries = client.list("worlds").filter { it.isDir }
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
        val raw = client.readText(ServerPropertiesRepository.REMOTE_PATH)
            ?: props.load().let { if (it.fromRemote) it.raw else ServerPropertiesRepository.DEFAULT_TEMPLATE }
        val updated = props.upsert(raw, "level-name", folder)
        props.save(updated)
    }

    suspend fun backupWorld(folder: String): JSONObject = withContext(Dispatchers.IO) {
        val dest = "backups/worlds/${folder}-${stamp()}"
        val resp = client.copyPath("worlds/$folder", dest)
        if (resp.optBoolean("ok", false)) {
            resp.put("backup_rel", dest)
        }
        resp
    }

    suspend fun cloneWorld(folder: String): JSONObject = withContext(Dispatchers.IO) {
        val existing = client.list("worlds").map { it.name }.toSet()
        val base = "$folder-copy-${stamp()}"
        var candidate = base
        var n = 2
        while (existing.contains(candidate)) {
            candidate = "$base-$n"
            n++
        }
        val resp = client.copyPath("worlds/$folder", "worlds/$candidate")
        if (resp.optBoolean("ok", false)) resp.put("new_world", candidate)
        resp
    }

    suspend fun deleteWorld(folder: String): JSONObject = withContext(Dispatchers.IO) {
        client.delete("worlds/$folder")
    }

    /**
     * Exports a Helix world into a .mcworld (BDS world format zipped) at
     * [destFile] (inside the app cache dir). rootd writes and owns the file;
     * the caller then copies it to the user-selected SAF URI and deletes it.
     */
    suspend fun exportMcWorld(folder: String, destFile: File): JSONObject = withContext(Dispatchers.IO) {
        destFile.parentFile?.mkdirs()
        try { if (destFile.exists()) destFile.delete() } catch (_: Exception) {}
        val resp = client.exportBds(folder, destFile.absolutePath)
        if (resp.optBoolean("ok", false)) {
            resp.put("cache_file", destFile.absolutePath)
        }
        resp
    }

    suspend fun renameWorld(folder: String, newFolder: String): JSONObject = withContext(Dispatchers.IO) {
        val clean = newFolder.trim()
        if (clean.isEmpty() || clean.contains('/') || clean.contains("..")) {
            return@withContext JSONObject().put("ok", false).put("error", "invalid world folder name")
        }
        val resp = client.rename("worlds/$folder", "worlds/$clean")
        if (resp.optBoolean("ok", false)) {
            val active = activeWorld()
            if (active == folder) {
                setActiveWorld(clean)
                resp.put("active_world_updated", true)
            }
        }
        resp
    }

    suspend fun listBackups(): List<RemoteEntry> = withContext(Dispatchers.IO) {
        client.list("backups/worlds").filter { it.isDir }.sortedByDescending { it.name }
    }

    suspend fun restoreBackup(backupName: String, targetFolder: String): JSONObject = withContext(Dispatchers.IO) {
        val existing = client.list("worlds").map { it.name }.toSet()
        var target = targetFolder
        var n = 2
        while (existing.contains(target)) {
            target = "$targetFolder-restored-$n"
            n++
        }
        val resp = client.copyPath("backups/worlds/$backupName", "worlds/$target")
        if (resp.optBoolean("ok", false)) resp.put("restored_as", target)
        resp
    }
}
