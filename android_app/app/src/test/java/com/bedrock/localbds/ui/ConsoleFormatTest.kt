package com.bedrock.localbds.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ConsoleFormatTest {
    // Real Helix slog lines (from native_bds/experiments/helix_native evidence).
    private val gameruleLine =
        "time=2026-12-31T15:01:07.689Z level=INFO msg=Command part=console command=gamerule " +
            "text=\"doDayLightCycle = true, doMobSpawning = true, keepInventory = false\""
    private val simLine =
        "time=2026-12-31T15:01:07.689Z level=INFO msg=Command part=console command=simdistance " +
            "text=\"The simulation distance is 4 chunks.\""
    private val failLine =
        "time=2026-12-31T15:01:07.689Z level=WARN msg=Command part=console " +
            "command=\"gamerule dooMbSpawning\" key=commands.generic.syntax params=\"[gamerule  dooMbSpawning ]\""
    private val stillStarting =
        "time=2026-12-31T15:01:07.689Z level=WARN msg=\"The server is still starting; try the command again\" command=list"

    @Test
    fun extractsQuotedTextFromSuccessLine() {
        assertEquals(
            "The simulation distance is 4 chunks.",
            consoleText(simLine),
        )
        assertEquals(
            "doDayLightCycle = true, doMobSpawning = true, keepInventory = false",
            consoleText(gameruleLine),
        )
        assertNull(consoleText(failLine))
    }

    @Test
    fun parsesGameruleList() {
        val text = consoleText(gameruleLine)!!
        val parsed = LinkedHashMap<String, String>()
        text.split(", ").forEach { part ->
            val eq = part.indexOf(" = ")
            if (eq > 0) parsed[part.substring(0, eq).trim()] = part.substring(eq + 3).trim()
        }
        assertEquals("true", parsed["doMobSpawning"])
        assertEquals("false", parsed["keepInventory"])
    }

    @Test
    fun detectsCommandFailureAndStarting() {
        assertTrue(consoleFailed(failLine))
        assertTrue(consoleFailed(stillStarting))
        assertFalse(consoleFailed(gameruleLine))
        assertFalse(consoleFailed(simLine))
    }

    @Test
    fun summarisesSuccessAndFailureLines() {
        assertEquals("✓ The simulation distance is 4 chunks.", consoleSummary(simLine))
        assertEquals(
            "✗ commands.generic.syntax [gamerule  dooMbSpawning ]",
            consoleSummary(failLine),
        )
        assertEquals("Server đang khởi động, thử lại sau.", consoleSummary(stillStarting))
    }

    @Test
    fun failureInOneCommandLineMarksOutputFailedEvenIfAnotherSucceeds() {
        val mixed = gameruleLine + "\n" + failLine
        assertTrue(consoleFailed(mixed))
        assertEquals("✓ doDayLightCycle = true, doMobSpawning = true, keepInventory = false\n" +
            "✗ commands.generic.syntax [gamerule  dooMbSpawning ]", consoleSummary(mixed))
    }
}
