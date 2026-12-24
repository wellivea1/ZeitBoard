package org.non24.planner

import org.junit.Assert.assertEquals
import org.junit.Test
import org.non24.planner.ui.readLicences

class LicencesTest {
    @Test
    fun `the gathered text is read back, with its lines as long as the phone is wide`() {
        val gathered = listOf(
            "MIT\nZeitBoard\n\nCopyright (c) 2026\n\nPermission is hereby granted, free of\ncharge, to anyone.\n",
            "Apache License 2.0\nandroidx.core:core 1.18.0, com.google.zxing:core 3.5.4\n\n   1. Definitions.\n\n      \"License\" shall mean\n      the terms.\n",
        ).joinToString("\n" + "=".repeat(78) + "\n")
        val (own, others) = readLicences(gathered)
        assertEquals("MIT", own.name)
        assertEquals(listOf("ZeitBoard"), own.works)
        assertEquals(listOf("Copyright (c) 2026", "Permission is hereby granted, free of charge, to anyone."), own.paragraphs)
        assertEquals(listOf("androidx.core:core 1.18.0", "com.google.zxing:core 3.5.4"), others.works)
        assertEquals(listOf("1. Definitions.", "\"License\" shall mean the terms."), others.paragraphs)
    }
}
