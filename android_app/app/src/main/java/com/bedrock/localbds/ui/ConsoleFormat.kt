package com.bedrock.localbds.ui

// Parser helpers for Helix's slog console output (cmd/helix/console.go writes
// `msg=Command ... key=... params=...` / `msg=Command ... text=...` at INFO on
// success and WARN on failure).

/**
 * Returns the text= field of the first successful console command line in
 * output, or null when no command line with text= is present.
 */
internal fun consoleText(output: String): String? {
    val line = output.lineSequence().firstOrNull { it.contains("msg=Command") && it.contains("text=") } ?: return null
    val match = Regex("text=(\"(?:[^\"\\\\]|\\\\.)*\"|\\S+)").find(line) ?: return null
    val raw = match.groupValues[1]
    return if (raw.startsWith("\"")) {
        raw.substring(1, raw.length - 1).replace("\\\"", "\"").replace("\\\\", "\\")
    } else {
        raw
    }
}

/** Reports whether Helix answered a console command with a failure or did not run it yet. */
internal fun consoleFailed(output: String): Boolean {
    if (output.contains("still starting")) return true
    val commandLines = output.lineSequence().filter { it.contains("msg=Command") }.toList()
    if (commandLines.isNotEmpty()) {
        return commandLines.any { it.contains("level=WARN") || it.contains("level=ERROR") }
    }
    return output.contains("level=ERROR") || output.contains("level=WARN")
}

/** Turns Helix's structured console log lines into short readable result lines. */
internal fun consoleSummary(output: String): String {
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
