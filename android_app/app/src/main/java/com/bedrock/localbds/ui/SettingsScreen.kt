package com.bedrock.localbds.ui

import android.content.Context
import android.widget.Toast
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.bedrock.localbds.core.AppController
import com.bedrock.localbds.core.RemoteEntry
import com.bedrock.localbds.core.ValidationResult
import com.bedrock.localbds.data.ServerPropertiesRepository
import com.bedrock.localbds.data.ServerPropertiesRepository.FieldType
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable
fun SettingsScreen(controller: AppController) {
    val context = LocalContext.current
    val prefs = remember { context.getSharedPreferences("bds_settings_ui", Context.MODE_PRIVATE) }
    var section by remember { mutableStateOf(prefs.getString("section", "props") ?: "props") }

    Column(modifier = Modifier.fillMaxSize().padding(horizontal = 12.dp, vertical = 8.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            FilterChip(
                selected = section == "props",
                onClick = {
                    section = "props"
                    prefs.edit().putString("section", "props").apply()
                },
                label = { Text("server.properties") },
            )
            FilterChip(
                selected = section == "live",
                onClick = {
                    section = "live"
                    prefs.edit().putString("section", "live").apply()
                },
                label = { Text("Live (world)") },
            )
            FilterChip(
                selected = section == "offsets",
                onClick = {
                    section = "offsets"
                    prefs.edit().putString("section", "offsets").apply()
                },
                label = { Text("bds_offsets.json") },
            )
        }
        Spacer(Modifier.height(4.dp))
        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            when (section) {
                "live" -> LiveWorldSettings(controller)
                "offsets" -> OffsetsEditor(controller)
                else -> ServerPropertiesEditor(controller)
            }
        }
    }
}

// ---------------------------------------------------------------------------
// server.properties editor
// ---------------------------------------------------------------------------

