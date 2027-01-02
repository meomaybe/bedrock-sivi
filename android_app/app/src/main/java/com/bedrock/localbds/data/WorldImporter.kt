package com.bedrock.localbds.data

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import com.bedrock.localbds.core.parseJsonObject
import com.bedrock.localbds.root.BdsRootClient
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.util.Locale
import java.util.zip.ZipInputStream

/**
 * Imports .mcworld / .mcpack / .mcaddon archives selected through the Storage
 * Access Framework.
 *
 * Flow:
 *   1. copy the SAF content URI into the app cache dir;
 *   2. extract the ZIP safely (zip-slip protected) in the app cache dir;
 *   3. push extracted files into the device base dir via rootd COPYIN
 *      (worlds/<name>/... or packs/{resource_packs,behavior_packs}/<name>/...).
 */
class WorldImporter(
    private val context: Context,
    private val client: BdsRootClient,
) {
    data class ImportResult(
        val ok: Boolean,
        val kind: String,
        val imported: List<String>,
        val message: String,
    )

    suspend fun import(uri: Uri, displayNameHint: String? = null): ImportResult = withContext(Dispatchers.IO) {
        val tmpRoot = File(context.cacheDir, "saf_import_${System.currentTimeMillis()}")
        try {
            tmpRoot.mkdirs()
            val name = sanitizeFileName(displayNameHint ?: queryDisplayName(uri) ?: "import.bin")
            val uploaded = File(tmpRoot, "upload_${name}")
            context.contentResolver.openInputStream(uri)?.use { input ->
                FileOutputStream(uploaded).use { output -> input.copyTo(output) }
            } ?: return@withContext ImportResult(false, "unknown", emptyList(), "Cannot open selected file")

            val ext = name.substringAfterLast('.', "").lowercase(Locale.US)
            val baseHint = name.substringBeforeLast('.', name).ifBlank { "import" }
            when (ext) {
                "mcworld" -> importWorld(uploaded, tmpRoot, name)
                "mcpack" -> importMcPack(uploaded, tmpRoot, name)
                "mcaddon" -> importMcAddon(uploaded, tmpRoot, name)
                else -> {
                    // Sniff archive type when extension is missing or generic.
                    val sniffDir = File(tmpRoot, "sniff")
                    try {
                        extractZip(uploaded, sniffDir)
                    } catch (e: Exception) {
                        return@withContext ImportResult(
                            false, "unknown", emptyList(),
                            "Unsupported file '.$ext' and not a readable ZIP archive: ${e.message}"
                        )
                    }
                    when {
                        File(sniffDir, "level.dat").exists() -> importWorld(uploaded, tmpRoot, "$baseHint.mcworld")
                        File(sniffDir, "manifest.json").exists() -> importMcPack(uploaded, tmpRoot, "$baseHint.mcpack")
                        else -> {
                            val nested = findFiles(sniffDir, ".mcpack")
                            val packDirs = findPackDirs(sniffDir)
                            if (nested.isNotEmpty() || packDirs.isNotEmpty()) importMcAddon(uploaded, tmpRoot, "$baseHint.mcaddon")
                            else ImportResult(false, "unknown", emptyList(),
                                "ZIP is not a recognized .mcworld/.mcpack/.mcaddon archive")
                        }
                    }
                }
            }
        } catch (e: Exception) {
            ImportResult(false, "error", emptyList(), "Import failed: ${e.message}")
        } finally {
            try { tmpRoot.deleteRecursively() } catch (_: Exception) {}
        }
    }

    private fun queryDisplayName(uri: Uri): String? {
        return try {
            context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
                if (c.moveToFirst()) c.getString(0) else null
            }
        } catch (_: Exception) {
            null
        }
    }

    private suspend fun importWorld(zip: File, tmpRoot: File, fileName: String): ImportResult {
        val extractDir = File(tmpRoot, "world_extract")
        extractZip(zip, extractDir)
        if (!File(extractDir, "level.dat").exists()) {
            // Maybe nested single folder.
            val nested = findDirWithFile(extractDir, "level.dat")
                ?: return ImportResult(false, "world", emptyList(), "Invalid .mcworld: level.dat not found")
            return pushWorldDir(nested, fileName)
        }
        return pushWorldDir(extractDir, fileName)
    }

    private suspend fun pushWorldDir(stageRoot: File, fileName: String): ImportResult {
        val levelName = File(stageRoot, "levelname.txt").takeIf { it.exists() }
            ?.readText()?.lineSequence()?.firstOrNull()?.trim()
        val rawName = levelName?.takeIf { it.isNotEmpty() }
            ?: fileName.substringBeforeLast('.').removeSuffix(" upload")
        val baseName = sanitizeEntryName(rawName)
        val listed = client.listResult("worlds")
        val existing = listed.entries?.map { it.name }?.toSet()
            ?: return ImportResult(false, "world", emptyList(), "Cannot list worlds: ${listed.error}")
        val remoteName = uniqueName(baseName, existing)
        val mk = client.mkdir("worlds/$remoteName")
        if (!mk.optBoolean("ok", false)) {
            return ImportResult(false, "world", emptyList(), "Cannot create world dir: ${mk.optString("error")}")
        }
        val copied = try {
            copyTreeToRemote(stageRoot, "worlds/$remoteName")
        } catch (e: Throwable) {
            CopyResult(false, 0, e.message ?: e.toString())
        }
        if (!copied.ok) {
            val cleaned = try {
                client.delete("worlds/$remoteName").optBoolean("ok", false)
            } catch (_: Throwable) {
                false
            }
            val suffix = if (cleaned) " (partial folder removed)" else " (partial folder remained)"
            return ImportResult(false, "world", listOf(remoteName),
                "World folder '$remoteName' copy failed$suffix: ${copied.error}")
        }
        return ImportResult(
            true, "world", listOf(remoteName),
            "Imported world '$remoteName' (${copied.files} files). Select it as active world (level-name), then restart the loader."
        )
    }

    private suspend fun importMcPack(zip: File, tmpRoot: File, fileName: String): ImportResult {
        val extractDir = File(tmpRoot, "pack_${System.nanoTime()}")
        extractZip(zip, extractDir)
        val packRoot = when {
            File(extractDir, "manifest.json").exists() -> extractDir
            else -> findDirWithFile(extractDir, "manifest.json")
                ?: return ImportResult(false, "pack", emptyList(), "Invalid .mcpack: manifest.json not found")
        }
        return importPackDir(packRoot, fileName)
    }

    /** Imports one already-extracted pack directory (contains manifest.json). */
    private suspend fun importPackDir(packRoot: File, fileName: String): ImportResult {
        val manifestText = File(packRoot, "manifest.json").readText().removePrefix("\uFEFF")
        val manifest = parseJsonObject(manifestText)
        val header = manifest?.optJSONObject("header")
        val headerName = header?.optString("name")?.takeIf { it.isNotBlank() }
        val modules = manifest?.optJSONArray("modules")
        val types = ArrayList<String>()
        if (modules != null) for (i in 0 until modules.length()) {
            modules.optJSONObject(i)?.optString("type")?.let { types.add(it.lowercase(Locale.US)) }
        }
        val kind = when {
            types.any { it.contains("resources") } -> "resource"
            types.any { it.contains("data") || it.contains("behavior") || it.contains("script") } -> "behavior"
            else -> "resource"
        }
        val dirBase = if (kind == "resource") "packs/resource_packs" else "packs/behavior_packs"
        val baseName = sanitizeEntryName(headerName ?: fileName.substringBeforeLast('.'))
        return pushPackDir(packRoot, dirBase, baseName, kind)
    }

    private suspend fun pushPackDir(stageRoot: File, dirBase: String, baseName: String, kind: String): ImportResult {
        val listed = client.listResult(dirBase)
        val existing = listed.entries?.map { it.name }?.toSet()
            ?: return ImportResult(false, kind, emptyList(), "Cannot list $dirBase: ${listed.error}")
        val remoteName = uniqueName(baseName, existing)
        val mk = client.mkdir("$dirBase/$remoteName")
        if (!mk.optBoolean("ok", false)) {
            return ImportResult(false, kind, emptyList(), "Cannot create pack dir: ${mk.optString("error")}")
        }
        val copied = try {
            copyTreeToRemote(stageRoot, "$dirBase/$remoteName")
        } catch (e: Throwable) {
            CopyResult(false, 0, e.message ?: e.toString())
        }
        if (!copied.ok) {
            val cleaned = try {
                client.delete("$dirBase/$remoteName").optBoolean("ok", false)
            } catch (_: Throwable) {
                false
            }
            val suffix = if (cleaned) " (partial folder removed)" else " (partial folder remained)"
            return ImportResult(false, kind, listOf(remoteName),
                "Pack folder '$remoteName' copy failed$suffix: ${copied.error}")
        }
        val kindLabel = if (kind == "resource") "resource" else "behavior"
        return ImportResult(
            true, kindLabel, listOf(remoteName),
            "Imported $kindLabel pack '$remoteName' (${copied.files} files). Enable it for the active world in the Packs list."
        )
    }

    private suspend fun importMcAddon(zip: File, tmpRoot: File, fileName: String): ImportResult {
        val extractDir = File(tmpRoot, "addon_${System.nanoTime()}")
        extractZip(zip, extractDir)
        // Two common .mcaddon layouts are supported:
        //   1. nested .mcpack archives (e.g. Foo_RP.mcpack + Foo_BP.mcpack);
        //   2. pack folders at the archive root (e.g. VeinMiner_RP/manifest.json,
        //      VeinMiner_BP/manifest.json) or a single manifest.json at the root.
        val packFiles = findFiles(extractDir, ".mcpack")
        val packDirs = findPackDirs(extractDir)
        if (packFiles.isEmpty() && packDirs.isEmpty()) {
            return ImportResult(false, "addon", emptyList(),
                "No .mcpack entries or pack folders (manifest.json) found in .mcaddon")
        }
        val imported = ArrayList<String>()
        val details = ArrayList<String>()
        var anyOk = false
        for (pf in packFiles) {
            val r = importMcPack(pf, File(tmpRoot, "addon_part_${System.nanoTime()}"), pf.name)
            if (r.ok) {
                anyOk = true
                imported.addAll(r.imported)
                details.add(r.message)
            } else {
                details.add("FAILED ${pf.name}: ${r.message}")
            }
        }
        for (pd in packDirs) {
            val hint = if (pd == extractDir) fileName else pd.name
            val r = importPackDir(pd, hint)
            if (r.ok) {
                anyOk = true
                imported.addAll(r.imported)
                details.add(r.message)
            } else {
                details.add("FAILED ${pd.name}: ${r.message}")
            }
        }
        return ImportResult(
            anyOk, "addon", imported,
            if (anyOk) "Imported ${imported.size} pack(s):\n" + details.joinToString("\n")
            else "Addon import failed:\n" + details.joinToString("\n")
        )
    }

    private data class CopyResult(val ok: Boolean, val files: Int, val error: String)

    private suspend fun copyTreeToRemote(stageRoot: File, remotePrefix: String): CopyResult {
        var count = 0
        val stack = ArrayDeque<File>()
        stack.add(stageRoot)
        while (stack.isNotEmpty()) {
            val dir = stack.removeLast()
            val children = dir.listFiles() ?: continue
            for (f in children) {
                if (f.isDirectory) {
                    stack.add(f)
                } else if (f.isFile) {
                    val rel = f.relativeTo(stageRoot).invariantSeparatorsPath
                    val resp = client.copyIn(f.absolutePath, "$remotePrefix/$rel")
                    if (!resp.optBoolean("ok", false)) {
                        return CopyResult(false, count, "$rel: ${resp.optString("error")}")
                    }
                    count++
                }
            }
        }
        return CopyResult(true, count, "")
    }

    private fun extractZip(zip: File, destDir: File) {
        destDir.mkdirs()
        val destCanon = destDir.canonicalPath + File.separator
        ZipInputStream(FileInputStream(zip)).use { zis ->
            while (true) {
                val entry = zis.nextEntry ?: break
                val out = File(destDir, entry.name)
                val canon = out.canonicalPath
                if (!canon.startsWith(destCanon)) {
                    throw SecurityException("unsafe zip entry path: ${entry.name}")
                }
                if (entry.isDirectory) {
                    out.mkdirs()
                } else {
                    out.parentFile?.mkdirs()
                    FileOutputStream(out).use { zis.copyTo(it) }
                }
                zis.closeEntry()
            }
        }
    }

    private fun findDirWithFile(root: File, fileName: String): File? {
        val dirs = root.listFiles()?.filter { it.isDirectory } ?: return null
        for (d in dirs) {
            if (File(d, fileName).exists()) return d
        }
        // Search one level deeper.
        for (d in dirs) {
            val sub = d.listFiles()?.filter { it.isDirectory } ?: continue
            for (sd in sub) if (File(sd, fileName).exists()) return sd
        }
        return null
    }

    private fun findFiles(root: File, suffix: String): List<File> {
        val out = ArrayList<File>()
        val stack = ArrayDeque<File>()
        stack.add(root)
        while (stack.isNotEmpty()) {
            val d = stack.removeLast()
            val children = d.listFiles() ?: continue
            for (f in children) {
                if (f.isDirectory) stack.add(f)
                else if (f.name.lowercase(Locale.US).endsWith(suffix)) out.add(f)
            }
        }
        return out.sortedBy { it.absolutePath }
    }

    /**
     * Finds pack roots (directories containing manifest.json) inside an
     * extracted archive. Nested directories of a pack are not descended into,
     * and if the archive root itself is a pack only that root is returned.
     */
    private fun findPackDirs(root: File): List<File> {
        if (File(root, "manifest.json").exists()) return listOf(root)
        val out = ArrayList<File>()
        val stack = ArrayDeque<File>()
        stack.add(root)
        while (stack.isNotEmpty()) {
            val d = stack.removeLast()
            if (d != root && File(d, "manifest.json").exists()) {
                out.add(d)
                continue
            }
            d.listFiles()?.forEach { if (it.isDirectory) stack.add(it) }
        }
        return out.sortedBy { it.absolutePath }
    }

    private fun sanitizeFileName(name: String): String =
        name.substringAfterLast('/').substringAfterLast('\\').replace(Regex("[^A-Za-z0-9._ -]"), "_").take(80)

    /** Strips Bedrock formatting codes (e.g. "§l§b") and control characters from pack names. */
    private fun cleanPackName(name: String): String =
        name.replace(Regex("§."), "").replace(Regex("[\\x00-\\x1f]"), " ").replace(Regex("\\s+"), " ").trim()

    private fun sanitizeEntryName(name: String): String {
        val s = cleanPackName(name)
            .replace(Regex("[\\\\/:*?\"<>|]"), "_")
            .replace(Regex(" {2,}"), " ")
            .trim('.', ' ')
        return s.ifEmpty { "imported" }.take(48)
    }

    private fun uniqueName(base: String, existing: Set<String>): String {
        if (!existing.contains(base)) return base
        var n = 2
        while (existing.contains("$base-$n")) n++
        return "$base-$n"
    }
}
