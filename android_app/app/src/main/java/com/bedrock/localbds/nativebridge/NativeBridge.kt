package com.bedrock.localbds.nativebridge

/**
 * Kotlin binding for `libbds_ctrl_jni.so`.
 *
 * The native library is a pure utility bridge: config file read/write,
 * server.properties parsing/validation, log parsing/filtering, SHA-256 and
 * one-shot AF_UNIX socket exchanges. It never loads libminecraftpe.so or
 * libpairipcore.so and contains no game logic.
 */
object NativeBridge {
    init {
        System.loadLibrary("bds_ctrl_jni")
    }

    external fun nativeVersion(): String
    external fun nativeParseLog(raw: String): String
    external fun nativeFilterLog(raw: String, tag: String, level: String, query: String, maxLines: Int): String
    external fun nativeParseProperties(raw: String): String
    external fun nativeUpsertProperty(raw: String, key: String, value: String): String
    external fun nativeValidateProperties(raw: String): String
    external fun nativeSha256File(path: String): String
    external fun nativeReadTextFile(path: String): String
    external fun nativeWriteTextFile(path: String, content: String): String
    external fun nativeCopyFile(src: String, dst: String): String
    external fun nativeFileInfo(path: String): String
    external fun nativeSocketExchange(socketPath: String, token: String, command: String, timeoutMs: Int): String
}
