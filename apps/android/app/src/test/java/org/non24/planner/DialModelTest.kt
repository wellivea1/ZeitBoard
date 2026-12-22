package org.non24.planner

import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import java.util.Locale
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test
import org.non24.planner.data.SyncedPlan
import org.non24.planner.domain.TimeWindow
import org.non24.planner.ui.dialPlans
import org.non24.planner.ui.DialSegment
import org.non24.planner.ui.DialState
import org.non24.planner.ui.ForecastPair
import org.non24.planner.ui.SleepAhead
import org.non24.planner.ui.dayClock
import org.non24.planner.ui.dayInSentence
import org.non24.planner.ui.dialCenter
import org.non24.planner.ui.dialSegments
import org.non24.planner.ui.leadParts
import org.non24.planner.ui.sleepAhead
import org.non24.planner.ui.snapshotPairs

class DialModelTest {
    private val zone = ZoneId.of("America/New_York")
    // Thursday 24 September, 4:10 PM in New York: the moment the design sketches use.
    private val now = Instant.parse("2026-09-24T20:10:00Z")
    private lateinit var locale: Locale

    @Before
    fun englishWords() {
        locale = Locale.getDefault()
        Locale.setDefault(Locale.US)
    }

    @After
    fun restoreLocale() = Locale.setDefault(locale)

    private fun at(hours: Double): Instant = now.plusSeconds((hours * 3600).toLong())

    // Times follow the phone's own 24-hour setting everywhere (ADR-0057).
    @Test fun `a day and a time are written on the phone's clock`() {
        val moment = now.atZone(zone)
        assertEquals("Sep 24, 4:10 PM", dayClock(moment, use24HourTime = false))
        assertEquals("Sep 24, 16:10", dayClock(moment, use24HourTime = true))
        assertEquals("Sep 24, 16:10 EDT", dayClock(moment, use24HourTime = true, withZone = true))
    }

    // Awake until the evening's uncertain onset, asleep, then an uncertain
    // morning edge: the sleep window and the waking windows overlap at both.
    private val forecast = listOf(
        ForecastPair(sleep = TimeWindow(at(7.333), at(18.0)), waking = TimeWindow(at(-10.0), at(9.417))),
        ForecastPair(sleep = TimeWindow(at(31.0), at(40.0)), waking = TimeWindow(at(15.083), at(33.0))),
    )

    @Test
    fun overlappingWindowsAreUncertain() {
        val segments = dialSegments(forecast, now, now.plus(Duration.ofHours(24)))
        assertEquals(
            listOf(DialState.AWAKE, DialState.UNCERTAIN, DialState.ASLEEP, DialState.UNCERTAIN, DialState.AWAKE),
            segments.map { it.state },
        )
        assertEquals(at(9.417), segments[1].end)
        assertEquals(now.plus(Duration.ofHours(24)), segments.last().end)
    }

    @Test
    fun theSentenceSaysBothRangesTheWayDesktopDoes() {
        val segments = dialSegments(forecast, now, now.plus(Duration.ofHours(24)))
        val sentence = leadParts(sleepAhead(segments), now, zone, use24HourTime = false).joinToString("") { it.text }
        assertEquals(
            "Sleep is likely to begin between 11:30 PM and 1:35 AM tonight, " +
                "and you will probably wake between 7:15 and 10:10 AM tomorrow.",
            sentence,
        )
    }

    /** The words are the computer's (relativeTime.test.ts). */
    @Test
    fun theSmallHoursBelongToTheNightBeforeThem() {
        val home = ZoneId.of("UTC")
        fun day(at: String, now: String) = dayInSentence(Instant.parse("2026-09-${at}:00Z"), Instant.parse("2026-09-${now}:00Z"), home)
        assertEquals(listOf("today", "tonight", "tonight", "tomorrow", "on Saturday"), listOf("24T17:15", "24T23:30", "25T00:15", "25T05:00", "26T00:15").map { day(it, "24T10:40") })
        assertEquals(listOf("tonight", "today", "today", "tomorrow"), listOf("25T03:00", "25T09:00", "25T23:00", "26T01:00").map { day(it, "25T01:30") })
        // Waking is named by the later end of its range.
        val waking = DialSegment(DialState.UNCERTAIN, Instant.parse("2026-09-25T04:00:00Z"), Instant.parse("2026-09-25T08:00:00Z"))
        val early = leadParts(SleepAhead(onset = null, wake = waking), Instant.parse("2026-09-24T22:00:00Z"), home, use24HourTime = true)
        assertEquals("This sleep is likely to end between 04:00 and 08:00 tomorrow.", early.joinToString("") { it.text })
    }