@Composable
private fun ServerPropertiesEditor(controller: AppController) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val repo = controller.propsRepo

    var raw by remember { mutableStateOf(ServerPropertiesRepository.DEFAULT_TEMPLATE) }
    var fromRemote by remember { mutableStateOf(false) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var dirty by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("") }
    var validation by remember { mutableStateOf<ValidationResult?>(null) }
    var tab by remember { mutableStateOf(0) } // 0 = Form, 1 = Raw, 2 = Backups
    var backups by remember { mutableStateOf<List<RemoteEntry>>(emptyList()) }
    var backupsNote by remember { mutableStateOf("") }

    fun notify(text: String) {
        message = text
        Toast.makeText(context, text, Toast.LENGTH_SHORT).show()
    }

    fun reloadBackups() {
        scope.launch {
            val st = try { controller.client.status() } catch (_: Throwable) { null }
            if (st == null || !st.reachable || st.error != null) {
                backups = emptyList()
                backupsNote = "Daemon offline — backup list unavailable (backups live in data/backups on device)."
                return@launch
            }
            backups = repo.listBackups()
            backupsNote = if (backups.isEmpty()) "No backups yet. A backup is created automatically on every save." else ""
        }
    }

    fun reload() {
        if (busy) return
        busy = true
        scope.launch {
            try {
                val res = repo.load()
                raw = res.raw
                fromRemote = res.fromRemote
                loadError = res.error
                dirty = false
                validation = null
                message = if (res.fromRemote) "Loaded from ${ServerPropertiesRepository.REMOTE_PATH}" else if (res.error == null) "Loaded" else ""
            } finally {
                busy = false
                reloadBackups()
            }
        }
    }

    LaunchedEffect(Unit) {
        busy = true
        try {
            val res = repo.load()
            raw = res.raw
            fromRemote = res.fromRemote
            loadError = res.error
            dirty = false
            message = if (res.fromRemote) "Loaded from ${ServerPropertiesRepository.REMOTE_PATH}" else ""
        } finally {
            busy = false
            reloadBackups()
        }
    }

    val values = remember(raw) { repo.map(raw) }

    fun setField(key: String, value: String) {
        raw = repo.upsert(raw, key, value)
        dirty = true
        validation = null
    }

    Column(modifier = Modifier.fillMaxSize()) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            StatusPill(
                text = if (fromRemote) "remote: data/server.properties" else "local copy",
                color = if (fromRemote) Color(0xFF6FD08C) else Color(0xFFFFC46B),
            )
            if (dirty) {
                Spacer(Modifier.width(6.dp))
                StatusPill(text = "unsaved", color = Color(0xFFFFC46B))
            }
            Spacer(Modifier.weight(1f))
            Text(
                "Next restart — tab Live (world) applies realtime",
                style = MaterialTheme.typography.labelSmall,
                color = Color(0xFF9FB0C0),
            )
        }
        Spacer(Modifier.height(6.dp))

        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            FilterChip(selected = tab == 0, onClick = { tab = 0 }, label = { Text("Form") })
            FilterChip(selected = tab == 1, onClick = { tab = 1 }, label = { Text("Raw") })
            FilterChip(selected = tab == 2, onClick = { tab = 2; reloadBackups() }, label = { Text("Backups (${backups.size})") })
        }

        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(vertical = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Button(
                onClick = {
                    if (busy) return@Button
                    busy = true
                    scope.launch {
                        try {
                            val res = repo.save(raw)
                            validation = res.validation
                            notify(res.message)
                            if (res.ok) {
                                dirty = false
                                fromRemote = res.remoteWritten
                                loadError = null
                            }
                        } catch (e: Throwable) {
                            notify("Save failed: ${e.message}")
                        } finally {
                            busy = false
                            reloadBackups()
                        }
                    }
                },
                enabled = !busy && dirty,
            ) { Text(if (busy) "Saving…" else "Save") }
            OutlinedButton(
                onClick = {
                    validation = repo.validate(raw)
                    notify(if (validation?.ok == true) "Validation OK" else "Validation failed")
                },
                enabled = !busy,
            ) { Text("Validate") }
            OutlinedButton(onClick = { reload() }, enabled = !busy) { Text("Reload") }
        }

        if (message.isNotEmpty()) {
            Text(
                message,
                style = MaterialTheme.typography.bodySmall,
                color = if (message.startsWith("Save failed") || message.startsWith("Validation failed")) Color(0xFFFF8080) else Color(0xFF9FB0C0),
                modifier = Modifier.padding(bottom = 4.dp),
            )
        }
        loadError?.takeIf { it.isNotBlank() }?.let { err ->
            Text(err, style = MaterialTheme.typography.bodySmall, color = Color(0xFFFFC46B), modifier = Modifier.padding(bottom = 4.dp))
        }
        validation?.let { v ->
            if (v.errors.isNotEmpty()) {
                Text(
                    "Errors:\n" + v.errors.joinToString("\n") { "• $it" },
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFFFF8080),
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
            if (v.warnings.isNotEmpty()) {
                Text(
                    "Warnings:\n" + v.warnings.joinToString("\n") { "• $it" },
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFFFFC46B),
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
            if (v.ok && v.warnings.isEmpty()) {
                Text("All checks passed.", style = MaterialTheme.typography.bodySmall, color = Color(0xFF6FD08C), modifier = Modifier.padding(bottom = 4.dp))
            }
        }

        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            when (tab) {
                0 -> Column(
                    modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    ServerPropertiesRepository.COMMON_KEYS.forEach { field ->
                        val current = values[field.key] ?: ""
                        when (field.type) {
                            FieldType.OPTIONS -> {
                                Column {
                                    Text(
                                        "${field.label}  (${field.key})",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = Color(0xFFB6C2CF),
                                    )
                                    Row(
                                        modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        field.options.forEach { opt ->
                                            FilterChip(
                                                selected = current.trim() == opt,
                                                onClick = { setField(field.key, opt) },
                                                label = { Text(opt, fontSize = 12.sp) },
                                            )
                                        }
                                    }
                                }
                            }
                            FieldType.INT -> OutlinedTextField(
                                value = current,
                                onValueChange = { setField(field.key, it) },
                                label = { Text("${field.label}  (${field.key})") },
                                placeholder = { Text(field.placeholder) },
                                singleLine = true,
                                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                                modifier = Modifier.fillMaxWidth(),
                            )
                            FieldType.TEXT -> OutlinedTextField(
                                value = current,
                                onValueChange = { setField(field.key, it) },
                                label = { Text("${field.label}  (${field.key})") },
                                placeholder = { Text(field.placeholder) },
                                singleLine = true,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                    val knownKeys = ServerPropertiesRepository.COMMON_KEYS.map { it.key }.toSet()
                    val extra = values.filterKeys { !knownKeys.contains(it) }
                    if (extra.isNotEmpty()) {
                        SectionTitle("Other keys in file")
                        extra.forEach { (k, v) ->
                            Text(
                                "$k = $v",
                                style = MaterialTheme.typography.bodySmall,
                                fontFamily = FontFamily.Monospace,
                                color = Color(0xFFB6C2CF),
                            )
                        }
                        Text(
                            "Edit these in the Raw tab.",
                            style = MaterialTheme.typography.labelSmall,
                            color = Color(0xFF9FB0C0),
                        )
                    }
                    Spacer(Modifier.height(12.dp))
                }
                1 -> OutlinedTextField(
                    value = raw,
                    onValueChange = {
                        raw = it
                        dirty = true
                        validation = null
                    },
                    modifier = Modifier.fillMaxSize(),
                    textStyle = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 12.sp),
                    label = { Text("Raw server.properties") },
                )
                else -> LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (backupsNote.isNotEmpty()) {
                        item {
                            Text(backupsNote, style = MaterialTheme.typography.bodySmall, color = Color(0xFF9FB0C0))
                        }
                    }
                    items(backups) { b ->
                        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(b.name, fontFamily = FontFamily.Monospace, fontSize = 12.sp)
                                Text(
                                    "${b.size} bytes",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = Color(0xFF9FB0C0),
                                )
                            }
                            TextButton(
                                onClick = {
                                    if (busy) return@TextButton
                                    busy = true
                                    scope.launch {
                                        try {
                                            val res = repo.restoreBackup(b.name)
                                            validation = res.validation
                                            notify(
                                                when {
                                                    !res.ok -> res.message
                                                    res.remoteWritten -> "Restored ${b.name}"
                                                    else -> "Restored locally only (daemon offline)"
                                                }
                                            )
                                            if (res.ok) {
                                                val loaded = repo.load()
                                                raw = loaded.raw
                                                fromRemote = loaded.fromRemote
                                                loadError = loaded.error
                                                dirty = false
                                            }
                                        } catch (e: Throwable) {
                                            notify("Restore failed: ${e.message}")
                                        } finally {
                                            busy = false
                                            reloadBackups()
                                        }
                                    }
                                },
                                enabled = !busy,
                            ) { Text("Restore") }
                        }
                    }
                    item { Spacer(Modifier.height(12.dp)) }
                }
            }
        }
    }
}

