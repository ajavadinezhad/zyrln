package com.zyrln.relay

import android.content.SharedPreferences
import androidx.core.content.edit
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/** Cumulative Apps Script counters reported by the Go engine. */
data class UsageSnapshot(val requests: Long, val bytesSent: Long, val bytesReceived: Long) {
    val bytes: Long get() = bytesSent + bytesReceived

    operator fun minus(other: UsageSnapshot) = UsageSnapshot(
        requests - other.requests,
        bytesSent - other.bytesSent,
        bytesReceived - other.bytesReceived,
    )

    operator fun plus(other: UsageSnapshot) = UsageSnapshot(
        requests + other.requests,
        bytesSent + other.bytesSent,
        bytesReceived + other.bytesReceived,
    )

    companion object {
        val ZERO = UsageSnapshot(0, 0, 0)
    }
}

/**
 * Turns the engine's process-lifetime counters into a per-day total.
 *
 * The engine counters only grow while the app process lives and restart at
 * zero with a new process, so each update adds the difference since the last
 * reading. A reading below the last one means the process restarted.
 */
class UsageCounter(
    var day: String = "",
    var today: UsageSnapshot = UsageSnapshot.ZERO,
    var lastSeen: UsageSnapshot = UsageSnapshot.ZERO,
) {
    fun update(current: UsageSnapshot, currentDay: String): UsageSnapshot {
        val restarted = current.requests < lastSeen.requests ||
            current.bytesSent < lastSeen.bytesSent ||
            current.bytesReceived < lastSeen.bytesReceived
        val delta = if (restarted) current else current - lastSeen
        if (day != currentDay) {
            day = currentDay
            today = UsageSnapshot.ZERO
        }
        today += delta
        lastSeen = current
        return today
    }
}

/** Persists the daily Google usage total in the app's preferences. */
object UsageTracker {
    /** Daily URL Fetch quota for a personal Google account; Workspace accounts get more. */
    const val PERSONAL_DAILY_REQUESTS = 20_000L
    const val WARN_FRACTION = 0.8

    private const val KEY_DAY = "usage_day"
    private const val KEY_REQ = "usage_today_requests"
    private const val KEY_SENT = "usage_today_sent"
    private const val KEY_RECV = "usage_today_received"

    // Last engine reading lives in memory only: it belongs to this process.
    private var lastSeen = UsageSnapshot.ZERO

    @Synchronized
    fun update(prefs: SharedPreferences, current: UsageSnapshot, currentDay: String = today()): UsageSnapshot {
        val counter = UsageCounter(
            day = prefs.getString(KEY_DAY, "") ?: "",
            today = UsageSnapshot(prefs.getLong(KEY_REQ, 0), prefs.getLong(KEY_SENT, 0), prefs.getLong(KEY_RECV, 0)),
            lastSeen = lastSeen,
        )
        val total = counter.update(current, currentDay)
        lastSeen = counter.lastSeen
        prefs.edit {
            putString(KEY_DAY, counter.day)
            putLong(KEY_REQ, total.requests)
            putLong(KEY_SENT, total.bytesSent)
            putLong(KEY_RECV, total.bytesReceived)
        }
        return total
    }

    fun nearLimit(total: UsageSnapshot): Boolean =
        total.requests >= (PERSONAL_DAILY_REQUESTS * WARN_FRACTION).toLong()

    fun today(): String = SimpleDateFormat("yyyy-MM-dd", Locale.ROOT).format(Date())

    fun formatBytes(bytes: Long): String {
        val units = arrayOf("B", "KB", "MB", "GB")
        var value = bytes.toDouble()
        var unit = 0
        while (value >= 1024 && unit < units.lastIndex) {
            value /= 1024
            unit++
        }
        return if (unit == 0) "$bytes B" else String.format(Locale.ROOT, "%.1f %s", value, units[unit])
    }
}
