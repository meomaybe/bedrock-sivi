package com.bedrock.localbds.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.SystemClock
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.bedrock.localbds.core.AppController
import com.bedrock.localbds.core.DaemonStatus
import com.bedrock.localbds.core.LogEntry
import com.bedrock.localbds.core.parseJsonObject
import com.bedrock.localbds.nativebridge.NativeBridge
import com.bedrock.localbds.root.RootLauncher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable
fun DashboardScreen(controller: AppController) {
    val scope = rememberCoroutineScope()
    val context = LocalContext.current

    var status by remember { mutableStateOf(DaemonStatus()) }
    // Default to the native real-server mode (Helix 1.26.70, no box64); the
    // experimental loader modes (headless_loader / jni_gameactivity_host) stay
    // selectable.
    var mode by remember { mutableStateOf("helix") }
    var busy by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("") }

    var logRaw by remember { mutableStateOf("") }
    var logEntries by remember { mutableStateOf<List<LogEntry>>(emptyList()) }
    var logTags by remember { mutableStateOf<List<String>>(emptyList()) }
    var tagFilter by remember { mutableStateOf("ALL") }
    var levelFilter by remember { mutableStateOf("ALL") }
    var query by remember { mutableStateOf("") }
    var autoRefresh by remember { mutableStateOf(true) }
    var exportText by remember { mutableStateOf("") }

    var prevCpuTicks by remember { mutableStateOf<Long?>(null) }
    var prevCpuAt by remember { mutableStateOf(0L) }
    var cpuPercent by remember { mutableStateOf<Double?>(null) }

    fun toast(text: String) {
        message = text
        Toast.makeText(context, text, Toast.LENGTH_SHORT).show()
    }

    fun parseTags(raw: String) {
        val jo = parseJsonObject(NativeBridge.nativeParseLog(raw)) ?: return
        val arr = jo.optJSONArray("lines") ?: return
        val set = LinkedHashSet<String>()
        for (i in 0 until arr.length()) {
            val t = arr.optJSONObject(i)?.optString("tag") ?: continue
            if (t.isNotEmpty() && t != "raw") set.add(t)
        }
        logTags = set.take(24)
    }

    fun filterLogs(raw: String) {
        val jo = parseJsonObject(
            NativeBridge.nativeFilterLog(raw, if (tagFilter == "ALL") "" else tagFilter,
                if (levelFilter == "ALL") "" else levelFilter, query, 400)
        )
        val arr = jo?.optJSONArray("lines") ?: JSONArray()
        val out = ArrayList<LogEntry>(arr.length())
        val exported = StringBuilder()
        for (i in 0 until arr.length()) {
            val o = arr.optJSONObject(i) ?: continue
            val e = LogEntry(
                timestamp = o.optString("timestamp"),
                level = o.optString("level"),
                tag = o.optString("tag"),
                message = o.optString("message"),
                raw = o.optString("raw"),
            )
            out.add(e)
            if (exported.isNotEmpty()) exported.append('\n')
            exported.append(e.raw)
        }
        logEntries = out
        exportText = exported.toString()
    }

    suspend fun refreshOnce() {
        try {
            val st = controller.client.status()
            val now = SystemClock.elapsedRealtime()
            val prevTicks = prevCpuTicks
            if (st.loaderRunning && prevTicks != null && now > prevCpuAt) {
                val deltaTicks = st.cpuTicks - prevTicks
                val deltaSec = (now - prevCpuAt) / 1000.0
                if (deltaTicks >= 0 && deltaSec > 0.2) {
                    cpuPercent = (deltaTicks / 100.0) / deltaSec * 100.0
                }
            } else if (!st.loaderRunning) {
                cpuPercent = null
            }
            prevCpuTicks = if (st.loaderRunning) st.cpuTicks else null
            prevCpuAt = now
            status = st
            if (st.reachable && st.error == null) {
                val raw = controller.client.logTailRaw(600)
                if (raw != logRaw) {
                    logRaw = raw
                    parseTags(raw)
                }
                filterLogs(raw)
            } else if (logRaw.isNotEmpty() || logEntries.isNotEmpty()) {
                logRaw = ""
                logTags = emptyList()
                logEntries = emptyList()
                exportText = ""
            }
        } catch (e: Throwable) {
            status = DaemonStatus(reachable = false, error = e.message ?: e.toString())
            prevCpuTicks = null
            prevCpuAt = 0L
            cpuPercent = null
            logRaw = ""
            logTags = emptyList()
            logEntries = emptyList()
            exportText = ""
        }
    }

    LaunchedEffect(autoRefresh) {
        if (!autoRefresh) {
            refreshOnce()
        } else {
            while (true) {
                refreshOnce()
                delay(2000)
            }
        }
    }
    // Reflect the mode of a running loader/daemon on first status (e.g. after
    // the daemon was started with --mode helix).
    LaunchedEffect(status.loaderRunning, status.loaderMode) {
        if (status.loaderRunning && status.loaderMode in listOf("helix", "headless", "jni")) {
            mode = status.loaderMode
        }
    }
    // Re-filter locally whenever filters change.
    LaunchedEffect(tagFilter, levelFilter, query) {
        filterLogs(logRaw)
    }

    fun runAction(label: String, block: suspend () -> String) {
        if (busy) return
        busy = true
        scope.launch {
            try {
                val msg = block()
                toast(msg)
            } catch (e: Throwable) {
                toast("$label failed: ${e.message}")
            } finally {
                busy = false
                refreshOnce()
            }
        }
    }

    val copyClipboard = {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        cm.setPrimaryClip(ClipData.newPlainText("BDS log", exportText))
        toast("Copied ${logEntries.size} log lines to clipboard")
    }
    val online = status.reachable && status.error == null
    val exportLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.CreateDocument("text/plain")
    ) { uri ->
        if (uri != null) {
            scope.launch {
                val ok = withContext(Dispatchers.IO) {
                    try {
                        val os = context.contentResolver.openOutputStream(uri, "wt")
                            ?: throw IllegalStateException("cannot open output stream")
                        os.use { it.write(exportText.toByteArray(Charsets.UTF_8)) }
                        true
                    } catch (_: Exception) {
                        false
                    }
                }
                toast(if (ok) "Log exported" else "Log export failed")
            }
        }
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(12.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item {
            Card(colors = CardDefaults.cardColors(containerColor = Color(0xFF151D25))) {
                Column(modifier = Modifier.fillMaxWidth().padding(12.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("Root bridge & loader", fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                        StatusPill(
                            text = when {
                                online -> "daemon OK"
                                status.reachable -> "daemon auth error"
                                else -> "daemon offline"
                            },
                            color = when {
                                online -> Color(0xFF6FD08C)
                                status.reachable -> Color(0xFFFFC46B)
                                else -> Color(0xFFFF8080)
                            },
                        )
                        Spacer(Modifier.width(6.dp))
                        StatusPill(
                            text = if (status.loaderRunning) "loader RUNNING" else "loader stopped",
                            color = if (status.loaderRunning) Color(0xFF6FD08C) else Color(0xFF9FB0C0),
                        )
                    }
                    if (!status.reachable) {
                        Text(
                            "Daemon bds_rootd chưa chạy. Nút bên dưới dùng `su -c` một lần để khởi động daemon " +
                                "(chỉ dùng cho bước khởi động, mọi thao tác khác đi qua Unix socket + token).",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFFFFC46B),
                            modifier = Modifier.padding(top = 8.dp),
                        )
                        Spacer(Modifier.height(8.dp))
                        Button(
                            onClick = {
                                if (busy) return@Button
                                busy = true
                                scope.launch {
                                    val res = withContext(Dispatchers.IO) {
                                        RootLauncher.startDaemon(controller.appContext, mode, "warn")
                                    }
                                    delay(600)
                                    busy = false
                                    refreshOnce()
                                    toast(if (res.ok) "Daemon start requested: ${res.output.take(200)}" else "Start failed: ${res.output.take(240)}")
                                }
                            },
                            enabled = !busy,
                            modifier = Modifier.fillMaxWidth(),
                        ) { Text("Start root daemon (su -c, once)") }
                    } else {
                        Text(
                            "socket: ${status.socketUsed.ifEmpty { status.socketPath }}\nbase: ${status.base}  daemon pid: ${status.daemonPid}",
                            style = MaterialTheme.typography.bodySmall,
                            fontFamily = FontFamily.Monospace,
                            color = Color(0xFF9FB0C0),
                            modifier = Modifier.padding(top = 8.dp),
                        )
                        status.error?.takeIf { it.isNotBlank() }?.let { err ->
                            Text(
                                "STATUS error: $err",
                                style = MaterialTheme.typography.bodySmall,
                                color = Color(0xFFFFC46B),
                                modifier = Modifier.padding(top = 4.dp),
                            )
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                    Text("Run mode", style = MaterialTheme.typography.labelMedium, color = Color(0xFF9FB0C0))
                    Row(
                        modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(top = 4.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        FilterChip(
                            selected = mode == "helix",
                            onClick = { mode = "helix" },
                            label = { Text("helix_native (Helix 1.26.70)") },
                        )
                        FilterChip(
                            selected = mode == "headless",
                            onClick = { mode = "headless" },
                            label = { Text("headless_loader") },
                        )
                        FilterChip(
                            selected = mode == "jni",
                            onClick = { mode = "jni" },
                            label = { Text("jni_gameactivity_host") },
                        )
                    }
                    if (mode == "helix") {
                        Text(
                            "Chạy Helix 1.26.70 native ARM64 (Go, viết lại từ BDS đã decompile; protocol 2259, " +
                                "transport NetherNet TCP 19132 + LAN UDP 7551) — không còn box64. " +
                                "Thế giới thường kiểu vanilla; world BDS hiện có tự động được chuyển đổi và giữ bản gốc. " +
                                "Khởi động ~5–10 giây, RAM thấp. Dùng server.properties trong Settings; " +
                                "cần /data/local/tmp/native_bds/helix (xem native_bds/experiments/helix_native/README.md).",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFF7FD1AE),
                            modifier = Modifier.padding(top = 4.dp),
                        )
                    }
                    if (mode == "jni") {
                        Text(
                            "Thực nghiệm: JNIEnv/ANativeWindow giả + gọi JNI_OnLoad(libminecraftpe.so). " +
                                "Rủi ro crash/SIGILL do PairIP — xem docs/NATIVE_APP_LIMITATIONS.md.",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFFFF8080),
                            modifier = Modifier.padding(top = 4.dp),
                        )
                    }
                    Spacer(Modifier.height(8.dp))
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Button(
                            onClick = {
                                runAction("Start") {
                                    val jo = controller.client.start(mode)
                                    if (jo.optBoolean("ok", false)) "START $mode -> pid=${jo.optInt("loader_pid")}" else "START failed: ${jo.optString("error")}"
                                }
                            },
                            enabled = !busy && online && !status.loaderRunning,
                            modifier = Modifier.weight(1f),
                        ) { Text("Start") }
                        Button(
                            onClick = {
                                runAction("Stop") {
                                    val jo = controller.client.stop()
                                    if (jo.optBoolean("ok", false)) "STOP ok (exit=${jo.optInt("exit_code")})" else "STOP failed: ${jo.optString("error")}"
                                }
                            },
                            enabled = !busy && online,
                            modifier = Modifier.weight(1f),
                            colors = ButtonDefaults.buttonColors(containerColor = Color(0xFF2C5C3D)),
                        ) { Text("Stop") }
                    }
                    Spacer(Modifier.height(8.dp))
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(
                            onClick = {
                                runAction("Restart") {
                                    val jo = controller.client.restart(mode)
                                    if (jo.optBoolean("ok", false)) "RESTART $mode ok" else "RESTART failed: ${jo.optString("error")}"
                                }
                            },
                            enabled = !busy && online,
                            modifier = Modifier.weight(1f),
                        ) { Text("Restart") }
                        OutlinedButton(
                            onClick = {
                                runAction("Force kill") {
                                    val jo = controller.client.kill()
                                    if (jo.optBoolean("ok", false)) "KILL ok (was_running=${jo.optBoolean("was_running")})" else "KILL failed: ${jo.optString("error")}"
                                }
                            },
                            enabled = !busy && online && status.loaderRunning,
                            modifier = Modifier.weight(1f),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = Color(0xFFFF8080)),
                        ) { Text("Force kill") }
                    }
                    if (message.isNotEmpty()) {
                        Text(message, style = MaterialTheme.typography.bodySmall, color = Color(0xFF9FB0C0), modifier = Modifier.padding(top = 6.dp))
                    }
                }
            }
        }

        item { SectionTitle("Process metrics") }
        item {
            StatRow(
                "PID" to if (status.loaderRunning) status.loaderPid.toString() else "—",
                "Uptime" to if (status.loaderRunning) formatUptime(status.loaderUptimeMs) else "—",
            )
        }
        item {
            StatRow(
                "RAM" to if (status.loaderRunning && status.rssKb > 0) "%.1f MB".format(status.rssKb / 1024.0) else "—",
                "CPU" to if (status.loaderRunning) (cpuPercent?.let { "%.1f%%".format(it) } ?: "${status.cpuTicks} ticks") else "—",
            )
        }
        item {
            StatRow(
                "Temperature" to (status.tempC?.let { "%.1f °C".format(it) } ?: "—"),
                "Load avg (1m)" to (status.load1?.let { "%.2f".format(it) } ?: "—"),
            )
        }
        item {
            StatRow(
                "Threads" to if (status.loaderRunning) status.threads.toString() else "—",
                "Last exit code" to if (status.loaderRunning) "—" else status.lastExitCode.toString(),
            )
        }

        item {
            Card(colors = CardDefaults.cardColors(containerColor = Color(0xFF151D25))) {
                Column(modifier = Modifier.fillMaxWidth().padding(12.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("Realtime log", fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                        Text("auto", style = MaterialTheme.typography.labelSmall, color = Color(0xFF9FB0C0))
                        Spacer(Modifier.width(4.dp))
                        Switch(checked = autoRefresh, onCheckedChange = { autoRefresh = it })
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("Level", style = MaterialTheme.typography.labelSmall, color = Color(0xFF9FB0C0))
                        listOf("ALL", "D", "I", "W", "E", "F").forEach { lvl ->
                            FilterChip(
                                selected = levelFilter == lvl,
                                onClick = { levelFilter = lvl },
                                label = { Text(lvl, fontSize = 11.sp) },
                            )
                        }
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("Tag", style = MaterialTheme.typography.labelSmall, color = Color(0xFF9FB0C0))
                        listOf("ALL").plus(logTags).forEach { tag ->
                            FilterChip(
                                selected = tagFilter == tag,
                                onClick = { tagFilter = tag },
                                label = { Text(tag, fontSize = 11.sp) },
                            )
                        }
                    }
                    OutlinedTextField(
                        value = query,
                        onValueChange = { query = it },
                        label = { Text("Filter text") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        TextButton(onClick = copyClipboard, enabled = logEntries.isNotEmpty()) { Text("Copy") }
                        TextButton(
                            onClick = {
                                val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())
                                exportLauncher.launch("bds-log-$stamp.txt")
                            },
                            enabled = logEntries.isNotEmpty(),
                        ) { Text("Export") }
                        TextButton(onClick = { scope.launch { refreshOnce() } }) { Text("Refresh") }
                        Text("${logEntries.size} lines", style = MaterialTheme.typography.labelSmall, color = Color(0xFF9FB0C0), modifier = Modifier.padding(top = 14.dp))
                    }
                }
            }
        }
        if (logEntries.isEmpty()) {
            item {
                Text(
                    if (online) "No log lines yet — start the loader or check filters."
                    else "Daemon offline — no logs available.",
                    style = MaterialTheme.typography.bodySmall,
                    color = Color(0xFF9FB0C0),
                )
            }
        } else {
            items(logEntries) { e ->
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(6.dp))
                        .background(Color(0xFF12181E))
                        .padding(horizontal = 8.dp, vertical = 4.dp)
                ) {
                    val stamp = if (e.timestamp.contains('T')) {
                        e.timestamp.substringAfter('T').take(12)
                    } else {
                        e.timestamp.takeLast(12)
                    }
                    Text(
                        "$stamp [${e.level}] [${e.tag}]",
                        fontFamily = FontFamily.Monospace,
                        fontSize = 10.sp,
                        color = levelColor(e.level).copy(alpha = 0.85f),
                    )
                    Text(
                        e.message,
                        fontFamily = FontFamily.Monospace,
                        fontSize = 11.sp,
                        color = levelColor(e.level),
                    )
                }
            }
        }
        item { Spacer(Modifier.height(16.dp)) }
    }
}
