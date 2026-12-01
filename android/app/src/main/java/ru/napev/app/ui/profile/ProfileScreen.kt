package ru.napev.app.ui.profile

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.rounded.Logout
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.AllInclusive
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.LibraryMusic
import androidx.compose.material.icons.rounded.NotificationsNone
import androidx.compose.material.icons.rounded.Schedule
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import coil.compose.AsyncImage
import kotlinx.coroutines.launch
import ru.napev.app.BuildConfig
import ru.napev.app.R
import ru.napev.app.core.designsystem.components.EmptyState
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.Section
import ru.napev.app.core.designsystem.components.SectionHeader
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.components.pressable
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.util.localTime
import ru.napev.app.core.util.plural
import ru.napev.app.core.util.songsWord
import ru.napev.app.di.AppContainer
import ru.napev.app.di.appViewModel
import ru.napev.app.domain.Balance
import ru.napev.app.domain.SongPackage
import ru.napev.app.domain.User
import ru.napev.app.notifications.rememberNotificationPermission
import ru.napev.app.ui.navigation.BottomSpacer
import ru.napev.app.ui.paywall.PaywallSheet

class ProfileViewModel(private val app: AppContainer) : ViewModel() {
    val session = app.auth.session
    val balance = app.billing.balance
    val songs = app.songs.songs
    val unread = app.notifications.unread
    val paywallRequested = app.paywallRequested
    var error by mutableStateOf<String?>(null)
        private set

    fun refresh() = viewModelScope.launch {
        if (app.auth.session.value == null) return@launch
        launch { app.billing.refresh() }
        launch { app.auth.refreshProfile() }
        if (app.songs.songs.value == null) launch { app.songs.refreshSongs() }
    }

    fun paywallShown() {
        app.paywallRequested.value = false
    }

    fun openLibrary() = app.openTab(1)

    fun signOut(done: () -> Unit) = viewModelScope.launch {
        app.player.close()
        app.auth.signOut()
        done()
    }

    fun deleteAccount(done: () -> Unit) = viewModelScope.launch {
        app.player.close()
        app.auth.deleteAccount().onSuccess { done() }.onFailure { error = it.message }
    }
}

