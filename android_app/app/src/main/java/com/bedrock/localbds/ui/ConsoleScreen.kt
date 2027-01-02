package com.bedrock.localbds.ui

import android.content.Context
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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Send
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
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
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private data class ConsoleEntry(
    val time: String,
    val command: String,
    val ok: Boolean,
    val output: String,
)

// Live console pane shows the tail of loader.log (BDS stdout/stderr + loader
// messages) in full: 2000 lines, refreshed every 1.5 s, auto-scrolled.
private const val LIVE_TAIL_LINES = 2000
private const val LIVE_REFRESH_MS = 1500L

@Composable
fun ConsoleScreen(controller: AppController) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val prefs = remember { context.getSharedPreferences("bds_console", Context.MODE_PRIVATE) }
    val transcriptState = rememberLazyListState()
    val liveState = rememberLazyListState()

    var command by remember { mutableStateOf("") }
    var history by remember { mutableStateOf(loadHistory(prefs)) }
    var historyIndex by remember { mutableStateOf(-1) }
    var transcript by remember { mutableStateOf(listOf<ConsoleEntry>()) }
    var busy by remember { mutableStateOf(false) }

    // "live" = full live log (default), "cmd" = command transcript.
    var pane by remember { mutableStateOf("live") }
    var liveRaw by remember { mutableStateOf("") }
    var liveLines by remember { mutableStateOf(listOf<String>()) }
    var liveOnline by remember { mutableStateOf(false) }
    var liveLoaderRunning by remember { mutableStateOf(false) }
    var liveLoaderMode by remember { mutableStateOf("") }
    var liveAutoRefresh by remember { mutableStateOf(true) }
    var liveAutoScroll by remember { mutableStateOf(true) }
    var liveLastUpdate by remember { mutableStateOf("") }
    var liveRefreshTick by remember { mutableStateOf(0) }

    fun saveHistory(list: List<String>) {
        val arr = JSONArray()
        list.takeLast(60).forEach { arr.put(it) }
        prefs.edit().putString("history", arr.toString()).apply()
    }

    suspend fun refreshLiveOnce() {
        try {
            val st = controller.client.status()
            val online = st.reachable && st.error == null
            liveOnline = online
            liveLoaderRunning = st.loaderRunning
            liveLoaderMode = st.loaderMode
            val raw = if (online) controller.client.logTailRaw(LIVE_TAIL_LINES) else ""
            if (raw != liveRaw) {
                liveRaw = raw
                liveLines = if (raw.isEmpty()) emptyList() else raw.split('\n')
            }
            liveLastUpdate = SimpleDateFormat("HH:mm:ss", Locale.US).format(Date())
        } catch (_: Throwable) {
            liveOnline = false
            liveLoaderRunning = false
            liveLoaderMode = ""
            liveRaw = ""
            liveLines = emptyList()
            liveLastUpdate = SimpleDateFormat("HH:mm:ss", Locale.US).format(Date())
        }
    }

    LaunchedEffect(liveAutoRefresh, liveRefreshTick) {
        while (true) {
            refreshLiveOnce()
            if (!liveAutoRefresh) break
            delay(LIVE_REFRESH_MS)
        }
    }

    // Keep the live pane pinned to the newest line while auto-scroll is on.
    LaunchedEffect(liveLines, pane) {
        if (pane == "live" && liveAutoScroll && liveLines.isNotEmpty()) {
            try {
                liveState.scrollToItem(liveLines.size - 1)
            } catch (_: Exception) {
            }
        }
    }

    fun send(cmdRaw: String) {
        val cmd = cmdRaw.trim()
        if (cmd.isEmpty() || busy) return
        busy = true
        if (history.lastOrNull() != cmd) {
            history = (history + cmd).takeLast(60)
            saveHistory(history)
        }
        historyIndex = -1
        scope.launch {
            val time = SimpleDateFormat("HH:mm:ss", Locale.US).format(Date())
            val jo = try {
                controller.client.console(cmd)
            } catch (e: Throwable) {
                JSONObject().put("ok", false).put("error", "exception: ${e.message}")
            }
            val ok = jo.optBoolean("ok", false)
            val out = if (ok) {
                jo.optString("output").ifEmpty { "(no output)" }
            } else {
                "ERROR: ${jo.optString("error").ifEmpty { "daemon offline or command failed" }}"
            }
            transcript = transcript + ConsoleEntry(time, cmd, ok, out)
            busy = false
            command = ""
            // Pull the freshly appended BDS output into the live pane too.
            refreshLiveOnce()
            try {
                if (pane == "cmd") {
                    transcriptState.animateScrollToItem((transcript.size - 1).coerceAtLeast(0))
                }
            } catch (_: Exception) {
            }
        }
    }

    val quickCommands = listOf(
        "list", "status", "help", "op Steve", "gamemode creative Steve",
        "time set day", "weather clear", "say Hello from BDS Controller", "offsets",
    )

    val connColor = when {
        !liveOnline -> Color(0xFFFF8080)
        liveLoaderRunning -> Color(0xFF7FD1AE)
        else -> Color(0xFFFFC46B)
    }
    val statusLine = when {
        !liveOnline -> "Daemon offline — không đọc được log"
        liveLoaderRunning -> "Loader RUNNING • mode $liveLoaderMode"
        else -> "Loader STOPPED"
    }

    Column(modifier = Modifier.fillMaxSize().padding(12.dp)) {
        Text(
            "Console: tab Live log hiển thị đầy đủ log BDS/loader theo thời gian thực " +
                "(tối đa $LIVE_TAIL_LINES dòng, làm mới ${LIVE_REFRESH_MS / 1000.0} giây). " +
                "Lệnh gửi tới stdin Helix (mode helix) hoặc loader; output lệnh cũng nằm trong log.",
            style = MaterialTheme.typography.bodySmall,
            color = Color(0xFFFFC46B),
        )
        Spacer(Modifier.height(6.dp))
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            FilterChip(
                selected = pane == "live",
                onClick = { pane = "live" },
                label = { Text("Live log (${liveLines.size})", fontSize = 12.sp) },
            )
            FilterChip(
                selected = pane == "cmd",
                onClick = { pane = "cmd" },
                label = { Text("Lệnh (${transcript.size})", fontSize = 12.sp) },
            )
            Text("Auto refresh", style = MaterialTheme.typography.labelSmall, color = Color(0xFF9FB0C0))
            Switch(checked = liveAutoRefresh, onCheckedChange = { liveAutoRefresh = it })
            Text("Auto-scroll", style = MaterialTheme.typography.labelSmall, color = Color(0xFF9FB0C0))
            Switch(checked = liveAutoScroll, onCheckedChange = { liveAutoScroll = it })
        }
        Spacer(Modifier.height(4.dp))
        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
            Text(
                statusLine,
                style = MaterialTheme.typography.labelSmall,
                color = connColor,
                modifier = Modifier.weight(1f),
            )
            if (liveLastUpdate.isNotEmpty()) {
                Text(
                    "cập nhật $liveLastUpdate",
                    style = MaterialTheme.typography.labelSmall,
                    color = Color(0xFF9FB0C0),
                )
            }
        }
        Spacer(Modifier.height(6.dp))
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            quickCommands.forEach { q ->
                AssistChip(onClick = { send(q) }, label = { Text(q, fontSize = 12.sp) })
            }
        }
        Spacer(Modifier.height(6.dp))

        if (pane == "live") {
            LazyColumn(
                state = liveState,
                modifier = Modifier.weight(1f).fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(1.dp),
                contentPadding = PaddingValues(vertical = 4.dp),
            ) {
                if (liveLines.isEmpty()) {
                    item {
                        Text(
                            if (!liveOnline) "Daemon offline — chưa có log."
                            else "Chưa có log. Bấm Start trên Dashboard hoặc bấm Refresh.",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFF9FB0C0),
                        )
                    }
                }
                itemsIndexed(liveLines) { _, line ->
                    Text(
                        line,
                        fontFamily = FontFamily.Monospace,
                        fontSize = 11.sp,
                        lineHeight = 14.sp,
                        color = liveLineColor(line),
                    )
                }
                item { Spacer(Modifier.height(8.dp)) }
            }
        } else {
            LazyColumn(
                state = transcriptState,
                modifier = Modifier.weight(1f).fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(6.dp),
                contentPadding = PaddingValues(vertical = 6.dp),
            ) {
                if (transcript.isEmpty()) {
                    item {
                        Text(
                            "Chưa có lệnh nào. Nhập lệnh bên dưới hoặc bấm quick chip ở trên.",
                            style = MaterialTheme.typography.bodySmall,
                            color = Color(0xFF9FB0C0),
                        )
                    }
                }
                items(transcript) { entry ->
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(Color(0xFF141C24))
                            .padding(10.dp)
                    ) {
                        Text(
                            "${entry.time}  bds> ${entry.command}",
                            fontFamily = FontFamily.Monospace,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = Color(0xFF9FE8B4),
                        )
                        Spacer(Modifier.height(2.dp))
                        Text(
                            entry.output,
                            fontFamily = FontFamily.Monospace,
                            fontSize = 12.sp,
                            color = if (entry.ok) Color(0xFFD6E2EE) else Color(0xFFFF8080),
                        )
                    }
                }
                item { Spacer(Modifier.height(8.dp)) }
            }
        }

        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
            IconButton(
                onClick = {
                    if (history.isNotEmpty()) {
                        historyIndex = if (historyIndex == -1) history.lastIndex else (historyIndex - 1).coerceAtLeast(0)
                        command = history[historyIndex]
                    }
                },
                enabled = history.isNotEmpty(),
            ) { Icon(Icons.Outlined.KeyboardArrowUp, contentDescription = "History previous") }
            IconButton(
                onClick = {
                    if (history.isNotEmpty() && historyIndex != -1) {
                        historyIndex += 1
                        if (historyIndex >= history.size) {
                            historyIndex = -1
                            command = ""
                        } else {
                            command = history[historyIndex]
                        }
                    }
                },
                enabled = history.isNotEmpty() && historyIndex != -1,
            ) { Icon(Icons.Outlined.KeyboardArrowDown, contentDescription = "History next") }
            OutlinedTextField(
                value = command,
                onValueChange = { command = it },
                modifier = Modifier.weight(1f),
                placeholder = { Text("list") },
                singleLine = true,
                label = { Text("Command") },
            )
            Spacer(Modifier.width(6.dp))
            Button(onClick = { send(command) }, enabled = !busy && command.isNotBlank()) {
                Icon(Icons.AutoMirrored.Outlined.Send, contentDescription = "Send")
            }
        }
        Spacer(Modifier.height(4.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.End,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (pane == "cmd") {
                TextButton(
                    onClick = { transcript = emptyList() },
                    enabled = transcript.isNotEmpty(),
                ) { Text("Clear transcript") }
            }
            TextButton(
                onClick = { liveRefreshTick += 1 },
                enabled = true,
            ) { Text("Refresh log") }
        }
    }
}

