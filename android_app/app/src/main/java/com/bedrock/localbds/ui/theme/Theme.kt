package com.bedrock.localbds.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val BdsColors = darkColorScheme(
    primary = Color(0xFF6FD08C),
    onPrimary = Color(0xFF06280F),
    primaryContainer = Color(0xFF1C4A2A),
    onPrimaryContainer = Color(0xFFB8F5C8),
    secondary = Color(0xFF7FC8F8),
    onSecondary = Color(0xFF06243A),
    tertiary = Color(0xFFFFC46B),
    background = Color(0xFF0E1216),
    onBackground = Color(0xFFE3E8EE),
    surface = Color(0xFF151B22),
    onSurface = Color(0xFFE3E8EE),
    surfaceVariant = Color(0xFF1F2832),
    onSurfaceVariant = Color(0xFFB6C2CF),
    error = Color(0xFFFF7A7A),
    outline = Color(0xFF3A4654),
)

@Composable
fun BdsTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = BdsColors, content = content)
}