@Composable
fun ProfileScreen(
    onSignIn: () -> Unit,
    onSignedOut: () -> Unit,
    onOpenNotifications: () -> Unit,
    onCreate: () -> Unit,
) {
    val vm = appViewModel { ProfileViewModel(it) }
    val c = NapevTheme.colors
    val session by vm.session.collectAsState()
    val balance by vm.balance.collectAsState()
    val songs by vm.songs.collectAsState()
    val unread by vm.unread.collectAsState()
    val paywallRequested by vm.paywallRequested.collectAsState()
    val permission = rememberNotificationPermission()
    var paywall by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }

    LaunchedEffect(session?.user?.id) { vm.refresh() }
    LaunchedEffect(paywallRequested, session != null) {
        if (paywallRequested && session != null) {
            paywall = true
            vm.paywallShown()
        }
    }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item {
            Text(
                "Профиль",
                style = NapevTheme.type.hero,
                color = c.ink,
                modifier = Modifier.statusBarsPadding().padding(top = 12.dp, start = 4.dp).semantics { heading() },
            )
        }

        val s = session
        if (s == null) {
            item { SignedOut(onSignIn) }
            item { BottomSpacer() }
            return@LazyColumn
        }

        item { UserCard(s.user) }

        item { BalanceHero(balance, onCreate = onCreate, onBuy = { paywall = true }) }

        val packages = balance?.packages.orEmpty()
        if (packages.isNotEmpty()) {
            item { SectionHeader("Пакеты песен") }
            item { PackagesCard(packages, onBuy = { paywall = true }) }
        }

        item { SectionHeader("Мои песни") }
        item {
            val all = songs.orEmpty()
            val created = all.count { !it.isWorking }
            Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                StatTile(
                    icon = Icons.Rounded.LibraryMusic,
                    value = if (songs == null) "—" else created.toString(),
                    label = if (songs == null) "песен" else plural(created, "песня создана", "песни создано", "песен создано"),
                    tint = c.accent,
                    onClick = { vm.openLibrary() },
                    modifier = Modifier.weight(1f).fillMaxHeight(),
                )
                StatTile(
                    icon = Icons.Rounded.Favorite,
                    value = if (songs == null) "—" else all.count { it.isFavorite }.toString(),
                    label = "в избранном",
                    tint = Color(0xFFFF5F6D),
                    onClick = { vm.openLibrary() },
                    modifier = Modifier.weight(1f).fillMaxHeight(),
                )
            }
        }

        item { SectionHeader("Настройки") }
        item {
            Section(padding = 4) {
                MenuRow(
                    icon = Icons.Rounded.NotificationsNone,
                    title = "Уведомления",
                    subtitle = when {
                        !permission.granted -> "Выключены — не узнаете, когда песня готова"
                        unread > 0 -> "Новых: $unread"
                        else -> "Включены"
                    },
                    badge = unread.takeIf { it > 0 },
                    onClick = onOpenNotifications,
                )
            }
        }

        item { SectionHeader("Аккаунт") }
        item {
            Section(padding = 4) {
                MenuRow(Icons.AutoMirrored.Rounded.Logout, "Выйти", null) { vm.signOut(onSignedOut) }
                Divider()
                MenuRow(Icons.Rounded.DeleteOutline, "Удалить аккаунт", "Песни и покупки удалятся навсегда", destructive = true) { confirmDelete = true }
            }
        }

        vm.error?.let { item { Text(it, style = NapevTheme.type.footnote, color = c.danger, modifier = Modifier.padding(horizontal = 4.dp)) } }

        item {
            Text(
                "Напев на праздник · версия ${BuildConfig.VERSION_NAME}",
                style = NapevTheme.type.caption,
                color = c.inkTertiary,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
            )
        }
        item { BottomSpacer() }
    }

    if (paywall) PaywallSheet(onDismiss = { paywall = false }, onPurchased = { paywall = false })

    if (confirmDelete) {
        AlertDialog(
            onDismissRequest = { confirmDelete = false },
            title = { Text("Удалить аккаунт?") },
            text = { Text("Песни и купленные пакеты пропадут без возможности восстановления.") },
            confirmButton = {
                TextButton(onClick = {
                    confirmDelete = false
                    vm.deleteAccount(onSignedOut)
                }) { Text("Удалить", color = c.danger) }
            },
            dismissButton = { TextButton(onClick = { confirmDelete = false }) { Text("Отмена", color = c.ink) } },
            containerColor = c.surface,
        )
    }
}

@Composable
private fun SignedOut(onSignIn: () -> Unit) {
    Section {
        Box(Modifier.fillMaxWidth().height(140.dp), contentAlignment = Alignment.Center) {
            Vinyl("#FF5F6D", "#FFC371", "🎂", size = 120.dp, spinning = true)
        }
        EmptyState(
            title = "Вы не вошли",
            message = "Войдите через VK ID или Яндекс ID — каждый день несколько песен бесплатно.",
            action = { PrimaryButton("Войти", onClick = onSignIn, modifier = Modifier.fillMaxWidth()) },
        )
    }
}

