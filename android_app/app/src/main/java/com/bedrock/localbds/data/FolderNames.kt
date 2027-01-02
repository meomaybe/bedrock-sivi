package com.bedrock.localbds.data

/**
 * Validation for a single path component under the rootd base directory
 * (world folder, backup name). Rejects traversal, separators, NUL/control
 * characters and the special "."/".." components that rootd's normalize_rel
 * would otherwise resolve to a parent directory.
 */
internal fun isValidPathComponent(name: String): Boolean {
    if (name.isEmpty() || name == "." || name == "..") return false
    if (name.indexOf('/') >= 0 || name.indexOf('\\') >= 0) return false
    if (name.any { it.isISOControl() }) return false
    return true
}
