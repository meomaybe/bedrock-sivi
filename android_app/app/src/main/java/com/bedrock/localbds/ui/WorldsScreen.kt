package com.bedrock.localbds.ui

import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.bedrock.localbds.core.AppController
import com.bedrock.localbds.core.PackInfo
import com.bedrock.localbds.core.RemoteEntry
import com.bedrock.localbds.data.ServerPropertiesRepository
import com.bedrock.localbds.data.WorldManager
import kotlinx.coroutines.launch
import java.io.File
import java.io.FileInputStream
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable
fun WorldsScreen(controller: AppController) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var worlds by remember { mutableStateOf<List<WorldManager.WorldInfo>>(emptyList()) }
    var activeWorld by remember { mutableStateOf<String?>(null) }
    var packs by remember { mutableStateOf<List<PackInfo>>(emptyList()) }
    var backups by remember { mutableStateOf<List<RemoteEntry>>(emptyList()) }
    var loading by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var importing by remember { mutableStateOf(false) }
    var exporting by remember { mutableStateOf(false) }
    var exportingFolder by remember { mutableStateOf<String?>(null) }
    var pendingExportFolder by remember { mutableStateOf<String?>(null) }
    var daemonOnline by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("") }

    var renameTarget by remember { mutableStateOf<String?>(null) }
    var renameText by remember { mutableStateOf("") }
    var deleteTarget by remember { mutableStateOf<String?>(null) }

    fun notify(text: String) {
        message = text
        Toast.makeText(context, text, Toast.LENGTH_SHORT).show()
    }

    fun exportFileName(folder: String): String {
        val safe = folder.replace(Regex("[^A-Za-z0-9._ -]"), "_").trim().ifEmpty { "world" }.take(48)
        val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())
        return "$safe-$stamp.mcworld"
    }

    fun refresh() {
        if (loading || importing || exporting) return
        loading = true
        scope.launch {
            try {
                val st = controller.client.status()
                daemonOnline = st.reachable && st.error == null
                if (daemonOnline) {
                    activeWorld = controller.worldManager.activeWorld()
                    worlds = controller.worldManager.listWorlds()
                    packs = controller.packManager.listPacks(activeWorld)
                    backups = controller.worldManager.listBackups()
                } else {
                    activeWorld = null
                    worlds = emptyList()
                    packs = emptyList()
                    backups = emptyList()
                }
            } catch (e: Throwable) {
                daemonOnline = false
                activeWorld = null
                worlds = emptyList()
                packs = emptyList()
                backups = emptyList()
                message = "Refresh failed: ${e.message}"
            } finally {
                loading = false
            }
        }
    }

    LaunchedEffect(Unit) { refresh() }

    fun runOp(label: String, block: suspend () -> String) {
        if (busy || importing || exporting) return
        busy = true
        scope.launch {
            try {
                val msg = block()
                notify(msg)
            } catch (e: Throwable) {
                notify("$label failed: ${e.message}")
            } finally {
                busy = false
                refresh()
            }
        }
    }

    val importLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocument()
    ) { uri ->
        if (uri != null && !importing) {
            importing = true
            message = "Importing selected archive via SAF → cache → rootd COPYIN…"
            scope.launch {
                try {
                    val res = controller.importer.import(uri)
                    notify(res.message)
                } catch (e: Throwable) {
                    notify("Import failed: ${e.message}")
                } finally {
                    importing = false
                    refresh()
                }
            }
        }
    }

    val exportLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.CreateDocument("application/octet-stream")
    ) { uri ->
        val folder = pendingExportFolder
        pendingExportFolder = null
        if (uri != null && folder != null && !exporting) {
            exporting = true
            exportingFolder = folder
            message = "Đang export '$folder' → .mcworld (world active giữ server chạy, thường 10–20 giây)…"
            scope.launch {
                val cacheDir = File(context.cacheDir, "exports").apply { mkdirs() }
                val tmp = File(cacheDir, exportFileName(folder))
                try {
                    val resp = controller.worldManager.exportMcWorld(folder, tmp)
                    if (!resp.optBoolean("ok", false)) {
                        notify("Export thất bại: ${resp.optString("error", "unknown error")}")
                    } else {
                        context.contentResolver.openOutputStream(uri, "wt")?.use { out ->
                            FileInputStream(tmp).use { input ->
                                val buf = ByteArray(256 * 1024)
                                while (true) {
                                    val n = input.read(buf)
                                    if (n <= 0) break
                                    out.write(buf, 0, n)
                                }
                                out.flush()
                            }
                        } ?: throw IllegalStateException("Không mở được file đích để ghi")
                        val mb = resp.optLong("mcworld_bytes") / (1024.0 * 1024.0)
                        val method = if (resp.optString("method") == "live") "live, server vẫn chạy" else "offline"
                        val sec = resp.optLong("duration_ms") / 1000.0
                        notify(
                            String.format(
                                Locale.US,
                                "Đã export '%s' → .mcworld (%.1f MB, %s, %.1fs, %d file)",
                                folder, mb, method, sec, resp.optInt("files", 0),
                            )
                        )
                    }
                } catch (e: Throwable) {
                    notify("Export failed: ${e.message}")
                } finally {
                    try { tmp.delete() } catch (_: Exception) {}
                    exporting = false
                    exportingFolder = null
                    refresh()
                }
            }
        }
    }

    Column(modifier = Modifier.fillMaxSize().padding(horizontal = 12.dp, vertical = 8.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Button(
                onClick = { importLauncher.launch(arrayOf("*/*")) },
                enabled = !busy && !importing && !loading && !exporting,
                modifier = Modifier.weight(1f),
            ) { Text(if (importing) "Importing…" else "Import .mcworld / .mcpack / .mcaddon") }
            OutlinedButton(onClick = { refresh() }, enabled = !busy && !importing && !loading && !exporting) {
                Text("Refresh")
            }
        }
        Spacer(Modifier.height(6.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            StatusPill(
                text = if (daemonOnline) "daemon OK" else "daemon offline",
                color = if (daemonOnline) Color(0xFF6FD08C) else Color(0xFFFF8080),
            )
            Spacer(Modifier.width(6.dp))
            Text(
                "Active world (level-name): ${activeWorld ?: "—"}",
                style = MaterialTheme.typography.labelMedium,
                color = Color(0xFFB6C2CF),
            )
            if (loading || importing || busy || exporting) {
                Spacer(Modifier.width(8.dp))
                CircularProgressIndicator(modifier = Modifier.width(16.dp).height(16.dp), strokeWidth = 2.dp)
            }
        }
        if (message.isNotEmpty()) {
            Text(
                message,
                style = MaterialTheme.typography.bodySmall,
                color = Color(0xFF9FB0C0),
                modifier = Modifier.padding(top = 4.dp),
            )
        }
        if (!daemonOnline) {
            Text(
                "Daemon bds_rootd chưa chạy hoặc chưa xác thực được. Vào Dashboard để khởi động daemon (su -c một lần). " +
                    "Import/backup/clone cần daemon vì thao tác trên ${com.bedrock.localbds.root.RootLauncher.BASE_DIR}.",
                style = MaterialTheme.typography.bodySmall,
                color = Color(0xFFFFC46B),
                modifier = Modifier.padding(top = 4.dp),
            )
        }

        LazyColumn(
            modifier = Modifier.weight(1f).fillMaxWidth(),
            contentPadding = PaddingValues(vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            item { SectionTitle("Worlds (${worlds.size})") }
            if (worlds.isEmpty()) {
                item {
                    Text(
                        if (daemonOnline) "Chưa có world trong /data/local/tmp/native_bds/worlds. Hãy Import .mcworld."
                        else "Daemon offline — không liệt kê được world.",
                        style = MaterialTheme.typography.bodySmall,
                        color = Color(0xFF9FB0C0),
                    )
                }
            }
            items(worlds, key = { "w:${it.folder}" }) { w ->
                val actionScroll = androidx.compose.foundation.rememberScrollState()
                Card(colors = CardDefaults.cardColors(containerColor = Color(0xFF151D25))) {
                    Column(modifier = Modifier.fillMaxWidth().padding(10.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(w.displayName, fontWeight = FontWeight.SemiBold, color = Color(0xFFE8EEF4))
                                Text(
                                    "folder: ${w.folder}",
                                    style = MaterialTheme.typography.labelSmall,
                                    fontFamily = FontFamily.Monospace,
                                    color = Color(0xFF9FB0C0),
                                )
                            }
                            if (w.active) StatusPill("ACTIVE", Color(0xFF6FD08C))
                        }
                        Spacer(Modifier.height(6.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth().horizontalScroll(actionScroll),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            if (!w.active) {
                                OutlinedButton(
                                    onClick = {
                                        runOp("Set active") {
                                            val res = controller.worldManager.setActiveWorld(w.folder)
                                            if (res.ok) "level-name=${w.folder}. Restart the loader to load this world." else res.message
                                        }
                                    },
                                    enabled = !busy && !importing && !exporting,
                                ) { Text("Set active") }
                            }
                            OutlinedButton(
                                onClick = {
                                    pendingExportFolder = w.folder
                                    exportLauncher.launch(exportFileName(w.folder))
                                },
                                enabled = !busy && !importing && !exporting && daemonOnline,
                            ) {
                                Text(if (exporting && exportingFolder == w.folder) "Exporting…" else "Export .mcworld")
                            }
                            OutlinedButton(
                                onClick = {
                                    runOp("Backup") {
                                        val jo = controller.worldManager.backupWorld(w.folder)
                                        if (jo.optBoolean("ok", false)) "Backed up to ${jo.optString("backup_rel")}"
                                        else "Backup failed: ${jo.optString("error")}"
                                    }
                                },
                                enabled = !busy && !importing && !exporting,
                            ) { Text("Backup") }
                            OutlinedButton(
                                onClick = {
                                    runOp("Clone") {
                                        val jo = controller.worldManager.cloneWorld(w.folder)
                                        if (jo.optBoolean("ok", false)) "Cloned to worlds/${jo.optString("new_world")}"
                                        else "Clone failed: ${jo.optString("error")}"
                                    }
                                },
                                enabled = !busy && !importing && !exporting,
                            ) { Text("Clone") }
                            OutlinedButton(
                                onClick = {
                                    renameTarget = w.folder
                                    renameText = w.folder
                                },
                                enabled = !busy && !importing && !exporting,
                            ) { Text("Rename") }
                            OutlinedButton(
                                onClick = {
                                    if (w.active) notify("Không xoá world đang active. Hãy đặt world khác làm active rồi restart trước.")
                                    else deleteTarget = w.folder
                                },
                                enabled = !busy && !importing && !exporting,
                            ) { Text("Delete", color = Color(0xFFFF8080)) }
                        }
                    }
                }
            }

            item { SectionTitle("World backups (${backups.size})") }
            if (backups.isEmpty()) {
                item {
                    Text(
                        "Chưa có backup world (lưu trong backups/worlds/ trên thiết bị).",
                        style = MaterialTheme.typography.bodySmall,
                        color = Color(0xFF9FB0C0),
                    )
                }
            }
            items(backups, key = { "b:${it.name}" }) { b ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(8.dp))
                        .background(Color(0xFF141C24))
                        .padding(horizontal = 10.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        b.name,
                        style = MaterialTheme.typography.labelMedium,
                        fontFamily = FontFamily.Monospace,
                        color = Color(0xFFD6E2EE),
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(
                        onClick = {
                            runOp("Restore") {
                                val base = Regex("^(.*)-\\d{8}-\\d{6}$").find(b.name)?.groupValues?.get(1) ?: b.name
                                val jo = controller.worldManager.restoreBackup(b.name, base)
                                if (jo.optBoolean("ok", false)) "Restored as worlds/${jo.optString("restored_as")}. Set active if needed."
                                else "Restore failed: ${jo.optString("error")}"
                            }
                        },
                        enabled = !busy && !importing && !exporting,
                    ) { Text("Restore") }
                }
            }

            item { SectionTitle("Packs (${packs.size})") }
            if (packs.isEmpty()) {
                item {
                    Text(
                        if (daemonOnline) "Chưa có pack nào trong packs/resource_packs hoặc packs/behavior_packs. Hãy Import .mcpack/.mcaddon."
                        else "Daemon offline — không liệt kê được pack.",
                        style = MaterialTheme.typography.bodySmall,
                        color = Color(0xFF9FB0C0),
                    )
                }
            }
            items(packs, key = { "p:${it.directory}" }) { p ->
                Card(colors = CardDefaults.cardColors(containerColor = Color(0xFF151D25))) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(p.name, fontWeight = FontWeight.SemiBold, color = Color(0xFFE8EEF4))
                            Text(
                                "${p.kind} • v${p.version.joinToString(".")}",
                                style = MaterialTheme.typography.labelSmall,
                                color = Color(0xFF9FB0C0),
                            )
                            Text(
                                p.packId.ifEmpty { "(manifest không có header.uuid)" },
                                style = MaterialTheme.typography.labelSmall,
                                fontFamily = FontFamily.Monospace,
                                fontSize = 10.sp,
                                color = Color(0xFF9FB0C0),
                            )
                            Text(
                                p.directory,
                                style = MaterialTheme.typography.labelSmall,
                                fontFamily = FontFamily.Monospace,
                                fontSize = 10.sp,
                                color = Color(0xFF6F8195),
                            )
                        }
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            Switch(
                                checked = p.enabled,
                                enabled = !busy && !importing && !exporting && !activeWorld.isNullOrBlank(),
                                onCheckedChange = { enable ->
                                    runOp(if (enable) "Enable pack" else "Disable pack") {
                                        val resp = controller.packManager.setPackEnabled(p, enable, activeWorld)
                                        if (resp.optBoolean("ok", false)) {
                                            "${if (enable) "Enabled" else "Disabled"} '${p.name}' for world '$activeWorld'. Restart the loader to apply."
                                        } else {
                                            "Pack update failed: ${resp.optString("error")}"
                                        }
                                    }
                                },
                            )
                            Text(
                                if (p.enabled) "ON" else "OFF",
                                style = MaterialTheme.typography.labelSmall,
                                color = if (p.enabled) Color(0xFF6FD08C) else Color(0xFF9FB0C0),
                            )
                        }
                    }
                }
            }

            item {
                Text(
                    "Toggle pack sửa world_resource_packs.json / world_behavior_packs.json của world active " +
                        "(server.properties → level-name). World pack thực sự được Bedrock nạp khi world khởi động, " +
                        "nên cần Restart loader sau khi đổi. Import đi qua SAF → cacheDir → rootd COPYIN (không cần " +
                        "quyền storage ngoài). Chỉ áp dụng cho world/pack Bedrock hợp lệ (có level.dat / manifest.json).",
                    style = MaterialTheme.typography.labelSmall,
                    color = Color(0xFF8FA1B3),
                )
            }
            item {
                Text(
                    "Export .mcworld: chọn nơi lưu qua SAF (CreateDocument). World đang active và server đang chạy " +
                        "được Helix export trực tiếp (không cần dừng server, thường ~10–20 giây, RAM server tăng tạm thời); " +
                        "world khác hoặc khi server đã dừng sẽ export offline bằng tiến trình helix ngắn. File .mcworld " +
                        "là ZIP không nén có level.dat ở gốc, mở được bằng Minecraft Bedrock/BDS.",
                    style = MaterialTheme.typography.labelSmall,
                    color = Color(0xFF8FA1B3),
                )
            }
            item { Spacer(Modifier.height(12.dp)) }
        }
    }

    if (renameTarget != null) {
        val target = renameTarget!!
        AlertDialog(
            onDismissRequest = { if (!busy) renameTarget = null },
            title = { Text("Rename world") },
            text = {
                Column {
                    Text(
                        "Đổi tên thư mục worlds/$target. Nếu đây là world active, level-name sẽ được cập nhật theo.",
                        style = MaterialTheme.typography.bodySmall,
                        color = Color(0xFF9FB0C0),
                    )
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        value = renameText,
                        onValueChange = { renameText = it },
                        singleLine = true,
                        label = { Text("New folder name") },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        val newName = renameText.trim()
                        renameTarget = null
                        runOp("Rename") {
                            val jo = controller.worldManager.renameWorld(target, newName)
                            if (jo.optBoolean("ok", false)) {
                                val updateErr = jo.optString("active_world_error")
                                "Renamed '$target' → '$newName'" + when {
                                    jo.optBoolean("active_world_updated", false) -> " (level-name updated)"
                                    updateErr.isNotBlank() -> " (WARNING: level-name NOT updated: $updateErr)"
                                    else -> ""
                                }
                            } else {
                                "Rename failed: ${jo.optString("error")}"
                            }
                        }
                    },
                    enabled = !busy && !importing && !exporting &&
                        renameText.trim().isNotEmpty() && renameText.trim() != target,
                ) { Text("Rename") }
            },
            dismissButton = {
                TextButton(onClick = { renameTarget = null }, enabled = !busy) { Text("Cancel") }
            },
        )
    }

    if (deleteTarget != null) {
        val target = deleteTarget!!
        AlertDialog(
            onDismissRequest = { if (!busy) deleteTarget = null },
            title = { Text("Delete world?") },
            text = {
                Text(
                    "Xoá vĩnh viễn worlds/$target trên thiết bị (không thể hoàn tác). Hãy Backup trước nếu cần giữ lại.",
                    style = MaterialTheme.typography.bodySmall,
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        deleteTarget = null
                        runOp("Delete") {
                            val jo = controller.worldManager.deleteWorld(target)
                            if (jo.optBoolean("ok", false)) "Deleted worlds/$target" else "Delete failed: ${jo.optString("error")}"
                        }
                    },
                    enabled = !busy && !importing && !exporting,
                ) { Text("Delete", color = Color(0xFFFF8080)) }
            },
            dismissButton = {
                TextButton(onClick = { deleteTarget = null }, enabled = !busy) { Text("Cancel") }
            },
        )
    }
}
