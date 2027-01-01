package com.bedrock.localbds.root

import android.content.Context
import android.os.Process
import android.util.Log
import java.io.File
import java.security.SecureRandom
import java.util.concurrent.TimeUnit

data class LaunchResult(val ok: Boolean, val output: String)

/**
 * The ONLY place in the app that invokes `su`.
 *
 * It is used strictly to start (or stop) the privileged helper daemon
 * `bds_rootd` via the device-side `root_daemon.sh` script when the daemon is
 * not already listening. All runtime control (start/stop loader, console,
 * files, logs) goes through the authenticated Unix socket in [BdsRootClient].
 */
object RootLauncher {
    private const val TAG = "BdsRootLauncher"
    const val BASE_DIR = "/data/local/tmp/native_bds"

    fun localSocketFile(context: Context): File = File(context.filesDir, "rootd.sock")
    fun localTokenFile(context: Context): File = File(context.filesDir, "rootd.token")

    /** Creates the per-install token inside the app private dir if missing. */
    @Synchronized
    fun ensureLocalToken(context: Context): String {
        val f = localTokenFile(context)
        if (f.exists()) {
            val t = try {
                f.readText().trim()
            } catch (_: Throwable) {
                ""
            }
            if (t.length >= 16) return t
        }
        val bytes = ByteArray(24)
        SecureRandom().nextBytes(bytes)
        val hex = bytes.joinToString("") { "%02x".format(it) }
        f.parentFile?.mkdirs()
        f.writeText(hex + "\n")
        f.setReadable(true, true)
        f.setWritable(true, true)
        return hex
    }

    /**
     * Starts the root daemon (single `su -c` call). Tries the installed script
     * at /data/local/tmp/native_bds/root_daemon.sh first; if absent, reports a
     * clear error telling the user to run install_and_run.sh.
     */
    fun startDaemon(
        context: Context,
        mode: String = "helix",
        pairipPolicy: String = "warn",
    ): LaunchResult {
        if (mode !in listOf("helix", "headless", "jni")) {
            return LaunchResult(false, "invalid mode: $mode")
        }
        if (pairipPolicy !in listOf("warn", "strict", "off")) {
            return LaunchResult(false, "invalid pairip policy: $pairipPolicy")
        }
        ensureLocalToken(context)
        val sock = localSocketFile(context).absolutePath
        val token = localTokenFile(context).absolutePath
        val uid = Process.myUid()
        val gid = try {
            android.system.Os.getgid()
        } catch (_: Throwable) {
            uid
        }
        val script = "$BASE_DIR/root_daemon.sh"
        val cmd = buildString {
            append("if [ ! -d $BASE_DIR ]; then echo 'BASE_DIR_MISSING: $BASE_DIR'; exit 126; fi; ")
            append("if [ -f $script ]; then ")
            append("sh $script start --base $BASE_DIR ")
            append("--socket $sock --token-file $token ")
            append("--uid $uid --gid $gid --mode $mode --pairip-policy $pairipPolicy --autostart")
            append("; else echo 'ROOT_DAEMON_SCRIPT_MISSING: $script'; exit 127; fi")
        }
        return runSu(cmd, timeoutSec = 25)
    }

    fun stopDaemon(context: Context): LaunchResult {
        val script = "$BASE_DIR/root_daemon.sh"
        val cmd = "if [ -f $script ]; then sh $script stop; else echo 'ROOT_DAEMON_SCRIPT_MISSING'; exit 127; fi"
        return runSu(cmd, timeoutSec = 20)
    }

    private fun runSu(cmd: String, timeoutSec: Int): LaunchResult {
        return try {
            val process = ProcessBuilder("su", "-c", cmd).redirectErrorStream(true).start()
            // StringBuffer is synchronized: the reader thread and the timeout
            // path can touch it concurrently.
            val out = StringBuffer()
            val reader = Thread {
                try {
                    process.inputStream.bufferedReader().use { r -> out.append(r.readText()) }
                } catch (e: Exception) {
                    out.append("reader error: ${e.message}")
                }
            }
            reader.isDaemon = true
            reader.start()
            val finished = process.waitFor(timeoutSec.toLong(), TimeUnit.SECONDS)
            if (!finished) {
                process.destroy()
                if (!process.waitFor(500, TimeUnit.MILLISECONDS)) {
                    process.destroyForcibly()
                }
                reader.join(1000)
                return LaunchResult(false, "su timed out after ${timeoutSec}s\n$out")
            }
            reader.join(1000)
            val code = process.exitValue()
            val text = out.toString()
            Log.d(TAG, "su -c exit=$code output=$text")
            LaunchResult(code == 0, text.trim())
        } catch (e: Exception) {
            LaunchResult(false, "cannot run su: ${e.message}")
        }
    }
}