@Composable
private fun UserCard(user: User) {
    val c = NapevTheme.colors
    Section(padding = 18) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier
                    .size(72.dp)
                    .border(2.dp, Brush.linearGradient(listOf(Color(0xFFFFC371), Color(0xFFD4205C))), CircleShape)
                    .padding(4.dp)
                    .clip(CircleShape)
                    .background(Brush.linearGradient(listOf(Color(0xFFFF5F6D), Color(0xFFD4205C)))),
                contentAlignment = Alignment.Center,
            ) {
                Text(user.greetingName.take(1).uppercase(), style = NapevTheme.type.title1, color = Color.White)
                if (user.avatarUrl.isNotBlank()) {
                    AsyncImage(model = user.avatarUrl, contentDescription = null, contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
                }
            }
            Spacer(Modifier.width(14.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    user.displayName.ifBlank { user.greetingName },
                    style = NapevTheme.type.title2,
                    color = c.ink,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                if (user.email.isNotBlank()) {
                    Text(user.email, style = NapevTheme.type.footnote, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
                Spacer(Modifier.height(8.dp))
                ProviderChip(user.providers.firstOrNull())
            }
        }
    }
}

@Composable
private fun ProviderChip(provider: String?) {
    val c = NapevTheme.colors
    Row(
        Modifier.clip(RoundedCornerShape(50)).background(c.surfaceSunken).padding(start = 4.dp, end = 10.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        when (provider) {
            "vk" -> Box(Modifier.size(20.dp).clip(CircleShape).background(c.vk), contentAlignment = Alignment.Center) {
                Icon(painterResource(R.drawable.ic_vk), contentDescription = null, tint = Color.White, modifier = Modifier.size(14.dp))
            }
            "yandex" -> Box(Modifier.size(20.dp).clip(CircleShape).background(Color(0xFFFC3F1D)), contentAlignment = Alignment.Center) {
                Text("Я", color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.Bold)
            }
            else -> Spacer(Modifier.width(6.dp))
        }
        Spacer(Modifier.width(6.dp))
        Text(
            when (provider) {
                "vk" -> "VK ID"
                "yandex" -> "Яндекс ID"
                else -> "Аккаунт Напева"
            },
            style = NapevTheme.type.caption,
            color = c.ink,
        )
    }
}

/** How many songs can be made right now: the free ones for today and the purchased ones. */
@Composable
private fun BalanceHero(balance: Balance?, onCreate: () -> Unit, onBuy: () -> Unit) {
    val total = balance?.totalAvailable ?: 0
    val hasPackages = !balance?.packages.isNullOrEmpty()
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(28.dp))
            .background(Brush.linearGradient(listOf(Color(0xFF2B1036), Color(0xFF7A1E4A), Color(0xFFE0336B))))
            .padding(20.dp),
    ) {
        Box(Modifier.fillMaxWidth()) {
            Vinyl(
                colorFrom = "#FFD27A",
                colorTo = "#FF8A5B",
                emoji = "🎵",
                size = 128.dp,
                spinning = total > 0,
                modifier = Modifier.align(Alignment.TopEnd).offset(x = 44.dp, y = (-30).dp),
            )
            Column(
                Modifier.clearAndSetSemantics {
                    contentDescription = if (balance == null) "Загружаем баланс" else "Можно создать $total ${songsWord(total)}"
                },
            ) {
                Text("Можно создать сейчас", style = NapevTheme.type.footnote, color = Color.White.copy(alpha = 0.85f))
                Row(verticalAlignment = Alignment.Bottom) {
                    Text(if (balance == null) "—" else total.toString(), style = NapevTheme.type.hero.copy(fontSize = 56.sp), color = Color.White)
                    Spacer(Modifier.width(10.dp))
                    Text(
                        if (balance == null) "" else songsWord(total),
                        style = NapevTheme.type.title3,
                        color = Color.White,
                        modifier = Modifier.padding(bottom = 10.dp),
                    )
                }
            }
        }

        Spacer(Modifier.height(14.dp))
        Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            FreeTile(balance, Modifier.weight(1f).fillMaxHeight())
            PaidTile(balance, Modifier.weight(1f).fillMaxHeight())
        }

        Spacer(Modifier.height(16.dp))
        if (total > 0) {
            PrimaryButton(
                "Создать песню",
                icon = Icons.Rounded.Add,
                onClick = onCreate,
                container = Color.White,
                content = Color(0xFF7A1E4A),
                modifier = Modifier.fillMaxWidth(),
            )
        } else {
            PrimaryButton(
                if (hasPackages) "Купить песни" else "Скоро снова бесплатно",
                onClick = onBuy,
                enabled = hasPackages,
                container = Color.White,
                content = Color(0xFF7A1E4A),
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun FreeTile(balance: Balance?, modifier: Modifier) {
    val left = balance?.freeLeftToday ?: 0
    val limit = balance?.freeDailyLimit ?: 0
    val fraction by animateFloatAsState(if (limit > 0) left.toFloat() / limit else 0f, tween(700), label = "free-ring")
    HeroTile(
        modifier = modifier.clearAndSetSemantics {
            contentDescription = if (balance == null) {
                "Бесплатные песни загружаются"
            } else {
                "Бесплатно сегодня: $left из $limit. Обновится в ${localTime(balance.resetsAt)}"
            }
        },
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(40.dp), contentAlignment = Alignment.Center) {
                Canvas(Modifier.fillMaxSize()) {
                    val stroke = 5.dp.toPx()
                    val arc = Size(size.width - stroke, size.height - stroke)
                    val topLeft = Offset(stroke / 2, stroke / 2)
                    drawArc(Color.White.copy(alpha = 0.22f), 0f, 360f, false, topLeft, arc, style = Stroke(stroke))
                    drawArc(Color(0xFFFFD27A), -90f, 360f * fraction, false, topLeft, arc, style = Stroke(stroke, cap = StrokeCap.Round))
                }
                Text("$left", style = NapevTheme.type.headline, color = Color.White)
            }
            Spacer(Modifier.width(10.dp))
            Column {
                Text("Бесплатно", style = NapevTheme.type.subhead.copy(fontWeight = FontWeight.SemiBold), color = Color.White)
                Text(if (balance == null) "…" else "$left из $limit сегодня", style = NapevTheme.type.caption, color = Color.White.copy(alpha = 0.8f))
            }
        }
        Spacer(Modifier.height(10.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Rounded.Schedule, contentDescription = null, tint = Color.White.copy(alpha = 0.8f), modifier = Modifier.size(14.dp))
            Spacer(Modifier.width(4.dp))
            Text(
                if (balance == null) "" else "Обновится в ${localTime(balance.resetsAt)}",
                style = NapevTheme.type.caption,
                color = Color.White.copy(alpha = 0.8f),
            )
        }
    }
}

@Composable
private fun PaidTile(balance: Balance?, modifier: Modifier) {
    val paid = balance?.paidCredits ?: 0
    HeroTile(
        modifier = modifier.clearAndSetSemantics {
            contentDescription = if (balance == null) "Купленные песни загружаются" else "Из пакетов: $paid, не сгорают"
        },
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(40.dp).clip(CircleShape).background(Color.White.copy(alpha = 0.16f)), contentAlignment = Alignment.Center) {
                Text("$paid", style = NapevTheme.type.headline, color = Color.White)
            }
            Spacer(Modifier.width(10.dp))
            Column {
                Text("Из пакетов", style = NapevTheme.type.subhead.copy(fontWeight = FontWeight.SemiBold), color = Color.White)
                Text(if (balance == null) "…" else "$paid ${songsWord(paid)}", style = NapevTheme.type.caption, color = Color.White.copy(alpha = 0.8f))
            }
        }
        Spacer(Modifier.height(10.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Rounded.AllInclusive, contentDescription = null, tint = Color.White.copy(alpha = 0.8f), modifier = Modifier.size(14.dp))
            Spacer(Modifier.width(4.dp))
            Text("Не сгорают", style = NapevTheme.type.caption, color = Color.White.copy(alpha = 0.8f))
        }
    }
}

