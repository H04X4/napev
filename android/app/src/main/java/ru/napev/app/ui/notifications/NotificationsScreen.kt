package ru.napev.app.ui.notifications

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Campaign
import androidx.compose.material.icons.rounded.CreditCard
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.NotificationsActive
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.launch
import ru.napev.app.core.designsystem.components.EmptyState
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.Section
import ru.napev.app.core.designsystem.components.TextAction
import ru.napev.app.core.designsystem.components.pressable
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.util.relativeTime
import ru.napev.app.di.AppContainer
import ru.napev.app.di.appViewModel
import ru.napev.app.domain.AppNotification
import ru.napev.app.notifications.rememberNotificationPermission

class NotificationsViewModel(private val app: AppContainer) : ViewModel() {
    val items = app.notifications.items
    val unread = app.notifications.unread
    var refreshing by mutableStateOf(false)
        private set
    var error by mutableStateOf<String?>(null)
        private set

    fun refresh() = viewModelScope.launch {
        refreshing = true
        app.notifications.refresh().onSuccess { error = null }.onFailure { error = it.message }
        refreshing = false
    }

    fun open(n: AppNotification) = viewModelScope.launch { app.notifications.markRead(n.id) }

    fun readAll() = viewModelScope.launch { app.notifications.markAllRead() }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NotificationsScreen(onBack: () -> Unit, onOpen: (AppNotification) -> Unit) {
    val vm = appViewModel { NotificationsViewModel(it) }
    val c = NapevTheme.colors
    val items by vm.items.collectAsState()
    val unread by vm.unread.collectAsState()
    val permission = rememberNotificationPermission()

    LaunchedEffect(Unit) { vm.refresh() }

    Column(Modifier.fillMaxSize().background(c.background).statusBarsPadding()) {
        Row(Modifier.fillMaxWidth().padding(start = 4.dp, end = 12.dp, top = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) {
                Icon(Icons.AutoMirrored.Rounded.ArrowBack, contentDescription = "Назад", tint = c.ink)
            }
            Spacer(Modifier.weight(1f))
            if (unread > 0) TextAction("Прочитать все", onClick = { vm.readAll() })
        }

        PullToRefreshBox(isRefreshing = vm.refreshing, onRefresh = { vm.refresh() }, modifier = Modifier.fillMaxSize()) {
            LazyColumn(
                Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 24.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                item {
                    Text("Уведомления", style = NapevTheme.type.hero, color = c.ink, modifier = Modifier.padding(start = 4.dp, bottom = 4.dp))
                }

                if (!permission.granted) {
                    item { PermissionCard(onEnable = { permission.request() }) }
                }

                val list = items
                when {
                    list == null && vm.error != null -> item {
                        Section { EmptyState("Не удалось загрузить", vm.error.orEmpty(), action = { PrimaryButton("Повторить", onClick = { vm.refresh() }) }) }
                    }
                    list == null -> item {
                        Text("Загружаем…", style = NapevTheme.type.subhead, color = c.inkSecondary, modifier = Modifier.padding(8.dp))
                    }
                    list.isEmpty() -> item {
                        Section {
                            EmptyState(
                                title = "Пока тихо",
                                message = "Здесь появятся сообщения о готовых песнях, оплате и новостях Напева.",
                            )
                        }
                    }
                    else -> items(list, key = { it.id }) { n ->
                        NotificationCard(n, onClick = {
                            vm.open(n)
                            onOpen(n)
                        })
                    }
                }
                item { Spacer(Modifier.navigationBarsPadding()) }
            }
        }
    }
}

@Composable
private fun PermissionCard(onEnable: () -> Unit) {
    val c = NapevTheme.colors
    Section {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconBadge(Icons.Rounded.NotificationsActive, c.accent)
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Text("Включите уведомления", style = NapevTheme.type.headline, color = c.ink)
                Text("Сообщим, когда песня будет готова и оплата пройдёт", style = NapevTheme.type.subhead, color = c.inkSecondary)
            }
        }
        Spacer(Modifier.height(14.dp))
        PrimaryButton("Включить", onClick = onEnable, modifier = Modifier.fillMaxWidth())
    }
}

@Composable
private fun NotificationCard(n: AppNotification, onClick: () -> Unit) {
    val c = NapevTheme.colors
    val (icon, tint) = when (n.kind) {
        "song_ready" -> Icons.Rounded.MusicNote to c.success
        "song_failed" -> Icons.Rounded.ErrorOutline to c.danger
        "payment_succeeded" -> Icons.Rounded.CreditCard to c.accent
        else -> Icons.Rounded.Campaign to Color(0xFF7B61FF)
    }
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(22.dp))
            .background(c.surface)
            .pressable(onClick)
            .semantics(mergeDescendants = true) {
                if (!n.isRead) contentDescription = "Новое. ${n.title}. ${n.body}"
            }
            .padding(14.dp),
        verticalAlignment = Alignment.Top,
    ) {
        IconBadge(icon, tint)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    n.title,
                    style = NapevTheme.type.headline.copy(fontWeight = if (n.isRead) FontWeight.Medium else FontWeight.Bold),
                    color = c.ink,
                    modifier = Modifier.weight(1f),
                )
                if (!n.isRead) {
                    Box(Modifier.padding(start = 8.dp).size(9.dp).clip(CircleShape).background(c.accent).clearAndSetSemantics { })
                }
            }
            Spacer(Modifier.height(2.dp))
            Text(n.body, style = NapevTheme.type.subhead, color = c.inkSecondary)
            Spacer(Modifier.height(6.dp))
            Text(relativeTime(n.createdAt), style = NapevTheme.type.caption, color = c.inkTertiary)
        }
    }
}

@Composable
private fun IconBadge(icon: ImageVector, tint: Color) {
    Box(Modifier.size(42.dp).clip(RoundedCornerShape(13.dp)).background(tint.copy(alpha = 0.14f)), contentAlignment = Alignment.Center) {
        Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(22.dp))
    }
}
