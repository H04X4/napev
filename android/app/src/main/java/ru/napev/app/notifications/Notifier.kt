package ru.napev.app.notifications

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import ru.napev.app.MainActivity
import ru.napev.app.R
import ru.napev.app.domain.AppNotification

/** Shows inbox notifications on the phone, in channels people can switch off one by one. */
object Notifier {
    const val EXTRA_ID = "napev.notification.id"
    const val EXTRA_ACTION = "napev.notification.action"

    private const val CHANNEL_SONGS = "songs"
    private const val CHANNEL_PAYMENTS = "payments"
    private const val CHANNEL_NEWS = "news"

    fun createChannels(context: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val manager = context.getSystemService(NotificationManager::class.java)
        manager.createNotificationChannels(
            listOf(
                NotificationChannel(CHANNEL_SONGS, "Готовые песни", NotificationManager.IMPORTANCE_HIGH)
                    .apply { description = "Когда песня создана или не получилась" },
                NotificationChannel(CHANNEL_PAYMENTS, "Оплата", NotificationManager.IMPORTANCE_DEFAULT)
                    .apply { description = "Когда оплата прошла и песни зачислены" },
                NotificationChannel(CHANNEL_NEWS, "Новости и предложения", NotificationManager.IMPORTANCE_DEFAULT)
                    .apply { description = "Сообщения от команды Напева" },
            ),
        )
    }

    fun canPost(context: Context): Boolean {
        if (!NotificationManagerCompat.from(context).areNotificationsEnabled()) return false
        return Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
    }

    fun show(context: Context, n: AppNotification) {
        if (!canPost(context)) return
        val channel = when (n.kind) {
            "song_ready", "song_failed" -> CHANNEL_SONGS
            "payment_succeeded" -> CHANNEL_PAYMENTS
            else -> CHANNEL_NEWS
        }
        val open = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
            putExtra(EXTRA_ID, n.id)
            putExtra(EXTRA_ACTION, n.action)
        }
        val pending = PendingIntent.getActivity(
            context,
            n.id.hashCode(),
            open,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val notification = NotificationCompat.Builder(context, channel)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(0xFFD4205C.toInt())
            .setContentTitle(n.title)
            .setContentText(n.body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(n.body))
            .setContentIntent(pending)
            .setAutoCancel(true)
            .setCategory(if (channel == CHANNEL_NEWS) NotificationCompat.CATEGORY_PROMO else NotificationCompat.CATEGORY_STATUS)
            .build()
        try {
            NotificationManagerCompat.from(context).notify(n.id.hashCode(), notification)
        } catch (_: SecurityException) {
            // Permission revoked between the check and the post.
        }
    }
}
