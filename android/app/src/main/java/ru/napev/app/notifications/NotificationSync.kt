package ru.napev.app.notifications

import android.content.Context
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.Data
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import ru.napev.app.NapevApp
import ru.napev.app.domain.AppNotification
import java.time.OffsetDateTime
import java.util.concurrent.TimeUnit

/**
 * Brings new notifications to the phone without a push provider: a periodic check
 * (Android runs it about every 15 minutes) plus a short burst of quick checks while
 * something the person is waiting for is in progress — a song or a payment.
 */
object NotificationSync {
    private const val PERIODIC = "napev-notifications"
    private const val BURST = "napev-notifications-burst"
    private const val KEY_UNTIL = "until"
    private const val KEY_SINCE = "since"
    private const val KEY_WAIT_FOR = "wait_for"

    /** Wait for this payment-related notification kind. */
    const val WAIT_PAYMENT = "payment"

    /** Wait for the notification about this song. */
    fun waitSong(songId: String) = "song:$songId"

    private val online = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()

    fun schedule(context: Context) {
        val request = PeriodicWorkRequestBuilder<NotificationWorker>(15, TimeUnit.MINUTES)
            .setConstraints(online)
            .build()
        WorkManager.getInstance(context).enqueueUniquePeriodicWork(PERIODIC, ExistingPeriodicWorkPolicy.KEEP, request)
    }

    /**
     * Checks every 30 seconds for up to [minutes] until the awaited notification arrives:
     * [waitSong] for a song, [WAIT_PAYMENT] for a payment.
     */
    fun burst(context: Context, waitFor: String, minutes: Int = 10) {
        val now = System.currentTimeMillis()
        enqueueBurst(context, until = now + minutes * 60_000L, since = now, waitFor = waitFor, delaySeconds = 30)
    }

    fun cancel(context: Context) {
        WorkManager.getInstance(context).cancelUniqueWork(PERIODIC)
        WorkManager.getInstance(context).cancelUniqueWork(BURST)
    }

    internal fun enqueueBurst(context: Context, until: Long, since: Long, waitFor: String, delaySeconds: Long) {
        val data = Data.Builder().putLong(KEY_UNTIL, until).putLong(KEY_SINCE, since).putString(KEY_WAIT_FOR, waitFor).build()
        val request = OneTimeWorkRequestBuilder<NotificationWorker>()
            .setInitialDelay(delaySeconds, TimeUnit.SECONDS)
            .setConstraints(online)
            .setInputData(data)
            .build()
        WorkManager.getInstance(context).enqueueUniqueWork(BURST, ExistingWorkPolicy.REPLACE, request)
    }

    internal fun until(data: Data) = data.getLong(KEY_UNTIL, 0L)
    internal fun since(data: Data) = data.getLong(KEY_SINCE, 0L)
    internal fun waitFor(data: Data) = data.getString(KEY_WAIT_FOR).orEmpty()

    /** Whether the notification a burst waits for is already in the inbox. */
    internal fun arrived(items: List<AppNotification>, waitFor: String, since: Long): Boolean = when {
        waitFor.isEmpty() -> true
        waitFor == WAIT_PAYMENT -> items.any { it.kind == "payment_succeeded" && createdMillis(it) >= since - 60_000L }
        else -> items.any { it.action == waitFor }
    }

    private fun createdMillis(n: AppNotification): Long =
        runCatching { OffsetDateTime.parse(n.createdAt).toInstant().toEpochMilli() }.getOrDefault(0L)
}

class NotificationWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val app = applicationContext as NapevApp
        val container = app.container
        // Started by the system without the app open: read the saved session first.
        if (container.sessionStore.current() == null) container.sessionStore.load()
        if (container.sessionStore.current() == null) return Result.success()

        val inbox = container.notifications.refresh().getOrNull()
        val fresh = inbox?.items.orEmpty().filter { it.new }
        if (!app.inForeground) {
            fresh.reversed().forEach { Notifier.show(applicationContext, it) }
        }

        val until = NotificationSync.until(inputData)
        if (until > System.currentTimeMillis()) {
            val waitFor = NotificationSync.waitFor(inputData)
            val since = NotificationSync.since(inputData)
            // Keep checking while offline or until the awaited notification shows up.
            if (inbox == null || !NotificationSync.arrived(inbox.items, waitFor, since)) {
                NotificationSync.enqueueBurst(applicationContext, until, since, waitFor, delaySeconds = 30)
            }
        }
        return Result.success()
    }
}
