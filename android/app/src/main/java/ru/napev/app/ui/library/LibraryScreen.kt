package ru.napev.app.ui.library

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.GraphicEq
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import ru.napev.app.core.designsystem.components.EmptyState
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.Section
import ru.napev.app.core.designsystem.components.SelectChip
import ru.napev.app.core.designsystem.components.StatusPill
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.components.pressable
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.designsystem.theme.parseHex
import ru.napev.app.core.util.formatTime
import ru.napev.app.core.util.plural
import ru.napev.app.core.util.songsWord
import ru.napev.app.di.AppContainer
import ru.napev.app.di.appViewModel
import ru.napev.app.domain.Catalog
import ru.napev.app.domain.Song
import ru.napev.app.domain.SongStatus
import ru.napev.app.player.PlayerState
import ru.napev.app.ui.common.statusText
import ru.napev.app.ui.navigation.BottomSpacer

class LibraryViewModel(private val app: AppContainer) : ViewModel() {
    val session = app.auth.session
    val songs = app.songs.songs
    val catalog = app.songs.catalog
    val player = app.player.state
    var refreshing by mutableStateOf(false)
        private set

    init {
        // While something is being made, keep the list fresh.
        viewModelScope.launch {
            while (isActive) {
                delay(5_000)
                if (app.auth.session.value != null && songs.value.orEmpty().any { it.isWorking }) app.songs.refreshSongs()
            }
        }
    }

    fun refresh() = viewModelScope.launch {
        if (app.auth.session.value == null) return@launch
        refreshing = true
        if (catalog.value.occasions.isEmpty()) app.songs.refreshCatalog()
        app.songs.refreshSongs()
        refreshing = false
    }

    fun toggle(song: Song) {
        if (player.value.song?.id != song.id) app.analytics.track("song.played")
        app.player.toggle(song)
    }
}