// ---------------------------------------------------------------------------
// bds_offsets.json editor
// ---------------------------------------------------------------------------

private data class OffsetField(val key: String, val label: String, val hint: String = "")

private val OFFSET_FIELDS = listOf(
    OffsetField("entry", "entry (function symbol)", "server_instance_initialize_server"),
    OffsetField("entry_mode", "entry_mode", "sret_x8"),
    OffsetField("this_size", "this_size", "0x3a0"),
    OffsetField("args_size", "args_size", "0x800"),
    OffsetField("ret_size", "ret_size", "0x400"),
    OffsetField("jni_onload", "jni_onload", "0x..."),
    OffsetField("gameactivity_initialize_native", "gameactivity_initialize_native", "0x..."),
    OffsetField("gameactivity_on_create", "gameactivity_on_create", "0x..."),
    OffsetField("app_platform_set_storage_external", "app_platform_set_storage_external", "0x..."),
    OffsetField("app_platform_set_storage_appdata", "app_platform_set_storage_appdata", "0x..."),
    OffsetField("server_instance_factory", "server_instance_factory", "0x..."),
    OffsetField("server_instance_ctor", "server_instance_ctor", "0x..."),
    OffsetField("server_instance_bootstrap", "server_instance_bootstrap", "0x..."),
    OffsetField("server_instance_initialize_server", "server_instance_initialize_server", "0x..."),
)

private fun offsetsFieldValues(raw: String): Map<String, String> {
    val out = LinkedHashMap<String, String>()
    try {
        val jo = JSONObject(raw.removePrefix("\uFEFF"))
        for (f in OFFSET_FIELDS) {
            if (jo.has(f.key) && !jo.isNull(f.key)) out[f.key] = jo.opt(f.key)?.toString() ?: ""
        }
    } catch (_: Exception) {
    }
    return out
}

private fun offsetsCallCtor(raw: String): Boolean = try {
    JSONObject(raw.removePrefix("\uFEFF")).optBoolean("call_ctor", false)
} catch (_: Exception) {
    false
}

private fun offsetsSetString(raw: String, key: String, value: String): String = try {
    val jo = JSONObject(raw.removePrefix("\uFEFF"))
    jo.put(key, value)
    jo.toString(2) + "\n"
} catch (_: Exception) {
    raw
}

private fun offsetsSetBool(raw: String, key: String, value: Boolean): String = try {
    val jo = JSONObject(raw.removePrefix("\uFEFF"))
    jo.put(key, value)
    jo.toString(2) + "\n"
} catch (_: Exception) {
    raw
}

private fun prettyJson(raw: String): String = try {
    JSONObject(raw.removePrefix("\uFEFF")).toString(2) + "\n"
} catch (_: Exception) {
    raw
}

