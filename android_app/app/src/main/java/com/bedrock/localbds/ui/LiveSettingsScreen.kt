package com.bedrock.localbds.ui

import android.widget.Toast
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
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
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.bedrock.localbds.core.AppController
import com.bedrock.localbds.root.BdsRootClient
import kotlinx.coroutines.launch

private data class LiveRule(val name: String, val note: String)

// Gamerules shown with one-tap true/false; every rule is still reachable from the custom command box.
private val LIVE_RULES = listOf(
    LiveRule("doMobSpawning", "Spawn mob tự nhiên — cần bật cho farm sắt / villager"),
    LiveRule("doDayLightCycle", "Chu kỳ ngày đêm"),
    LiveRule("doWeatherCycle", "Chu kỳ mưa / sấm"),
    LiveRule("keepInventory", "Giữ đồ khi chết"),
    LiveRule("mobGriefing", "Mob phá block (creeper, enderman...)"),
    LiveRule("doFireTick", "Lửa cháy lan"),
    LiveRule("doMobLoot", "Mob rớt đồ"),
    LiveRule("naturalRegeneration", "Hồi máu tự nhiên"),
    LiveRule("doImmediateRespawn", "Hồi sinh ngay"),
    LiveRule("showCoordinates", "Hiện toạ độ"),
)

private const val GREEN = 0xFF6FD08C
private const val AMBER = 0xFFFFC46B
private const val RED = 0xFFFF8080

// consoleText returns the text= field of the first successful console command line in output.
private fun consoleText(output: String): String? {
    val line = output.lineSequence().firstOrNull { it.contains("msg=Command") && it.contains("text=") } ?: return null
    val match = Regex("text=(\"(?:[^\"\\\\]|\\\\.)*\"|\\S+)").find(line) ?: return null
    val raw = match.groupValues[1]
    return if (raw.startsWith("\"")) {
        raw.substring(1, raw.length - 1).replace("\\\"", "\"").replace("\\\\", "\\")
    } else {
        raw
    }
}

// consoleFailed reports whether Helix answered a console command with a failure or did not run it yet.
private fun consoleFailed(output: String): Boolean {
    if (output.contains("still starting")) return true
    val commandLines = output.lineSequence().filter { it.contains("msg=Command") }.toList()
    if (commandLines.isNotEmpty()) {
        return commandLines.any { it.contains("level=WARN") || it.contains("level=ERROR") }
    }
    return output.contains("level=ERROR") || output.contains("level=WARN")
}

// consoleSummary turns Helix's structured console log lines into short readable result lines.
private fun consoleSummary(output: String): String {
    if (output.contains("still starting")) return "Server đang khởi động, thử lại sau."
    val lines = output.lineSequence().filter { it.contains("msg=Command") }.toList()
    if (lines.isEmpty()) return output.trim().takeLast(600).ifBlank { "(không có output)" }
    return lines.takeLast(6).joinToString("\n") { line ->
        val mark = if (line.contains("level=WARN") || line.contains("level=ERROR")) "✗" else "✓"
        val textMatch = Regex("text=(\"(?:[^\"\\\\]|\\\\.)*\"|\\S+)").find(line)
        val key = Regex("key=(\\S+)").find(line)?.groupValues?.get(1)
        val params = Regex("params=(\"[^\"]*\"|\\[[^\\]]*\\]|\\S+)").find(line)?.groupValues?.get(1)
            ?.trim('"')
        val body = when {
            textMatch != null -> {
                val raw = textMatch.groupValues[1]
                if (raw.startsWith("\"")) raw.substring(1, raw.length - 1).replace("\\\"", "\"") else raw
            }
            key != null && params != null -> "$key $params"
            key != null -> key
            else -> line.takeLast(160)
        }
        "$mark $body"
    }
}