    @Test
    fun insideASleepOnlyItsEndIsGiven() {
        val asleepNow = listOf(
            ForecastPair(sleep = TimeWindow(at(-4.0), at(6.0)), waking = TimeWindow(at(3.0), at(20.0))),
        )
        val ahead = sleepAhead(dialSegments(asleepNow, now, now.plus(Duration.ofHours(24))))
        assertNull(ahead.onset)
        val sentence = leadParts(ahead, now, zone, use24HourTime = true).joinToString("") { it.text }
        assertEquals("This sleep is likely to end between 19:10 and 22:10 tonight.", sentence)
    }

    // What a server sends: each waking window follows its sleep, so the hours
    // before the first sleep have no window of their own.
    private val fromServer = listOf(
        ForecastPair(sleep = TimeWindow(at(3.0), at(13.0)), waking = TimeWindow(at(11.0), at(29.5))),
        ForecastPair(sleep = TimeWindow(at(28.0), at(38.0)), waking = TimeWindow(at(36.0), at(54.5))),
    )

    @Test
    fun theServersWakingStretchMakesTheFirstOnsetARange() {
        val segments = dialSegments(fromServer, now, now.plus(Duration.ofHours(24)), wakingUntil = at(4.5))
        assertEquals(
            listOf(DialState.AWAKE, DialState.UNCERTAIN, DialState.ASLEEP, DialState.UNCERTAIN, DialState.AWAKE),
            segments.map { it.state },
        )
        val sentence = leadParts(sleepAhead(segments), now, zone, use24HourTime = true).joinToString("") { it.text }
        assertEquals(
            "Sleep is likely to begin between 19:10 and 20:40 tonight, " +
                "and you will probably wake between 03:10 and 05:10 tomorrow.",
            sentence,
        )
        // A stretch that has already run out adds nothing.
        assertEquals(
            dialSegments(fromServer, now, now.plus(Duration.ofHours(24))),
            dialSegments(fromServer, now, now.plus(Duration.ofHours(24)), wakingUntil = now.minusSeconds(60)),
        )
    }

    // An older cached forecast has no such stretch. The sleep has still not
    // begun, so it is not called "this sleep".
    @Test
    fun aSleepThatHasNotBegunIsNeverCalledThisSleep() {
        val ahead = sleepAhead(dialSegments(fromServer, now, now.plus(Duration.ofHours(24))))
        assertNull(ahead.onset)
        val sentence = leadParts(ahead, now, zone, use24HourTime = true).joinToString("") { it.text }
        assertEquals(
            "Sleep is likely to begin after 19:10 tonight, and you will probably wake between 03:10 and 05:10 tomorrow.",
            sentence,
        )
    }

    @Test
    fun aLocalSnapshotIsReadAsAnOnsetWindowAndAWakeWindow() {
        val pairs = snapshotPairs(onset = TimeWindow(at(7.75), at(9.25)), wake = TimeWindow(at(15.417), at(17.25)))
        val segments = dialSegments(pairs, now, now.plus(Duration.ofHours(24)))
        assertEquals(
            listOf(DialState.AWAKE, DialState.UNCERTAIN, DialState.ASLEEP, DialState.UNCERTAIN, DialState.AWAKE),
            segments.map { it.state },
        )
        val sentence = leadParts(sleepAhead(segments), now, zone, use24HourTime = false).joinToString("") { it.text }
        assertEquals(
            "Sleep is likely to begin between 11:55 PM and 1:25 AM tonight, " +
                "and you will probably wake between 7:35 and 9:25 AM tomorrow.",
            sentence,
        )
    }

    @Test
    fun awakeIsOnlySaidWhileTheRecordsAreCurrent() {
        val wake = now.minus(Duration.ofMinutes(8 * 60 + 2))
        assertEquals("AWAKE", dialCenter(wake, now, zone, use24HourTime = false, current = true).kicker)
        assertEquals("8 h 2 m", dialCenter(wake, now, zone, use24HourTime = false, current = true).figure)
        val stale = dialCenter(wake, now, zone, use24HourTime = false, current = false)
        assertEquals("LAST WAKE RECORDED", stale.kicker)
        assertEquals("8 h 2 m ago", stale.figure)
    }

    @Test fun `plans are cut to the dial's day and anything outside it is left off`() {
        val now = Instant.parse("2026-09-26T12:00:00Z")
        val plans = listOf(
            SyncedPlan("Began earlier", now.minus(Duration.ofMinutes(30)), now.plus(Duration.ofMinutes(30))),
            SyncedPlan("Tomorrow evening", now.plus(Duration.ofHours(23)), now.plus(Duration.ofHours(25))),
            SyncedPlan("Yesterday", now.minus(Duration.ofHours(20)), now.minus(Duration.ofHours(19))),
            SyncedPlan("In two days", now.plus(Duration.ofHours(30)), now.plus(Duration.ofHours(31))),
        )
        val drawn = dialPlans(plans, now, now.plus(Duration.ofHours(24)))
        assertEquals(listOf("Began earlier", "Tomorrow evening"), drawn.map { it.title })
        assertEquals(now, drawn[0].start)
        assertEquals(now.plus(Duration.ofHours(24)), drawn[1].end)
    }
}