/** A filter above the list: everything, favourites, or one occasion. */
private sealed interface Filter {
    data object All : Filter
    data object Favorites : Filter
    data class Occasion(val slug: String) : Filter
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LibraryScreen(onOpenSong: (String) -> Unit, onCreate: () -> Unit, onSignIn: () -> Unit) {
    val vm = appViewModel { LibraryViewModel(it) }
    val c = NapevTheme.colors
    val session by vm.session.collectAsState()
    val songs by vm.songs.collectAsState()
    val catalog by vm.catalog.collectAsState()
    val player by vm.player.collectAsState()
    var filterKey by rememberSaveable { mutableStateOf("all") }
    val filter: Filter = when {
        filterKey == "all" -> Filter.All
        filterKey == "favorites" -> Filter.Favorites
        else -> Filter.Occasion(filterKey.removePrefix("occasion:"))
    }

    LaunchedEffect(session?.user?.id) { vm.refresh() }

    val all = songs.orEmpty()
    val working = all.filter { it.isWorking }
    val finished = all.filterNot { it.isWorking }
    val visible = finished.filter {
        when (filter) {
            Filter.All -> true
            Filter.Favorites -> it.isFavorite
            is Filter.Occasion -> it.occasion == filter.slug
        }
    }
    // The newest ready song gets the big card when nothing is filtered.
    val featured = if (filter == Filter.All) visible.firstOrNull { it.status == SongStatus.ready } else null
    val grid = visible.filterNot { it.id == featured?.id }

    PullToRefreshBox(isRefreshing = vm.refreshing, onRefresh = { vm.refresh() }, modifier = Modifier.fillMaxSize()) {
        LazyVerticalGrid(
            columns = GridCells.Adaptive(minSize = 156.dp),
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(horizontal = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            fullWidth("header") {
                Column(Modifier.statusBarsPadding().padding(top = 12.dp, start = 4.dp, bottom = 4.dp)) {
                    Text("Мои песни", style = NapevTheme.type.hero, color = c.ink)
                    if (session != null && all.isNotEmpty()) {
                        val favorites = all.count { it.isFavorite }
                        val summary = buildList {
                            add("${all.size} ${songsWord(all.size)}")
                            if (favorites > 0) add("$favorites в избранном")
                            if (working.isNotEmpty()) add("${working.size} ${plural(working.size, "создаётся", "создаются", "создаются")}")
                        }
                        Text(summary.joinToString(" · "), style = NapevTheme.type.subhead, color = c.inkSecondary)
                    }
                }
            }

            when {
                session == null -> fullWidth("signed-out") {
                    LibraryEmpty(
                        title = "Здесь будут ваши песни",
                        message = "Войдите, чтобы создавать песни и слушать их на любом телефоне.",
                        button = "Войти",
                        onClick = onSignIn,
                    )
                }
                songs == null -> fullWidth("loading") {
                    Box(Modifier.fillMaxWidth().padding(vertical = 48.dp), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(color = c.accent, strokeWidth = 2.5.dp, modifier = Modifier.size(28.dp))
                    }
                }
                all.isEmpty() -> fullWidth("empty") {
                    LibraryEmpty(
                        title = "Пока ни одной песни",
                        message = "Первая песня — самая волнительная. Выберите повод, а мы сочиним остальное.",
                        button = "Создать песню",
                        onClick = onCreate,
                    )
                }
                else -> {
                    working.forEach { song ->
                        fullWidth("working-${song.id}") { WorkingCard(song, catalog, onClick = { onOpenSong(song.id) }) }
                    }

                    if (finished.isNotEmpty()) {
                        fullWidth("filters") {
                            Filters(finished, catalog, filterKey, onSelect = { filterKey = it })
                        }
                    }

                    featured?.let { song ->
                        fullWidth("featured-${song.id}") {
                            FeaturedCard(
                                song = song,
                                catalog = catalog,
                                player = player,
                                onOpen = { onOpenSong(song.id) },
                                onToggle = { vm.toggle(song) },
                            )
                        }
                    }

                    if (visible.isEmpty() && finished.isNotEmpty()) {
                        fullWidth("filter-empty") {
                            Section {
                                EmptyState(
                                    if (filter == Filter.Favorites) "В избранном пусто" else "Таких песен нет",
                                    if (filter == Filter.Favorites) "Нажмите ♥ на экране песни, чтобы она оказалась здесь." else "Выберите другой повод или создайте новую песню.",
                                )
                            }
                        }
                    }

                    items(grid, key = { it.id }) { song ->
                        SongCard(
                            song = song,
                            catalog = catalog,
                            player = player,
                            onOpen = { onOpenSong(song.id) },
                            onToggle = { vm.toggle(song) },
                        )
                    }
                }
            }

            fullWidth("bottom") { BottomSpacer() }
        }
    }
}

private fun LazyGridScope.fullWidth(key: String, content: @Composable () -> Unit) =
    item(key = key, span = { GridItemSpan(maxLineSpan) }) { content() }

@Composable
private fun Filters(songs: List<Song>, catalog: Catalog, selected: String, onSelect: (String) -> Unit) {
    val occasions = songs.groupingBy { it.occasion }.eachCount().entries.sortedByDescending { it.value }
    val favorites = songs.count { it.isFavorite }
    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        item { SelectChip("Все", selected = selected == "all", onClick = { onSelect("all") }) }
        if (favorites > 0) {
            item { SelectChip("Избранное", selected = selected == "favorites", onClick = { onSelect("favorites") }, emoji = "♥") }
        }
        if (occasions.size > 1) {
            items(occasions, key = { it.key }) { (slug, _) ->
                val item = catalog.occasion(slug)
                SelectChip(
                    label = item?.title ?: slug,
                    selected = selected == "occasion:$slug",
                    onClick = { onSelect("occasion:$slug") },
                    emoji = item?.emoji?.takeIf { it.isNotBlank() },
                )
            }
        }
    }
}

/** The newest song, large, with its cover colors and a play button. */
@Composable
private fun FeaturedCard(song: Song, catalog: Catalog, player: PlayerState, onOpen: () -> Unit, onToggle: () -> Unit) {
    val from = parseHex(song.colorFrom, Color(0xFFFF5F6D))
    val to = parseHex(song.colorTo, Color(0xFFFFC371))
    val occasion = catalog.occasion(song.occasion)
    val playing = player.song?.id == song.id && player.isPlaying
    Box(
        Modifier
            .fillMaxWidth()
            .height(196.dp)
            .clip(RoundedCornerShape(28.dp))
            .background(Brush.linearGradient(listOf(from, to)))
            // A scrim under the text keeps white type readable on light covers.
            .background(Brush.horizontalGradient(0f to Color.Black.copy(alpha = 0.42f), 0.75f to Color.Transparent))
            .pressable(onOpen)
            .semantics { contentDescription = "Последняя песня: ${song.title}" },
    ) {
        Vinyl(
            song.colorFrom,
            song.colorTo,
            occasion?.emoji ?: "🎵",
            size = 190.dp,
            spinning = playing,
            modifier = Modifier.align(Alignment.CenterEnd).offset(x = 52.dp),
        )
        Column(Modifier.fillMaxSize().padding(20.dp), verticalArrangement = Arrangement.SpaceBetween) {
            Column(Modifier.fillMaxWidth(0.68f)) {
                Text("Последняя песня", style = NapevTheme.type.footnote, color = Color.White.copy(alpha = 0.85f))
                Spacer(Modifier.height(4.dp))
                Text(
                    song.title.ifBlank { song.recipientName },
                    style = NapevTheme.type.title2,
                    color = Color.White,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(4.dp))
                Text(meta(song, catalog), style = NapevTheme.type.footnote, color = Color.White.copy(alpha = 0.85f), maxLines = 1)
            }
            PlayButton(playing = playing, buffering = player.song?.id == song.id && player.isBuffering, title = song.title, onClick = onToggle, size = 52)
        }
    }
}

@Composable
private fun SongCard(song: Song, catalog: Catalog, player: PlayerState, onOpen: () -> Unit, onToggle: () -> Unit) {
    val c = NapevTheme.colors
    val from = parseHex(song.colorFrom, Color(0xFFFF5F6D))
    val to = parseHex(song.colorTo, Color(0xFFFFC371))
    val occasion = catalog.occasion(song.occasion)
    val isCurrent = player.song?.id == song.id
    val playing = isCurrent && player.isPlaying
    val failed = song.status == SongStatus.failed

    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(24.dp))
            .background(c.surface)
            .pressable(onOpen)
            .semantics(mergeDescendants = false) { contentDescription = "Песня ${song.title}" }
            .padding(8.dp),
    ) {
        BoxWithConstraints(
            Modifier
                .fillMaxWidth()
                .aspectRatio(1f)
                .clip(RoundedCornerShape(18.dp))
                .background(Brush.linearGradient(listOf(from.copy(alpha = if (failed) 0.45f else 1f), to.copy(alpha = if (failed) 0.45f else 1f)))),
        ) {
            Vinyl(
                song.colorFrom,
                song.colorTo,
                occasion?.emoji ?: "🎵",
                size = maxWidth * 0.78f,
                spinning = playing,
                modifier = Modifier.align(Alignment.Center),
            )
            if (song.isFavorite) {
                Box(
                    Modifier.align(Alignment.TopEnd).padding(8.dp).size(28.dp).clip(CircleShape).background(Color.Black.copy(alpha = 0.28f)),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Icons.Rounded.Favorite, contentDescription = "В избранном", tint = Color.White, modifier = Modifier.size(16.dp))
                }
            }
            when {
                failed -> StatusPill("Не получилось", c.danger, Icons.Rounded.ErrorOutline, Modifier.align(Alignment.BottomStart).padding(8.dp).background(c.surface, RoundedCornerShape(50)))
                song.status == SongStatus.ready -> PlayButton(
                    playing = playing,
                    buffering = isCurrent && player.isBuffering,
                    title = song.title,
                    onClick = onToggle,
                    size = 40,
                    modifier = Modifier.align(Alignment.BottomEnd).padding(8.dp),
                )
            }
        }
        Spacer(Modifier.height(10.dp))
        Text(
            song.title.ifBlank { song.recipientName },
            style = NapevTheme.type.headline,
            color = c.ink,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(horizontal = 4.dp),
        )
        Row(Modifier.padding(horizontal = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            if (playing) {
                Icon(Icons.Rounded.GraphicEq, contentDescription = "Играет", tint = c.accent, modifier = Modifier.size(14.dp))
                Spacer(Modifier.width(4.dp))
            }
            Text(meta(song, catalog), style = NapevTheme.type.footnote, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.height(4.dp))
    }
}