@Composable
fun LiveWorldSettings(controller: AppController) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val repo = controller.propsRepo

    var rawProps by remember { mutableStateOf("") }
    var propsLoaded by remember { mutableStateOf(false) }
    var propsMap by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    // Shows what the live command already applied even when server.properties could not be saved.
    var overrides by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    var running by remember { mutableStateOf<Boolean?>(null) }
    var busy by remember { mutableStateOf(false) }
    var refreshBusy by remember { mutableStateOf(false) }
    var rules by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    var simDistance by remember { mutableStateOf<Int?>(null) }
    var lastAction by remember { mutableStateOf("") }
    var lastOk by remember { mutableStateOf<Boolean?>(null) }
    var lastOutput by remember { mutableStateOf("") }
    var custom by remember { mutableStateOf("") }

    fun noteResult(action: String, ok: Boolean, output: String) {
        lastAction = action
        lastOk = ok
        lastOutput = output
    }

    fun refresh() {
        if (refreshBusy || busy) return
        refreshBusy = true
        scope.launch {
            try {
                val status = controller.client.status()
                val online = status.reachable && status.error == null && status.loaderRunning
                running = online
                val loaded = repo.load()
                if (loaded.fromRemote) {
                    rawProps = loaded.raw
                    propsMap = repo.map(loaded.raw)
                    propsLoaded = true
                    overrides = emptyMap()
                }
                if (online) {
                    val gr = controller.client.console("gamerule")
                    if (gr.optBoolean("ok", false)) {
                        val text = consoleText(gr.optString("output"))
                        if (text != null) {
                            val parsed = LinkedHashMap<String, String>()
                            text.split(", ").forEach { part ->
                                val eq = part.indexOf(" = ")
                                if (eq > 0) parsed[part.substring(0, eq).trim()] = part.substring(eq + 3).trim()
                            }
                            if (parsed.isNotEmpty()) rules = parsed
                        }
                    }
                    val sd = controller.client.console("simdistance")
                    if (sd.optBoolean("ok", false)) {
                        val text = consoleText(sd.optString("output")) ?: ""
                        Regex("simulation distance is (\\d+) chunks").find(text)?.let {
                            simDistance = it.groupValues[1].toIntOrNull()
                        }
                    }
                } else {
                    rules = emptyMap()
                    simDistance = null
                }
            } catch (_: Throwable) {
                running = false
            } finally {
                refreshBusy = false
            }
        }
    }

    fun runCommand(
        action: String,
        command: String,
        persistKey: String? = null,
        persistValue: String? = null,
        afterOk: (() -> Unit)? = null,
    ) {
        if (busy) return
        busy = true
        scope.launch {
            try {
                val resp = controller.client.console(command)
                val transportOk = resp.optBoolean("ok", false)
                val output = if (transportOk) resp.optString("output") else BdsRootClient.parseError(resp)
                val ok = transportOk && !consoleFailed(output)
                var extra = ""
                if (ok && persistKey != null && persistValue != null) {
                    overrides = overrides + (persistKey to persistValue)
                    if (propsLoaded) {
                        val updated = repo.upsert(rawProps, persistKey, persistValue)
                        if (updated != rawProps) {
                            val saved = repo.save(updated)
                            if (saved.remoteWritten) {
                                rawProps = updated
                                propsMap = repo.map(updated)
                                extra = " · đã lưu $persistKey=$persistValue vào server.properties"
                            } else {
                                extra = " · chưa lưu được server.properties (${saved.message})"
                            }
                        }
                    } else {
                        extra = " · chưa tải server.properties nên không lưu"
                    }
                }
                noteResult(action + extra, ok, output)
                Toast.makeText(
                    context,
                    if (ok) "Đã áp dụng: $action" else "Lệnh thất bại: $action",
                    Toast.LENGTH_SHORT,
                ).show()
                if (ok) afterOk?.invoke()
            } catch (e: Throwable) {
                noteResult(action, false, e.message ?: e.toString())
            } finally {
                busy = false
            }
        }
    }

    LaunchedEffect(Unit) { refresh() }

    val controlsEnabled = !busy && !refreshBusy
    val mobSpawningOn = (overrides["mob-spawning"] ?: propsMap["mob-spawning"])?.trim()?.lowercase()?.toBooleanStrictOrNull() ?: true
    val allowCheatsOn = (overrides["allow-cheats"] ?: propsMap["allow-cheats"])?.trim()?.lowercase()?.toBooleanStrictOrNull() ?: false
    val difficulty = (overrides["difficulty"] ?: propsMap["difficulty"])?.trim()?.lowercase() ?: ""
    val sim = simDistance ?: overrides["tick-distance"]?.toIntOrNull()
        ?: propsMap["tick-distance"]?.trim()?.toIntOrNull() ?: 4

    Column(
        modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            StatusPill(
                text = when (running) {
                    true -> "Helix đang chạy"
                    false -> "Server chưa chạy"
                    null -> "Đang kiểm tra..."
                },
                color = when (running) {
                    true -> Color(GREEN)
                    false -> Color(AMBER)
                    null -> Color(0xFF9FB0C0)
                },
            )
            if (propsLoaded) {
                Spacer(Modifier.width(6.dp))
                StatusPill(text = "props đã tải", color = Color(GREEN))
            }
            Spacer(Modifier.weight(1f))
            OutlinedButton(onClick = { refresh() }, enabled = controlsEnabled) {
                Text(if (refreshBusy) "Đang tải..." else "Làm mới")
            }
        }
        Text(
            "Đổi setting realtime: app gửi lệnh console tới Helix đang chạy, không cần restart. " +
                "Key server.properties được lưu lại để giữ sau restart; difficulty và gamerule lưu trong world (level.dat).",
            style = MaterialTheme.typography.bodySmall,
            color = Color(0xFF9FB0C0),
        )
        if (running == false) {
            Text(
                "Server chưa chạy nên lệnh realtime sẽ thất bại. Có thể sửa trước trong tab server.properties rồi bấm Start.",
                style = MaterialTheme.typography.bodySmall,
                color = Color(AMBER),
            )
        }

        if (lastAction.isNotEmpty()) {
            Column(modifier = Modifier.fillMaxWidth().padding(top = 2.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    StatusPill(
                        text = if (lastOk == true) "OK" else "Lỗi",
                        color = if (lastOk == true) Color(GREEN) else Color(RED),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(
                        lastAction,
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.Medium,
                        color = Color(0xFFE3E8EE),
                    )
                }
                if (lastOutput.isNotBlank()) {
                    Text(
                        consoleSummary(lastOutput),
                        style = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 11.sp),
                        color = if (lastOk == true) Color(0xFFB6C2CF) else Color(0xFFFFB0B0),
                        modifier = Modifier.padding(top = 4.dp),
                    )
                }
            }
        }

        SectionTitle("Thử nghiệm world (level.dat)")
        Text(
            "Off-hand Parity (offhand_parity) và Nether Spawning Balance: Helix đọc từ level.dat của world hiện tại và gửi " +
                "trong StartGame (log có dòng Experiments enabled). Trong game: nút đổi tay trái (F / nút mặt trái) để đổi " +
                "main ↔ offhand; đặt block, ăn uống, rìu, khiên... dùng được từ offhand. Đổi experiment trong app chưa hỗ trợ " +
                "(phải sửa level.dat).",
            style = MaterialTheme.typography.bodySmall,
            color = Color(0xFFB6C2CF),
        )

        SectionTitle("Difficulty")
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            listOf("peaceful", "easy", "normal", "hard").forEach { d ->
                FilterChip(
                    selected = difficulty == d,
                    onClick = {
                        runCommand("difficulty = $d", "difficulty $d", "difficulty", d)
                    },
                    enabled = controlsEnabled,
                    label = { Text(d, fontSize = 12.sp) },
                )
            }
        }
        Text(
            "Helix lưu difficulty trong level.dat (không đọc key difficulty của server.properties); app ghi thêm key đó cho đồng bộ. " +
                "Peaceful tắt hết hostile mob — farm sắt kiểu dọa zombie sẽ đứng; dùng easy/normal/hard.",
            style = MaterialTheme.typography.bodySmall,
            color = Color(0xFF9FB0C0),
        )

        SectionTitle("Mob spawning tự nhiên (server) — /changesetting mob-spawning")
        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(modifier = Modifier.weight(1f)) {
                Text("Natural mob spawning", style = MaterialTheme.typography.labelMedium, color = Color(0xFFB6C2CF))
                Text(
                    "Bật để mob / dân làng / golem spawn tự nhiên (farm sắt cần). Lưu key mob-spawning trong server.properties; " +
                        "gamerule doMobSpawning cũng phải bật.",
                    style = MaterialTheme.typography.labelSmall,
                    color = Color(0xFF9FB0C0),
                )
            }
            Spacer(Modifier.width(8.dp))
            Switch(
                checked = mobSpawningOn,
                onCheckedChange = { on ->
                    runCommand(
                        "mob-spawning = $on",
                        "changesetting mob-spawning $on",
                        "mob-spawning",
                        on.toString(),
                    )
                },
                enabled = controlsEnabled,
            )
        }

        SectionTitle("Simulation distance — /simdistance (tick-distance)")
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            listOf(4, 6, 8, 10, 12).forEach { n ->
                FilterChip(
                    selected = sim == n,
                    onClick = {
                        runCommand("simdistance = $n chunks", "simdistance $n", "tick-distance", n.toString()) {
                            simDistance = n
                        }
                    },
                    enabled = controlsEnabled,
                    label = { Text("$n", fontSize = 12.sp) },
                )
            }
        }
        Text(
            "Hiện tại: $sim chunks (4–12). Tăng giúp chunk quanh farm tick xa hơn nhưng tốn CPU/RAM hơn; app lưu tick-distance vào server.properties.",
            style = MaterialTheme.typography.bodySmall,
            color = Color(0xFF9FB0C0),
        )

        SectionTitle("Allow cheats — /changesetting allow-cheats")
        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(modifier = Modifier.weight(1f)) {
                Text("Cho phép lệnh cheats", style = MaterialTheme.typography.labelMedium, color = Color(0xFFB6C2CF))
                Text(
                    "Lưu key allow-cheats trong server.properties. Tắt sẽ chặn lệnh trong game của người chơi; world đã từng bật cheats vốn không còn thành tựu.",
                    style = MaterialTheme.typography.labelSmall,
                    color = Color(0xFF9FB0C0),
                )
            }
            Spacer(Modifier.width(8.dp))
            Switch(
                checked = allowCheatsOn,
                onCheckedChange = { on ->
                    runCommand(
                        "allow-cheats = $on",
                        "changesetting allow-cheats $on",
                        "allow-cheats",
                        on.toString(),
                    )
                },
                enabled = controlsEnabled,
            )
        }

        SectionTitle("Gamerule (lưu trong world)")
        LIVE_RULES.forEach { rule ->
            val current = rules[rule.name]
            Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        rule.name + (current?.let { " = $it" } ?: ""),
                        style = MaterialTheme.typography.labelMedium,
                        fontFamily = FontFamily.Monospace,
                        color = Color(0xFFB6C2CF),
                    )
                    Text(rule.note, style = MaterialTheme.typography.labelSmall, color = Color(0xFF9FB0C0))
                }
                listOf("true", "false").forEach { opt ->
                    Spacer(Modifier.width(4.dp))
                    FilterChip(
                        selected = current.equals(opt, ignoreCase = true),
                        onClick = {
                            runCommand("gamerule ${rule.name} $opt", "gamerule ${rule.name} $opt") {
                                rules = rules + (rule.name to opt)
                            }
                        },
                        enabled = controlsEnabled,
                        label = { Text(opt, fontSize = 11.sp) },
                    )
                }
            }
        }
        Text(
            "Bấm \"Làm mới\" để đọc lại giá trị gamerule hiện tại từ server.",
            style = MaterialTheme.typography.labelSmall,
            color = Color(0xFF9FB0C0),
        )

        SectionTitle("Thời gian & thời tiết")
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            listOf(
                "Day" to "time set 1000",
                "Noon" to "time set 6000",
                "Sunset" to "time set 12000",
                "Night" to "time set 13000",
                "Midnight" to "time set 18000",
            ).forEach { (label, cmd) ->
                OutlinedButton(
                    onClick = { runCommand(cmd, cmd) },
                    enabled = controlsEnabled,
                ) { Text(label, fontSize = 12.sp) }
            }
        }
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            listOf(
                "Clear" to "weather clear",
                "Rain" to "weather rain",
                "Thunder" to "weather thunder",
                "Query" to "weather query",
            ).forEach { (label, cmd) ->
                OutlinedButton(
                    onClick = { runCommand(cmd, cmd) },
                    enabled = controlsEnabled,
                ) { Text(label, fontSize = 12.sp) }
            }
        }

        SectionTitle("Lệnh console bất kỳ")
        OutlinedTextField(
            value = custom,
            onValueChange = { custom = it },
            label = { Text("Lệnh (không cần dấu /)") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Button(
            onClick = {
                val cmd = custom.trim().trimStart('/')
                if (cmd.isNotEmpty()) runCommand(cmd, cmd)
            },
            enabled = controlsEnabled && custom.isNotBlank(),
        ) { Text("Gửi lệnh") }

        Spacer(Modifier.height(12.dp))
    }
}