@Composable
private fun HeroTile(modifier: Modifier, content: @Composable () -> Unit) {
    Column(
        modifier
            .clip(RoundedCornerShape(18.dp))
            .background(Color.White.copy(alpha = 0.12f))
            .padding(12.dp),
    ) { content() }
}

@Composable
private fun PackagesCard(packages: List<SongPackage>, onBuy: () -> Unit) {
    val c = NapevTheme.colors
    Section(padding = 4) {
        packages.forEachIndexed { index, p ->
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .pressable(onBuy)
                    .semantics(mergeDescendants = true) { contentDescription = "${p.title} за ${p.priceLabel}" }
                    .padding(12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(48.dp).clip(RoundedCornerShape(14.dp)).background(c.accentSoft),
                    contentAlignment = Alignment.Center,
                ) {
                    Text("${p.generations}", style = NapevTheme.type.title3, color = c.accentText)
                }
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            p.title,
                            style = NapevTheme.type.headline,
                            color = c.ink,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false),
                        )
                        if (p.badge.isNotBlank()) {
                            Spacer(Modifier.width(6.dp))
                            Text(
                                p.badge,
                                style = NapevTheme.type.caption,
                                color = c.onAccent,
                                modifier = Modifier.clip(RoundedCornerShape(50)).background(c.accent).padding(horizontal = 7.dp, vertical = 1.dp),
                            )
                        }
                    }
                    Text(
                        "${perSong(p)} за песню · не сгорают",
                        style = NapevTheme.type.footnote,
                        color = c.inkSecondary,
                        maxLines = 1,
                    )
                }
                Spacer(Modifier.width(10.dp))
                Text(
                    p.priceLabel,
                    style = NapevTheme.type.headline,
                    color = c.accentText,
                    modifier = Modifier.clip(RoundedCornerShape(50)).background(c.accentSoft).padding(horizontal = 12.dp, vertical = 6.dp),
                )
            }
            if (index < packages.lastIndex) Divider()
        }
    }
}

