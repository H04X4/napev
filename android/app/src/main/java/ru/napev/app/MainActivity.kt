package ru.napev.app

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.launch
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.data.local.SessionStore
import ru.napev.app.notifications.Notifier
import ru.napev.app.ui.navigation.NapevRoot

class MainActivity : ComponentActivity() {
    private var flags by mutableStateOf<SessionStore.Flags?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        val splash = installSplashScreen()
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.auto(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.auto(android.graphics.Color.TRANSPARENT, android.graphics.Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)

        val container = (application as NapevApp).container
        // Keep the splash until the session is decrypted, so the first frame is the right screen.
        splash.setKeepOnScreenCondition { flags == null }
        lifecycleScope.launch {
            val loaded = container.sessionStore.load()
            container.deviceId = loaded.deviceId
            flags = loaded
            container.analytics.track("app.opened")
        }
        handleIntent(intent)

        setContent {
            NapevTheme {
                flags?.let { NapevRoot(initialFlags = it) }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIntent(intent)
    }

    private fun handleIntent(intent: Intent?) {
        val container = (application as NapevApp).container
        intent?.getStringExtra(Notifier.EXTRA_ID)?.let { id ->
            container.onNotificationOpen(id, intent.getStringExtra(Notifier.EXTRA_ACTION).orEmpty())
            // Handled once: a recreated activity must not open it again.
            intent.removeExtra(Notifier.EXTRA_ID)
        }
        val data = intent?.data ?: return
        if (data.scheme == "napev" && data.host == "payment") {
            data.getQueryParameter("purchase_id")?.let { (application as NapevApp).container.onPaymentReturn(it) }
        }
    }
}
