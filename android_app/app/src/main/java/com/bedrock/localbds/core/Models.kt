package com.bedrock.localbds.core

data class DaemonStatus(
    val reachable: Boolean = false,
    val daemonPid: Int = 0,
    val loaderRunning: Boolean = false,
    val loaderPid: Int = 0,
    val loaderMode: String = "helix",
    val lastExitCode: Int = -1,
    val loaderUptimeMs: Long = 0,
    val rssKb: Long = 0,
    val cpuTicks: Long = 0,
    val utimeTicks: Long = 0,
    val stimeTicks: Long = 0,
    val threads: Int = 0,
    val tempC: Double? = null,
    val load1: Double? = null,
    val base: String = "",
    val dataDir: String = "",
    val worldsDir: String = "",
    val packsDir: String = "",
    val assetsDir: String = "",
    val libDir: String = "",
    val ctlSocket: String = "",
    val socketPath: String = "",
    val pairipPolicy: String = "warn",
    val socketUsed: String = "",
    val error: String? = null,
)

data class LogEntry(
    val timestamp: String,
    val level: String,
    val tag: String,
    val message: String,
    val raw: String,
)

data class RemoteEntry(
    val name: String,
    val isDir: Boolean,
    val size: Long,
    val mtime: Long,
)

data class PropEntry(val key: String, val value: String)

data class ValidationResult(
    val ok: Boolean,
    val errors: List<String>,
    val warnings: List<String>,
)

data class PackInfo(
    val directory: String,      // remote path under packs/
    val name: String,
    val kind: String,           // "resource" | "behavior" | "unknown"
    val packId: String,
    val version: List<Int>,
    val enabled: Boolean,
)

data class ConsoleResult(
    val ok: Boolean,
    val output: String,
    val error: String? = null,
)

data class FileOpResult(
    val ok: Boolean,
    val error: String? = null,
    val base64: String? = null,
    val size: Long = 0,
)
