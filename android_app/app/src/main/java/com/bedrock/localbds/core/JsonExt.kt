package com.bedrock.localbds.core

import org.json.JSONArray
import org.json.JSONObject

fun parseJsonObject(text: String?): JSONObject? {
    if (text.isNullOrBlank()) return null
    return try {
        JSONObject(text.removePrefix("\uFEFF"))
    } catch (_: Exception) {
        null
    }
}

fun JSONObject.optStringOrNull(key: String): String? {
    if (!has(key) || isNull(key)) return null
    return optString(key)
}

fun JSONObject.optStringList(key: String): List<String> {
    val arr = optJSONArray(key) ?: return emptyList()
    val out = ArrayList<String>(arr.length())
    for (i in 0 until arr.length()) out.add(arr.optString(i))
    return out
}

fun JSONArray.toStringList(): List<String> {
    val out = ArrayList<String>(length())
    for (i in 0 until length()) out.add(optString(i))
    return out
}