private fun liveLineColor(line: String): Color {
    val isError = line.contains(" ERROR]") || line.contains("[ERROR]") ||
        line.contains(" FATAL]") || line.contains("[FATAL]") ||
        line.contains("level=ERROR") || line.contains("level=CRITICAL") ||
        line.contains("Fatal") || line.contains("Quit correctly")
    if (isError) return Color(0xFFFF8080)
    val isWarn = line.contains(" WARN]") || line.contains("[WARN]") ||
        line.contains("level=WARN") || line.contains("Warning:")
    if (isWarn) return Color(0xFFFFC46B)
    if (line.contains("Server started.") || line.contains("Accepting clients")) {
        return Color(0xFF9FE8B4)
    }
    val isInfo = line.contains(" INFO]") || line.contains("[INFO]") || line.contains("level=INFO")
    return if (isInfo) Color(0xFFD6E2EE) else Color(0xFFB8C7D6)
}

private fun loadHistory(prefs: android.content.SharedPreferences): List<String> {
    val raw = prefs.getString("history", null) ?: return emptyList()
    return try {
        val arr = JSONArray(raw)
        val out = ArrayList<String>(arr.length())
        for (i in 0 until arr.length()) out.add(arr.optString(i))
        out
    } catch (_: Exception) {
        emptyList()
    }
}
