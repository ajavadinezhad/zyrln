package com.zyrln.relay

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class UsageCounterTest {
    @Test fun addsDifferencesWithinOneDay() {
        val c = UsageCounter()
        c.update(UsageSnapshot(5, 100, 1000), "2026-12-12")
        val total = c.update(UsageSnapshot(8, 150, 1600), "2026-12-12")
        assertEquals(UsageSnapshot(8, 150, 1600), total)
    }

    @Test fun keepsTotalAcrossProcessRestart() {
        val c = UsageCounter(day = "2026-12-12", today = UsageSnapshot(10, 10, 10), lastSeen = UsageSnapshot(10, 10, 10))
        // New process: engine counters restart from zero.
        c.lastSeen = UsageSnapshot.ZERO
        val total = c.update(UsageSnapshot(3, 4, 5), "2026-12-12")
        assertEquals(UsageSnapshot(13, 14, 15), total)
    }

    @Test fun lowerReadingCountsAsRestart() {
        val c = UsageCounter(day = "2026-12-12", today = UsageSnapshot(10, 10, 10), lastSeen = UsageSnapshot(10, 10, 10))
        val total = c.update(UsageSnapshot(2, 2, 2), "2026-12-12")
        assertEquals(UsageSnapshot(12, 12, 12), total)
    }

    @Test fun startsFreshOnNewDay() {
        val c = UsageCounter(day = "2026-12-12", today = UsageSnapshot(500, 5, 5), lastSeen = UsageSnapshot(500, 5, 5))
        val total = c.update(UsageSnapshot(510, 7, 9), "2026-12-13")
        assertEquals(UsageSnapshot(10, 2, 4), total)
    }

    @Test fun warnsNearPersonalQuota() {
        assertFalse(UsageTracker.nearLimit(UsageSnapshot(15_999, 0, 0)))
        assertTrue(UsageTracker.nearLimit(UsageSnapshot(16_000, 0, 0)))
    }

    @Test fun formatsBytes() {
        assertEquals("512 B", UsageTracker.formatBytes(512))
        assertEquals("1.5 KB", UsageTracker.formatBytes(1536))
        assertEquals("2.0 MB", UsageTracker.formatBytes(2L * 1024 * 1024))
    }

    @Test fun accountUsageCurrentOnlyInsideWindow() {
        val since = 1_000_000L
        val u = AccountUsage(10, 20, since, since + 5)
        assertTrue(u.current(since + 60_000))
        assertFalse(u.current(since + UsageTracker.WINDOW_MS))
        assertFalse(AccountUsage(10, 20, 0, 5).current(since))
        assertFalse(AccountUsage(10, 20, since, 0).current(since + 1))
    }
}
