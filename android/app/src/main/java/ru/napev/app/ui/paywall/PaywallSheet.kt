package ru.napev.app.ui.paywall

import android.content.Context
import android.net.Uri
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.Lock
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLifecycleOwner
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.util.localTime
import ru.napev.app.core.util.songsWord
import ru.napev.app.di.AppContainer
import ru.napev.app.notifications.NotificationSync
import ru.napev.app.di.appViewModel

class PaywallViewModel(private val app: AppContainer) : ViewModel() {
    val balance = app.billing.balance
    var selected by mutableStateOf<String?>(null)
    var busy by mutableStateOf(false)
        private set
    var error by mutableStateOf<String?>(null)
        private set
    var paid by mutableStateOf(false)
        private set
    private var pendingPurchase: String? = null

    init {
        viewModelScope.launch {
            app.billing.refresh()
            if (selected == null) selected = balance.value?.packages?.firstOrNull()?.id
        }
        // The payment page sends people back with napev://payment?purchase_id=...
        viewModelScope.launch { app.paymentReturns.collect { checkPurchase(it) } }
    }

    fun buy(context: Context) {
        val packageId = selected ?: return
        busy = true
        error = null
        viewModelScope.launch {
            app.billing.startPurchase(packageId)
                .onSuccess { purchase ->
                    pendingPurchase = purchase.id
                    val url = purchase.confirmationUrl
                    if (url.isNullOrBlank()) {
                        error = "Не удалось открыть оплату"
                        busy = false
                    } else {
                        CustomTabsIntent.Builder().setShowTitle(true).build().launchUrl(context, Uri.parse(url))
                        // If the confirmation comes after the person left the app, it still reaches them.
                        NotificationSync.burst(context.applicationContext, NotificationSync.WAIT_PAYMENT, minutes = 15)
                    }
                }
                .onFailure {
                    error = it.message
                    busy = false
                }
        }
    }

    /** Called when the app returns to the foreground after the payment page. */
    fun onResumed() {
        pendingPurchase?.let { checkPurchase(it) }
    }

    private fun checkPurchase(id: String) {
        viewModelScope.launch {
            busy = true
            // The provider may confirm a moment after the redirect: re-check a few times.
            repeat(6) { attempt ->
                val purchase = app.billing.purchase(id).getOrNull()
                when (purchase?.status) {
                    "succeeded" -> {
                        pendingPurchase = null
                        app.billing.refresh()
                        paid = true
                        busy = false
                        return@launch
                    }
                    "canceled" -> {
                        pendingPurchase = null
                        error = "Оплата отменена"
                        busy = false
                        return@launch
                    }
                }
                delay(1_000L + attempt * 500)
            }
            busy = false
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PaywallSheet(onDismiss: () -> Unit, onPurchased: () -> Unit) {
    val vm = appViewModel(key = "paywall") { PaywallViewModel(it) }
    val c = NapevTheme.colors
    val context = LocalContext.current
    val balance by vm.balance.collectAsState()
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    val lifecycle = LocalLifecycleOwner.current.lifecycle
    DisposableEffect(lifecycle) {
        val observer = LifecycleEventObserver { _, event -> if (event == Lifecycle.Event.ON_RESUME) vm.onResumed() }
        lifecycle.addObserver(observer)
        onDispose { lifecycle.removeObserver(observer) }
    }
    LaunchedEffect(vm.paid) {
        if (vm.paid) {
            delay(1_200)
            onPurchased()
        }
    }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = c.background) {
        Column(Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 20.dp).padding(bottom = 16.dp)) {
            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                Vinyl("#FFD27A", "#FF8A5B", if (vm.paid) "🎉" else "🎁", size = 110.dp, spinning = true)
            }
            Spacer(Modifier.height(16.dp))
            val b = balance
            val outOfFree = b != null && b.freeLeftToday == 0
            Text(
                when {
                    vm.paid -> "Готово, песни на балансе"
                    outOfFree -> "Бесплатные песни на сегодня закончились"
                    else -> "Больше песен"
                },
                style = NapevTheme.type.title2,
                color = c.ink,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(8.dp))
            Text(
                when {
                    vm.paid && b != null -> "На балансе ${b.paidCredits} ${songsWord(b.paidCredits)}. Купленные песни не сгорают."
                    outOfFree -> "В ${localTime(b!!.resetsAt)} снова будет ${b.freeDailyLimit} ${songsWord(b.freeDailyLimit)} бесплатно. Или продолжите прямо сейчас:"
                    b != null -> "Каждый день ${b.freeDailyLimit} ${songsWord(b.freeDailyLimit)} бесплатно, а пакеты — когда хочется больше. Купленные песни не сгорают."
                    else -> ""
                },
                style = NapevTheme.type.subhead,
                color = c.inkSecondary,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(20.dp))

            if (!vm.paid) {
                b?.packages?.forEach { pkg ->
                    val selected = vm.selected == pkg.id
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .padding(bottom = 10.dp)
                            .clip(RoundedCornerShape(18.dp))
                            .background(c.surface)
                            .border(if (selected) 2.dp else 1.dp, if (selected) c.accent else c.separator, RoundedCornerShape(18.dp))
                            .selectable(selected = selected, role = Role.RadioButton, onClick = { vm.selected = pkg.id })
                            .padding(16.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(Modifier.size(44.dp).clip(RoundedCornerShape(12.dp)).background(c.accentSoft), contentAlignment = Alignment.Center) {
                            Text("${pkg.generations}", style = NapevTheme.type.title3, color = c.accentText)
                        }
                        Spacer(Modifier.width(14.dp))
                        Column(Modifier.weight(1f)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(pkg.title, style = NapevTheme.type.headline, color = c.ink)
                                if (pkg.badge.isNotBlank()) {
                                    Spacer(Modifier.width(6.dp))
                                    Text(
                                        pkg.badge,
                                        style = NapevTheme.type.caption,
                                        color = c.onAccent,
                                        modifier = Modifier.clip(RoundedCornerShape(50)).background(c.accent).padding(horizontal = 7.dp, vertical = 2.dp),
                                    )
                                }
                            }
                            if (pkg.description.isNotBlank()) Text(pkg.description, style = NapevTheme.type.footnote, color = c.inkSecondary)
                        }
                        Text(pkg.priceLabel, style = NapevTheme.type.title3, color = c.ink)
                        if (selected) {
                            Spacer(Modifier.width(8.dp))
                            Icon(Icons.Rounded.CheckCircle, contentDescription = null, tint = c.accent)
                        }
                    }
                }
                vm.error?.let {
                    Text(it, style = NapevTheme.type.footnote, color = c.danger, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth().padding(bottom = 8.dp))
                }
                val price = b?.packages?.firstOrNull { it.id == vm.selected }?.priceLabel.orEmpty()
                PrimaryButton(
                    text = if (price.isNotBlank()) "Оплатить $price" else "Оплатить",
                    onClick = { vm.buy(context) },
                    enabled = vm.selected != null,
                    loading = vm.busy,
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(Modifier.fillMaxWidth().padding(top = 10.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Rounded.Lock, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(14.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("Безопасная оплата через ЮKassa", style = NapevTheme.type.caption, color = c.inkSecondary)
                }
            } else {
                PrimaryButton("Продолжить", onClick = onPurchased, modifier = Modifier.fillMaxWidth())
            }
        }
    }
}