/** A song that is still being made: which stage it is at, with a gentle progress bar. */
@Composable
private fun WorkingCard(song: Song, catalog: Catalog, onClick: () -> Unit) {
    val c = NapevTheme.colors
    val occasion = catalog.occasion(song.occasion)
    val target = when (song.status) {
        SongStatus.queued -> 0.12f
        SongStatus.writing_lyrics -> 0.4f
        else -> 0.75f
    }
    val progress by animateFloatAsState(target, tween(900), label = "working-progress")
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(22.dp))
            .background(c.surface)
            .pressable(onClick)
            .semantics {
                contentDescription = "Создаём песню для ${song.recipientName}"
                stateDescription = statusText(song.status)
            }
            .padding(14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Vinyl(song.colorFrom, song.colorTo, occasion?.emoji ?: "🎵", size = 56.dp, spinning = true)
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text("Создаём песню для ${song.recipientName}", style = NapevTheme.type.headline, color = c.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Spacer(Modifier.height(2.dp))
            Text(statusText(song.status) + " · обычно пару минут", style = NapevTheme.type.footnote, color = c.inkSecondary, maxLines = 1)
            Spacer(Modifier.height(10.dp))
            LinearProgressIndicator(
                progress = { progress },
                modifier = Modifier.fillMaxWidth().height(6.dp).clip(RoundedCornerShape(50)),
                color = c.accent,
                trackColor = c.surfaceSunken,
                drawStopIndicator = {},
            )
        }
    }
}

