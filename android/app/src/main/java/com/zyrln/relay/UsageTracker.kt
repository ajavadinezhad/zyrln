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

/**
 * Account-wide usage kept by the Apps Script deployment, shared by every app
 * that uses it. [sinceMs] starts Google's 24-hour quota window.
 */
data class AccountUsage(val requests: Long, val bytes: Long, val sinceMs: Long, val updatedMs: Long) {
    fun resetAtMs(): Long = sinceMs + UsageTracker.WINDOW_MS

    /** True while the reported window is still running. */
    fun current(nowMs: Long): Boolean = updatedMs > 0 && sinceMs > 0 && nowMs < resetAtMs()
}

/** Persists the daily Google usage total in the app's preferences. */
object UsageTracker {
    /** Daily URL Fetch quota for a personal Google account; Workspace accounts get more. */
    const val PERSONAL_DAILY_REQUESTS = 20_000L
    const val WARN_FRACTION = 0.8
    const val WINDOW_MS = 24L * 60 * 60 * 1000

    private const val KEY_ACC_REQ = "usage_account_requests"
    private const val KEY_ACC_BYTES = "usage_account_bytes"
    private const val KEY_ACC_SINCE = "usage_account_since"
    private const val KEY_ACC_UPDATED = "usage_account_updated"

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

    fun nearLimit(total: UsageSnapshot): Boolean = nearLimit(total.requests)

    fun nearLimit(requests: Long): Boolean =
        requests >= (PERSONAL_DAILY_REQUESTS * WARN_FRACTION).toLong()

    /**
     * Saves a fresh account total from the engine (if any) and returns the
     * stored one when its quota window is still running, so it survives
     * disconnects and app restarts.
     */
    fun account(prefs: SharedPreferences, live: AccountUsage, nowMs: Long = System.currentTimeMillis()): AccountUsage? {
        val stored = AccountUsage(
            prefs.getLong(KEY_ACC_REQ, 0),
            prefs.getLong(KEY_ACC_BYTES, 0),
            prefs.getLong(KEY_ACC_SINCE, 0),
            prefs.getLong(KEY_ACC_UPDATED, 0),
        )
        val best = if (live.updatedMs > stored.updatedMs) {
            prefs.edit {
                putLong(KEY_ACC_REQ, live.requests)
                putLong(KEY_ACC_BYTES, live.bytes)
                putLong(KEY_ACC_SINCE, live.sinceMs)
                putLong(KEY_ACC_UPDATED, live.updatedMs)
            }
            live
        } else stored
        return best.takeIf { it.current(nowMs) }
    }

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
