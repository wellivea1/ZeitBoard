package org.non24.planner

import java.time.Instant
import java.time.YearMonth
import java.time.ZoneId
import java.util.Locale
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.non24.planner.ui.InkPalette
import org.non24.planner.ui.PaperPalette
import org.non24.planner.ui.latestNightWords
import org.non24.planner.ui.monthName
import org.non24.planner.ui.nightPieces

class NightBarTest {
    private val zone = ZoneId.of("America/New_York")
    private val before = Locale.getDefault()

    @Before fun english() = Locale.setDefault(Locale.US)

    @After fun restore() = Locale.setDefault(before)

    private fun at(text: String) = Instant.parse(text)

    @Test
    fun aNightAcrossMidnightIsDrawnInTwoPieces() {
        // 10:30 PM to 6:08 AM in New York.
        assertEquals(listOf(0 to 368, 1350 to 1440), nightPieces(at("2026-12-21T03:30:00Z"), at("2026-12-21T11:08:00Z"), zone))
        // 3:20 PM to 10:56 PM: one piece.
        assertEquals(listOf(920 to 1376), nightPieces(at("2026-12-13T20:20:00Z"), at("2026-12-14T03:56:00Z"), zone))
        // Until midnight exactly: nothing on the other side.
        assertEquals(listOf(1080 to 1440), nightPieces(at("2026-12-13T23:00:00Z"), at("2026-12-14T05:00:00Z"), zone))
        assertEquals(listOf(0 to 1440), nightPieces(at("2026-12-13T23:00:00Z"), at("2026-12-15T05:00:00Z"), zone))
    }

    @Test
    fun theLatestNightNamesItsDayOnlyWhenItDidNotEndToday() {
        val start = at("2026-12-23T04:51:00Z")
        val end = at("2026-12-23T12:43:00Z")
        assertEquals("11:51 PM – 7:43 AM", latestNightWords(start, end, zone, at("2026-12-23T17:00:00Z"), use24HourTime = false))
        assertEquals("Wed 23 Dec, 23:51 – 07:43", latestNightWords(start, end, zone, at("2026-12-25T17:00:00Z"), use24HourTime = true))
    }

    @Test
    fun aMonthOfAnotherYearSaysWhichYear() {
        assertEquals("December", monthName(YearMonth.of(2026, 12), YearMonth.of(2026, 12), Locale.US))
        assertEquals("December 2025", monthName(YearMonth.of(2025, 12), YearMonth.of(2026, 1), Locale.US))
    }

    @Test
    fun recordedAndForecastSleepAreTheComputersTwoBlues() {
        // As --sleep-recorded and --sleep-forecast in the window's styles.css.
        assertEquals(listOf(0xFF2B3D5E, 0xFFBCC6DA), listOf(PaperPalette.sleepBlue, PaperPalette.sleepForecast).map { it.value.shr(32).toLong() })
        assertEquals(listOf(0xFF8EA4D8, 0xFF3B4868), listOf(InkPalette.sleepBlue, InkPalette.sleepForecast).map { it.value.shr(32).toLong() })
        assertTrue(PaperPalette.sleepBlue != PaperPalette.sleepForecast)
    }
}
