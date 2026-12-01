package ru.napev.app.notifications

import android.Manifest
import android.content.Context
import android.content.Intent
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.LifecycleResumeEffect
import kotlinx.coroutines.launch
import ru.napev.app.di.appContainer

@Stable
class NotificationPermission internal constructor(
    granted: Boolean,
    private val askedBefore: () -> Boolean,
    private val ask: () -> Unit,
) {
    var granted by mutableStateOf(granted)
        internal set

    /** Whether it is fine to ask without the person tapping anything (only the first time). */
    val canAskAutomatically: Boolean get() = !granted && !askedBefore()

    fun request() = ask()
}

private const val PREFS = "napev_notifications"
private const val KEY_ASKED = "permission_asked"

/**
 * Asks for the system notification permission (Android 13+). After the first answer
 * the system dialog may no longer appear, so later requests open the app's settings.
 */
@Composable
fun rememberNotificationPermission(): NotificationPermission {
    val context = LocalContext.current
    val container = appContainer()
    val prefs = remember { context.getSharedPreferences(PREFS, Context.MODE_PRIVATE) }

    lateinit var state: NotificationPermission
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
        state.granted = Notifier.canPost(context)
        container.appScope.launch { container.notifications.reportPermission(state.granted) }
    }
    state = remember {
        NotificationPermission(
            granted = Notifier.canPost(context),
            askedBefore = { prefs.getBoolean(KEY_ASKED, false) },
            ask = {
                val asked = prefs.getBoolean(KEY_ASKED, false)
                prefs.edit().putBoolean(KEY_ASKED, true).apply()
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && !asked) {
                    launcher.launch(Manifest.permission.POST_NOTIFICATIONS)
                } else {
                    context.startActivity(
                        Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                            .putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
                    )
                }
            },
        )
    }
    // Coming back from the system settings may have changed the answer.
    LifecycleResumeEffect(state) {
        val now = Notifier.canPost(context)
        if (now != state.granted) {
            state.granted = now
            container.appScope.launch { container.notifications.reportPermission(now) }
        }
        onPauseOrDispose { }
    }
    return state
}