@Composable
private fun PlayButton(playing: Boolean, buffering: Boolean, title: String, onClick: () -> Unit, size: Int, modifier: Modifier = Modifier) {
    Box(
        modifier
            .size(size.dp)
            .clip(CircleShape)
            .background(Color.White)
            .pressable(onClick = onClick, haptic = true)
            .semantics {
                contentDescription = if (playing) "Пауза: $title" else "Слушать: $title"
                stateDescription = if (playing) "Играет" else "На паузе"
            },
        contentAlignment = Alignment.Center,
    ) {
        if (buffering) {
            CircularProgressIndicator(Modifier.size((size * 0.45f).dp), color = Color(0xFF7A1E4A), strokeWidth = 2.dp)
        } else {
            Icon(
                if (playing) Icons.Rounded.Pause else Icons.Rounded.PlayArrow,
                contentDescription = null,
                tint = Color(0xFF7A1E4A),
                modifier = Modifier.size((size * 0.58f).dp),
            )
        }
    }
}

@Composable
private fun LibraryEmpty(title: String, message: String, button: String, onClick: () -> Unit) {
    Section {
        Box(Modifier.fillMaxWidth().height(150.dp), contentAlignment = Alignment.Center) {
            Vinyl("#C471F5", "#FA71CD", "💍", size = 96.dp, modifier = Modifier.offset((-70).dp, 18.dp))
            Vinyl("#00C6FB", "#005BEA", "🎄", size = 96.dp, modifier = Modifier.offset(70.dp, 22.dp))
            Vinyl("#FF5F6D", "#FFC371", "🎂", size = 130.dp, spinning = true)
        }
        EmptyState(
            title = title,
            message = message,
            action = { PrimaryButton(button, onClick = onClick, modifier = Modifier.fillMaxWidth()) },
        )
    }
}

private fun meta(song: Song, catalog: Catalog): String = listOfNotNull(
    catalog.occasion(song.occasion)?.title,
    song.durationSec.takeIf { it > 0 }?.let { formatTime(it * 1000L) },
).joinToString(" · ")
