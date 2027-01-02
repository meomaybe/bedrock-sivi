package com.bedrock.localbds.data

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FolderNamesTest {
    @Test
    fun acceptsNormalFolderNames() {
        assertTrue(isValidPathComponent("Bedrock level"))
        assertTrue(isValidPathComponent("SinhTon"))
        assertTrue(isValidPathComponent("world-2027.01.01"))
        assertTrue(isValidPathComponent("a..b"))
    }

    @Test
    fun rejectsTraversalSeparatorsAndControlChars() {
        assertFalse(isValidPathComponent(""))
        assertFalse(isValidPathComponent("."))
        assertFalse(isValidPathComponent(".."))
        assertFalse(isValidPathComponent("a/b"))
        assertFalse(isValidPathComponent("a\\b"))
        assertFalse(isValidPathComponent("../worlds"))
        assertFalse(isValidPathComponent("world\nname"))
        assertFalse(isValidPathComponent("world\u0000name"))
        assertFalse(isValidPathComponent("world\tname"))
    }
}