@Composable
private fun OffsetsEditor(controller: AppController) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val repo = controller.offsetsRepo

    var raw by remember { mutableStateOf(com.bedrock.localbds.data.OffsetsRepository.DEFAULT_TEMPLATE) }
    var fromRemote by remember { mutableStateOf(false) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var dirty by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("") }
    var validation by remember { mutableStateOf<ValidationResult?>(null) }
    var tab by remember { mutableStateOf(0) } // 0 = Form, 1 = Raw, 2 = Backups
    var backups by remember { mutableStateOf<List<RemoteEntry>>(emptyList()) }
    var backupsNote by remember { mutableStateOf("") }

    fun notify(text: String) {
        message = text
        Toast.makeText(context, text, Toast.LENGTH_SHORT).show()
    }

    fun reloadBackups() {
        scope.launch {
            val st = try { controller.client.status() } catch (_: Throwable) { null }
            if (st == null || !st.reachable || st.error != null) {
                backups = emptyList()
                backupsNote = "Daemon offline — backup list unavailable."
                return@launch
            }
            backups = repo.listBackups()
            backupsNote = if (backups.isEmpty()) "No backups yet. A backup is created automatically on every save." else ""
        }
    }

    fun applyLoaded() {
        scope.launch {
            try {
                val res = repo.load()
                raw = res.raw
                fromRemote = res.fromRemote
                loadError = res.error
                dirty = false
                validation = null
                message = if (res.fromRemote) "Loaded from ${com.bedrock.localbds.data.OffsetsRepository.REMOTE_PATH}" else ""
            } finally {
                busy = false
                reloadBackups()
            }
        }
    }

    fun reload() {
        if (busy) return
        busy = true
        applyLoaded()
    }

    LaunchedEffect(Unit) {
        busy = true
        applyLoaded()
    }

    val jsonValid = remember(raw) {
        try { JSONObject(raw.removePrefix("\uFEFF")); true } catch (_: Exception) { false }
    }
    val values = remember(raw) { offsetsFieldValues(raw) }
    val callCtor = remember(raw) { offsetsCallCtor(raw) }

    fun setField(key: String, value: String) {
        raw = offsetsSetString(raw, key, value)
        dirty = true
        validation = null
    }

    Column(modifier = Modifier.fillMaxSize()) {
        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            StatusPill(
                text = if (fromRemote) "remote: bds_offsets.json" else "local copy",
                color = if (fromRemote) Color(0xFF6FD08C) else Color(0xFFFFC46B),
            )
            if (dirty) {
                Spacer(Modifier.width(6.dp))
                StatusPill(text = "unsaved", color = Color(0xFFFFC46B))
            }
            Spacer(Modifier.weight(1f))
            Text(
                "Offsets are device-specific",
                style = MaterialTheme.typography.labelSmall,
                color = Color(0xFF9FB0C0),
            )
        }
        Spacer(Modifier.height(6.dp))
        Text(
            "Bds_offsets.json chỉ là dữ liệu cấu hình cho loader; các offset trong repo được suy ra từ phân tích tĩnh " +
                "một bản libminecraftpe.so cụ thể. Nếu APK game khác bản, hãy chạy lại pairip_probe.sh / phân tích để cập nhật. " +
                "Hai điểm chưa được xác minh runtime: PairIP check và object graph ServerInstance(0x3a0)/StartupArguments(0x800) " +
                "— xem docs/NATIVE_APP_LIMITATIONS.md.",
            style = MaterialTheme.typography.bodySmall,
            color = Color(0xFFFFC46B),
        )
        Spacer(Modifier.height(6.dp))
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            FilterChip(selected = tab == 0, onClick = { tab = 0 }, label = { Text("Form") })
            FilterChip(selected = tab == 1, onClick = { tab = 1 }, label = { Text("Raw") })
            FilterChip(selected = tab == 2, onClick = { tab = 2; reloadBackups() }, label = { Text("Backups (${backups.size})") })
        }
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(vertical = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Button(
                onClick = {
                    if (busy) return@Button
                    busy = true
                    scope.launch {
                        try {
                            val res = repo.save(raw)
                            validation = res.validation
                            notify(res.message)
                            if (res.ok) {
                                dirty = false
                                fromRemote = res.remoteWritten
                                loadError = null
                            }
                        } catch (e: Throwable) {
                            notify("Save failed: ${e.message}")
                        } finally {
                            busy = false
                            reloadBackups()
                        }
                    }
                },
                enabled = !busy && dirty,
            ) { Text(if (busy) "Saving…" else "Save") }
            OutlinedButton(
                onClick = {
                    validation = repo.validate(raw)
                    notify(if (validation?.ok == true) "Validation OK" else "Validation failed")
                },
                enabled = !busy,
            ) { Text("Validate") }
            OutlinedButton(
                onClick = {
                    raw = prettyJson(raw)
                    dirty = true
                    validation = null
                },
                enabled = !busy && jsonValid,
            ) { Text("Format") }
            OutlinedButton(onClick = { reload() }, enabled = !busy) { Text("Reload") }
        }
        if (message.isNotEmpty()) {
            Text(
                message,
                style = MaterialTheme.typography.bodySmall,
                color = if (message.startsWith("Save failed") || message.startsWith("Validation failed")) Color(0xFFFF8080) else Color(0xFF9FB0C0),
                modifier = Modifier.padding(bottom = 4.dp),
            )
        }
        loadError?.takeIf { it.isNotBlank() }?.let { err ->
            Text(err, style = MaterialTheme.typography.bodySmall, color = Color(0xFFFFC46B), modifier = Modifier.padding(bottom = 4.dp))
        }
        validation?.let { v ->
            if (v.errors.isNotEmpty()) {
                Text(
                    "Errors:\n" + v.errors.joinToString("\n") { "• $it" },
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFFFF8080),
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
            if (v.warnings.isNotEmpty()) {
                Text(
                    "Warnings:\n" + v.warnings.joinToString("\n") { "• $it" },
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFFFFC46B),
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
            if (v.ok && v.warnings.isEmpty()) {
                Text("JSON hợp lệ.", style = MaterialTheme.typography.bodySmall, color = Color(0xFF6FD08C), modifier = Modifier.padding(bottom = 4.dp))
            }
        }

        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            when (tab) {
                0 -> Column(
                    modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (!jsonValid) {
                        Text(
                            "Raw JSON hiện không hợp lệ — sửa ở tab Raw trước khi dùng form.",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFFFF8080),
                            modifier = Modifier.padding(bottom = 4.dp),
                        )
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("call_ctor", style = MaterialTheme.typography.labelMedium, color = Color(0xFFB6C2CF))
                            Text(
                                "Gọi constructor ServerInstance trước bootstrap (tùy chọn, rủi ro cao).",
                                style = MaterialTheme.typography.labelSmall,
                                color = Color(0xFF9FB0C0),
                            )
                        }
                        Switch(
                            checked = callCtor,
                            onCheckedChange = { checked ->
                                raw = offsetsSetBool(raw, "call_ctor", checked)
                                dirty = true
                                validation = null
                            },
                            enabled = jsonValid,
                        )
                    }
                    OFFSET_FIELDS.forEach { field ->
                        val current = values[field.key] ?: ""
                        OutlinedTextField(
                            value = current,
                            onValueChange = { setField(field.key, it) },
                            label = { Text("${field.label}  (${field.key})") },
                            placeholder = { Text(field.hint) },
                            singleLine = true,
                            enabled = jsonValid,
                            textStyle = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 13.sp),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    Spacer(Modifier.height(12.dp))
                }
                1 -> OutlinedTextField(
                    value = raw,
                    onValueChange = {
                        raw = it
                        dirty = true
                        validation = null
                    },
                    modifier = Modifier.fillMaxSize(),
                    textStyle = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 12.sp),
                    label = { Text("Raw bds_offsets.json") },
                )
                else -> LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (backupsNote.isNotEmpty()) {
                        item {
                            Text(backupsNote, style = MaterialTheme.typography.bodySmall, color = Color(0xFF9FB0C0))
                        }
                    }
                    items(backups) { b ->
                        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(b.name, fontFamily = FontFamily.Monospace, fontSize = 12.sp)
                                Text("${b.size} bytes", style = MaterialTheme.typography.labelSmall, color = Color(0xFF9FB0C0))
                            }
                            TextButton(
                                onClick = {
                                    if (busy) return@TextButton
                                    busy = true
                                    scope.launch {
                                        try {
                                            val content = controller.client.readText(
                                                "${com.bedrock.localbds.data.OffsetsRepository.BACKUP_DIR}/${b.name}"
                                            )
                                            if (content == null) {
                                                notify("Cannot read backup ${b.name}")
                                            } else {
                                                raw = content
                                                dirty = true
                                                validation = null
                                                notify("Loaded ${b.name} into editor — press Save to apply")
                                            }
                                        } catch (e: Throwable) {
                                            notify("Load backup failed: ${e.message}")
                                        } finally {
                                            busy = false
                                        }
                                    }
                                },
                                enabled = !busy,
                            ) { Text("Load") }
                        }
                    }
                    item { Spacer(Modifier.height(12.dp)) }
                }
            }
        }
    }
}
