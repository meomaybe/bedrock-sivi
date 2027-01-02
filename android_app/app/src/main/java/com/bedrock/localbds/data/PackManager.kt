package com.bedrock.localbds.data

import com.bedrock.localbds.core.PackInfo
import com.bedrock.localbds.core.parseJsonObject
import com.bedrock.localbds.root.BdsRootClient
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

/**
 * Lists packs installed under packs/resource_packs and packs/behavior_packs
 * and toggles them for a world by editing the world's
 * world_resource_packs.json / world_behavior_packs.json files.
 */
class PackManager(private val client: BdsRootClient) {

    private data class WorldPackSnapshot(
        val resourceIds: Set<String>,
        val behaviorIds: Set<String>,
    )

    private suspend fun readEnabledIds(world: String?): WorldPackSnapshot {
        if (world.isNullOrBlank() || !isValidPathComponent(world)) {
            return WorldPackSnapshot(emptySet(), emptySet())
        }
        suspend fun parseList(rel: String): Set<String> {
            val raw = client.readText(rel) ?: return emptySet()
            val arr = try { JSONArray(raw.removePrefix("\uFEFF")) } catch (_: Exception) { return emptySet() }
            val ids = HashSet<String>()
            for (i in 0 until arr.length()) {
                val o = arr.optJSONObject(i) ?: continue
                val id = o.optString("pack_id")
                if (id.isNotEmpty()) ids.add(id)
            }
            return ids
        }
        return WorldPackSnapshot(
            resourceIds = parseList("worlds/$world/world_resource_packs.json"),
            behaviorIds = parseList("worlds/$world/world_behavior_packs.json"),
        )
    }

    suspend fun listPacks(activeWorld: String?): List<PackInfo> = withContext(Dispatchers.IO) {
        val snapshot = readEnabledIds(activeWorld)
        val result = ArrayList<PackInfo>()
        for ((kind, dir) in listOf("resource" to "packs/resource_packs", "behavior" to "packs/behavior_packs")) {
            val entries = client.list(dir).filter { it.isDir }
            for (e in entries) {
                val manifestText = client.readText("$dir/${e.name}/manifest.json")
                val manifest = parseJsonObject(manifestText)
                val header = manifest?.optJSONObject("header")
                val uuid = header?.optString("uuid") ?: ""
                val rawName = header?.optString("name")?.replace(Regex("§."), "")?.replace(Regex("\\s+"), " ")?.trim()
                val name = rawName?.takeIf { it.isNotBlank() } ?: e.name
                val version = ArrayList<Int>()
                val va = header?.optJSONArray("version")
                if (va != null) for (i in 0 until va.length()) version.add(va.optInt(i))
                if (version.isEmpty()) version.add(1)
                val enabled = if (kind == "resource") snapshot.resourceIds.contains(uuid) else snapshot.behaviorIds.contains(uuid)
                result.add(
                    PackInfo(
                        directory = "$dir/${e.name}",
                        name = name,
                        kind = kind,
                        packId = uuid,
                        version = version,
                        enabled = enabled,
                    )
                )
            }
        }
        result.sortedWith(compareBy({ it.kind }, { it.name.lowercase() }))
    }

    suspend fun setPackEnabled(pack: PackInfo, enable: Boolean, activeWorld: String?): JSONObject =
        withContext(Dispatchers.IO) {
            if (activeWorld.isNullOrBlank()) {
                return@withContext JSONObject().put("ok", false).put("error", "No active world set in server.properties")
            }
            if (!isValidPathComponent(activeWorld)) {
                return@withContext JSONObject().put("ok", false)
                    .put("error", "Invalid active world folder name: $activeWorld")
            }
            if (pack.packId.isBlank()) {
                return@withContext JSONObject().put("ok", false).put("error", "Pack manifest has no header.uuid")
            }
            val fileRel = if (pack.kind == "resource") {
                "worlds/$activeWorld/world_resource_packs.json"
            } else {
                "worlds/$activeWorld/world_behavior_packs.json"
            }
            val raw = when (val read = client.readTextResult(fileRel)) {
                is BdsRootClient.TextReadResult.Ok -> read.text
                BdsRootClient.TextReadResult.Missing -> null
                is BdsRootClient.TextReadResult.Error ->
                    return@withContext JSONObject().put("ok", false)
                        .put("error", "Cannot read $fileRel: ${read.message}")
            }
            val arr = try {
                if (raw.isNullOrBlank()) JSONArray() else JSONArray(raw.removePrefix("\uFEFF"))
            } catch (e: Exception) {
                // Do not silently overwrite a corrupt pack list with an empty array.
                return@withContext JSONObject().put("ok", false)
                    .put("error", "Invalid JSON in $fileRel: ${e.message}")
            }
            // Mutate: copy every entry except the target pack (preserving
            // entries this app does not know about).
            val next = JSONArray()
            for (i in 0 until arr.length()) {
                val o = arr.optJSONObject(i)
                if (o != null && o.optString("pack_id") == pack.packId) continue
                next.put(arr.get(i))
            }
            if (enable) {
                val entry = JSONObject()
                entry.put("pack_id", pack.packId)
                val ver = JSONArray()
                for (v in pack.version) ver.put(v)
                entry.put("version", ver)
                next.put(entry)
            }
            val resp = client.writeText(fileRel, next.toString(2) + "\n")
            if (resp.optBoolean("ok", false)) {
                resp.put("world", activeWorld).put("pack", pack.packId).put("enabled", enable)
            }
            resp
        }

    /** Reads a pack manifest summary as JSON text (used by the detail dialog). */
    suspend fun manifestText(pack: PackInfo): String? = withContext(Dispatchers.IO) {
        client.readText("${pack.directory}/manifest.json")
    }
}
