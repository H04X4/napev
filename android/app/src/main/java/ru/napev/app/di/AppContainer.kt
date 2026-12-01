package ru.napev.app.di

import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import okhttp3.OkHttpClient
import ru.napev.app.NapevApp
import ru.napev.app.data.local.SessionStore
import ru.napev.app.data.network.NapevApi
import ru.napev.app.data.network.Network
import ru.napev.app.data.repository.AnalyticsRepository
import ru.napev.app.data.repository.AuthRepository
import ru.napev.app.data.repository.BillingRepository
import ru.napev.app.data.repository.NotificationRepository
import ru.napev.app.data.repository.SongRepository
import ru.napev.app.player.PlayerController

/**
 * Manual dependency graph: small enough that a DI framework would add more
 * ceremony than it removes. Everything here is an app-wide singleton.
 */
class AppContainer(context: Context) {
    val appScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    val sessionStore = SessionStore(context)
    var deviceId: String = ""

    val httpClient: OkHttpClient by lazy { Network.client(sessionStore) }
    private val api: NapevApi by lazy { Network.api(httpClient) }

    val auth by lazy { AuthRepository(api, sessionStore) { deviceId } }
    val songs by lazy { SongRepository(api) }
    val billing by lazy { BillingRepository(api) }
    val analytics by lazy { AnalyticsRepository(api, appScope) { deviceId } }
    val player by lazy { PlayerController(context, appScope) }
    val notifications by lazy { NotificationRepository(api) }

    /** Purchase ids arriving through the napev://payment deep link. */
    private val _paymentReturns = MutableSharedFlow<String>(extraBufferCapacity = 4)
    val paymentReturns: SharedFlow<String> = _paymentReturns
    fun onPaymentReturn(purchaseId: String) {
        _paymentReturns.tryEmit(purchaseId)
    }

    /** A tapped system notification: its id and what to open. */
    data class NotificationOpen(val id: String, val action: String)

    /** Waits until the navigation picks it up (the tap can arrive before the UI exists). */
    val pendingNotificationOpen = MutableStateFlow<NotificationOpen?>(null)
    fun onNotificationOpen(id: String, action: String) {
        pendingNotificationOpen.value = NotificationOpen(id, action)
    }

    /** Set when something asks to show song packages; the profile screen opens them and resets it. */
    val paywallRequested = MutableStateFlow(false)

    /** A main tab another screen asked to show (0 home, 1 songs, 2 profile); reset once shown. */
    val requestedTab = MutableStateFlow<Int?>(null)
    fun openTab(index: Int) {
        requestedTab.value = index
    }
}

@Composable
fun appContainer(): AppContainer {
    val context = LocalContext.current
    return remember { (context.applicationContext as NapevApp).container }
}

/** Creates a ViewModel with access to the container. */
@Composable
inline fun <reified VM : ViewModel> appViewModel(key: String? = null, crossinline create: (AppContainer) -> VM): VM {
    val container = appContainer()
    return viewModel(key = key, factory = viewModelFactory { initializer { create(container) } })
}