@Composable
private fun StatTile(icon: ImageVector, value: String, label: String, tint: Color, onClick: () -> Unit, modifier: Modifier) {
    val c = NapevTheme.colors
    Column(
        modifier
            .clip(RoundedCornerShape(22.dp))
            .background(c.surface)
            .pressable(onClick)
            .semantics(mergeDescendants = true) { contentDescription = "$value $label" }
            .padding(16.dp),
    ) {
        Box(Modifier.size(36.dp).clip(RoundedCornerShape(12.dp)).background(tint.copy(alpha = 0.14f)), contentAlignment = Alignment.Center) {
            Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(20.dp))
        }
        Spacer(Modifier.height(12.dp))
        Text(value, style = NapevTheme.type.title1, color = c.ink)
        Text(label, style = NapevTheme.type.footnote, color = c.inkSecondary)
    }
}

@Composable
private fun MenuRow(
    icon: ImageVector,
    title: String,
    subtitle: String?,
    destructive: Boolean = false,
    badge: Int? = null,
    onClick: () -> Unit,
) {
    val c = NapevTheme.colors
    val tint = if (destructive) c.danger else c.ink
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).pressable(onClick).padding(horizontal = 12.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(34.dp).clip(RoundedCornerShape(10.dp)).background((if (destructive) c.danger else c.inkSecondary).copy(alpha = 0.12f)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(20.dp))
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(title, style = NapevTheme.type.body, color = tint)
            if (subtitle != null) Text(subtitle, style = NapevTheme.type.footnote, color = c.inkSecondary)
        }
        if (badge != null) {
            Text(
                if (badge > 9) "9+" else badge.toString(),
                style = NapevTheme.type.caption,
                color = c.onAccent,
                modifier = Modifier.clip(RoundedCornerShape(50)).background(c.accent).padding(horizontal = 7.dp, vertical = 2.dp),
            )
            Spacer(Modifier.width(6.dp))
        }
        if (!destructive) {
            Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, contentDescription = null, tint = c.inkTertiary)
        }
    }
}

@Composable
private fun Divider() {
    Box(Modifier.fillMaxWidth().padding(start = 58.dp).height(0.5.dp).background(NapevTheme.colors.separator))
}

private fun perSong(p: SongPackage): String {
    val kopecks = if (p.generations > 0) (p.priceKopecks + p.generations / 2) / p.generations else p.priceKopecks
    return if (kopecks % 100 == 0) "${kopecks / 100} ₽" else "%d,%02d ₽".format(kopecks / 100, kopecks % 100)
}
