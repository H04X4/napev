package ru.napev.app.ui.home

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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.NotificationsNone
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.layout
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.launch
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.Section
import ru.napev.app.core.designsystem.components.SectionHeader
import ru.napev.app.core.designsystem.components.TextAction
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.components.pressable
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.util.greeting
import ru.napev.app.di.AppContainer
import ru.napev.app.di.appViewModel
import ru.napev.app.ui.common.OccasionCard
import ru.napev.app.ui.common.SongRow
import ru.napev.app.ui.navigation.BottomSpacer

class HomeViewModel(private val app: AppContainer) : ViewModel() {
    val session = app.auth.session
    val catalog = app.songs.catalog
    val songs = app.songs.songs
    val unread = app.notifications.unread

    fun refresh() = viewModelScope.launch {
        launch { app.songs.refreshCatalog() }
        if (app.auth.session.value != null) {
            launch { app.billing.refresh() }
            launch { app.songs.refreshSongs() }
        }
    }
}

@Composable
fun HomeScreen(
    onCreate: (occasion: String) -> Unit,
    onOpenSong: (String) -> Unit,
    onOpenLibrary: () -> Unit,
    onOpenNotifications: () -> Unit,
) {
    val vm = appViewModel { HomeViewModel(it) }
    val c = NapevTheme.colors
    val session by vm.session.collectAsState()
    val catalog by vm.catalog.collectAsState()
    val songs by vm.songs.collectAsState()
    val unread by vm.unread.collectAsState()

    LaunchedEffect(session?.user?.id) { vm.refresh() }

    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        item {
            Column(Modifier.statusBarsPadding().padding(top = 12.dp, start = 4.dp, end = 4.dp)) {
                Text(
                    if (session != null) "${greeting()}, ${session!!.user.greetingName}" else greeting(),
                    style = NapevTheme.type.subhead,
                    color = c.inkSecondary,
                )
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("Напев", style = NapevTheme.type.hero, color = c.ink, modifier = Modifier.weight(1f))
                    if (session != null) NotificationBell(unread, onClick = onOpenNotifications)
                }
            }
        }

        item { HeroCard(onCreate = { onCreate("") }) }

        if (catalog.occasions.isNotEmpty()) {
            item { SectionHeader("Повод") }
            item {
                LazyRow(
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    contentPadding = PaddingValues(horizontal = 16.dp),
                    // The carousel bleeds to the screen edges past the column's side padding.
                    modifier = Modifier.fillMaxWidth().layout { measurable, constraints ->
                        val bleed = 16.dp.roundToPx()
                        val width = constraints.maxWidth + bleed * 2
                        val placeable = measurable.measure(constraints.copy(minWidth = width, maxWidth = width))
                        layout(constraints.maxWidth, placeable.height) { placeable.place(-bleed, 0) }
                    },
                ) {
                    items(catalog.occasions, key = { it.id }) { occasion ->
                        OccasionCard(occasion, onClick = { onCreate(occasion.slug) }, modifier = Modifier.width(156.dp).height(168.dp))
                    }
                }
            }
        }

        val recent = songs.orEmpty().take(3)
        if (recent.isNotEmpty()) {
            item {
                SectionHeader("Недавние") {
                    TextAction("Все", onClick = onOpenLibrary)
                }
            }
            item {
                Section(padding = 4) {
                    recent.forEach { song -> SongRow(song, catalog, onClick = { onOpenSong(song.id) }) }
                }
            }
        }

        item { SectionHeader("Как это работает") }
        item { HowItWorks() }
        item { BottomSpacer() }
    }
}

@Composable
private fun NotificationBell(unread: Int, onClick: () -> Unit) {
    val c = NapevTheme.colors
    Box(
        Modifier
            .size(40.dp)
            .clip(CircleShape)
            .background(c.surface)
            .pressable(onClick)
            .semantics { contentDescription = if (unread > 0) "Уведомления, новых: $unread" else "Уведомления" },
        contentAlignment = Alignment.Center,
    ) {
        Icon(Icons.Rounded.NotificationsNone, contentDescription = null, tint = c.ink, modifier = Modifier.size(22.dp))
        if (unread > 0) {
            Box(
                Modifier
                    .align(Alignment.TopEnd)
                    .offset(x = 2.dp, y = (-2).dp)
                    .heightIn(min = 18.dp)
                    .widthIn(min = 18.dp)
                    .clip(CircleShape)
                    .background(c.accent)
                    .padding(horizontal = 4.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(if (unread > 9) "9+" else unread.toString(), style = NapevTheme.type.caption, color = c.onAccent, maxLines = 1)
            }
        }
    }
}

@Composable
private fun HeroCard(onCreate: () -> Unit) {
    Box(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(28.dp))
            .background(Brush.linearGradient(listOf(Color(0xFF2B1036), Color(0xFF7A1E4A), Color(0xFFE0336B))))
            .padding(20.dp),
    ) {
        Vinyl(
            colorFrom = "#FFD27A",
            colorTo = "#FF8A5B",
            emoji = "🎁",
            size = 170.dp,
            spinning = true,
            modifier = Modifier.align(Alignment.TopEnd).offset(x = 56.dp, y = (-36).dp),
        )
        Column(Modifier.fillMaxWidth()) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Rounded.AutoAwesome, contentDescription = null, tint = Color(0xFFFFD27A), modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("Песня в подарок", style = NapevTheme.type.footnote, color = Color.White.copy(alpha = 0.85f))
            }
            Spacer(Modifier.height(10.dp))
            Text(
                "Личная песня\nза пару минут",
                style = NapevTheme.type.title1,
                color = Color.White,
                modifier = Modifier.fillMaxWidth(0.72f),
            )
            Spacer(Modifier.height(8.dp))
            Text(
                "С именем, историями и в любимом жанре. Такой больше ни у кого не будет.",
                style = NapevTheme.type.subhead,
                color = Color.White.copy(alpha = 0.85f),
                modifier = Modifier.fillMaxWidth(0.8f),
            )
            Spacer(Modifier.height(18.dp))
            PrimaryButton(
                text = "Создать песню",
                onClick = onCreate,
                container = Color.White,
                content = Color(0xFF7A1E4A),
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun HowItWorks() {
    val c = NapevTheme.colors
    val steps = listOf(
        Triple("1", "Расскажите о человеке", "Имя, пара историй и что пожелать"),
        Triple("2", "Выберите звучание", "Жанр, голос и настроение"),
        Triple("3", "Подарите песню", "Отправьте в мессенджер или включите на празднике"),
    )
    Section {
        steps.forEachIndexed { index, (number, title, text) ->
            Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(36.dp).clip(RoundedCornerShape(12.dp)).background(c.accentSoft), contentAlignment = Alignment.Center) {
                    Text(number, style = NapevTheme.type.headline, color = c.accentText)
                }
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(title, style = NapevTheme.type.headline, color = c.ink)
                    Text(text, style = NapevTheme.type.footnote, color = c.inkSecondary)
                }
            }
            if (index < steps.lastIndex) Spacer(Modifier.height(2.dp))
        }
    }
}
