package ru.napev.app.ui.song

import android.content.Context
import android.content.Intent
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.IosShare
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kyant.backdrop.backdrops.layerBackdrop
import com.kyant.backdrop.backdrops.rememberLayerBackdrop
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.Request
import ru.napev.app.core.designsystem.components.EmptyState
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.Section
import ru.napev.app.core.designsystem.components.SecondaryButton
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.components.pressable
import ru.napev.app.core.designsystem.glass.GlassCircleButton
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.designsystem.theme.parseHex
import ru.napev.app.core.util.formatTime
import ru.napev.app.data.network.Network
import ru.napev.app.di.AppContainer
import ru.napev.app.di.appContainer
import ru.napev.app.di.appViewModel
import ru.napev.app.domain.Song
import ru.napev.app.domain.SongStatus
import java.io.File

class SongViewModel(private val app: AppContainer, private val songId: String) : ViewModel() {
    val songs = app.songs.songs
    val catalog = app.songs.catalog
    val player = app.player.state
    var sharing by mutableStateOf(false)
        private set
    var message by mutableStateOf<String?>(null)

    init {
        viewModelScope.launch {
            if (catalog.value.occasions.isEmpty()) app.songs.refreshCatalog()
            app.songs.song(songId).onFailure { if (app.songs.cached(songId) == null) message = it.message }
        }
    }

    fun toggle(song: Song) {
        if (player.value.song?.id != song.id) app.analytics.track("song.played")
        app.player.toggle(song)
    }

    fun seek(fraction: Float) = app.player.seekTo(fraction)

    fun favorite(song: Song) = viewModelScope.launch {
        app.songs.setFavorite(song.id, !song.isFavorite).onFailure { message = it.message }
    }

    /** Downloads the audio to cache and opens the share sheet (messengers accept audio files). */
    fun share(context: Context, song: Song) = viewModelScope.launch {
        sharing = true
        val result = runCatching {
            withContext(Dispatchers.IO) {
                val dir = File(context.cacheDir, "shared").apply { mkdirs() }
                val ext = song.audioUrl.substringAfterLast('.', "mp3")
                val file = File(dir, "napev-${song.id.take(8)}.$ext")
                if (!file.exists()) {
                    app.httpClient.newCall(Request.Builder().url(Network.absolute(song.audioUrl)).build()).execute().use { resp ->
                        check(resp.isSuccessful) { "HTTP ${resp.code}" }
                        file.outputStream().use { out -> resp.body!!.byteStream().copyTo(out) }
                    }
                }
                file
            }
        }
        sharing = false
        result.onSuccess { file ->
            val uri = FileProvider.getUriForFile(context, "${context.packageName}.files", file)
            val intent = Intent(Intent.ACTION_SEND).apply {
                type = "audio/*"
                putExtra(Intent.EXTRA_STREAM, uri)
                putExtra(Intent.EXTRA_TEXT, "${song.title} 🎵 Песня сделана в Напеве")
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            context.startActivity(Intent.createChooser(intent, "Отправить песню"))
            app.analytics.track("song.shared")
        }.onFailure { message = "Не удалось подготовить файл. Проверьте интернет." }
    }
}

@Composable
fun SongScreen(songId: String, onBack: () -> Unit, onRetry: () -> Unit, onCreateAnother: (String) -> Unit) {
    val vm = appViewModel(key = "song-$songId") { SongViewModel(it, songId) }
    val c = NapevTheme.colors
    val context = LocalContext.current
    val songs by vm.songs.collectAsState()
    val catalog by vm.catalog.collectAsState()
    val player by vm.player.collectAsState()
    val song = songs?.firstOrNull { it.id == songId } ?: appContainer().songs.cached(songId)

    val from = parseHex(song?.colorFrom, Color(0xFFFF5F6D))
    val to = parseHex(song?.colorTo, Color(0xFFFFC371))
    val background = c.background
    val backdrop = rememberLayerBackdrop {
        drawRect(background)
        drawContent()
    }

    Box(Modifier.fillMaxSize().background(background)) {
        Column(
            Modifier
                .fillMaxSize()
                .layerBackdrop(backdrop)
                .background(Brush.verticalGradient(listOf(from.copy(alpha = 0.55f), to.copy(alpha = 0.18f), background), endY = 1600f))
                .verticalScroll(rememberScrollState())
                .statusBarsPadding()
                .navigationBarsPadding()
                .padding(horizontal = 20.dp),
        ) {
            Spacer(Modifier.height(72.dp))
            if (song == null) {
                EmptyState("Песня не найдена", vm.message ?: "Возможно, она была удалена.")
                return@Column
            }
            val occasion = catalog.occasion(song.occasion)
            val isCurrent = player.song?.id == song.id
            val playing = isCurrent && player.isPlaying

            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                Vinyl(song.colorFrom, song.colorTo, occasion?.emoji ?: "🎵", size = 280.dp, spinning = playing)
            }
            Spacer(Modifier.height(28.dp))
            Text(song.title, style = NapevTheme.type.title1, color = c.ink, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth())
            Spacer(Modifier.height(6.dp))
            val meta = listOfNotNull(occasion?.title, catalog.genre(song.genre)?.title, catalog.voice(song.voice)?.title?.let { "$it голос" })
            Text(meta.joinToString(" · "), style = NapevTheme.type.subhead, color = c.inkSecondary, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth())
            Spacer(Modifier.height(24.dp))

            when (song.status) {
                SongStatus.ready -> PlayerControls(song, vm, isCurrent, playing)
                SongStatus.failed -> Section {
                    Text(song.error ?: "Не получилось создать песню. Попытка вернулась на баланс.", style = NapevTheme.type.body, color = c.ink)
                    Spacer(Modifier.height(12.dp))
                    PrimaryButton("Попробовать снова", onClick = onRetry, modifier = Modifier.fillMaxWidth())
                }
                else -> Section {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CircularProgressIndicator(Modifier.size(20.dp), color = c.accent, strokeWidth = 2.dp)
                        Spacer(Modifier.width(12.dp))
                        Text("Песня ещё создаётся — обычно пару минут", style = NapevTheme.type.body, color = c.ink)
                    }
                }
            }

            vm.message?.let {
                Text(it, style = NapevTheme.type.footnote, color = c.danger, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth().padding(top = 12.dp))
            }

            if (song.status == SongStatus.ready) {
                Spacer(Modifier.height(16.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    PrimaryButton(
                        text = if (vm.sharing) "Готовим…" else "Отправить",
                        icon = Icons.Rounded.IosShare,
                        loading = vm.sharing,
                        onClick = { vm.share(context, song) },
                        modifier = Modifier.weight(1f),
                    )
                    SecondaryButton(
                        text = if (song.isFavorite) "В избранном" else "В избранное",
                        icon = if (song.isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                        onClick = { vm.favorite(song) },
                        modifier = Modifier.weight(1f),
                    )
                }
            }

            Spacer(Modifier.height(16.dp))
            SecondaryButton("Создать ещё одну", onClick = { onCreateAnother(song.occasion) }, modifier = Modifier.fillMaxWidth())
            Spacer(Modifier.height(32.dp))
        }

        // Functional layer: a glass back button floating over the cover colors.
        GlassCircleButton(
            backdrop = backdrop,
            icon = Icons.AutoMirrored.Rounded.ArrowBack,
            contentDescription = "Назад",
            onClick = onBack,
            size = 48.dp,
            modifier = Modifier.statusBarsPadding().padding(start = 16.dp, top = 8.dp),
        )
    }
}

@Composable
private fun PlayerControls(song: Song, vm: SongViewModel, isCurrent: Boolean, playing: Boolean) {
    val c = NapevTheme.colors
    val player by vm.player.collectAsState()
    val duration = if (isCurrent && player.durationMs > 0) player.durationMs else song.durationSec * 1000L
    val position = if (isCurrent) player.positionMs else 0L
    var dragging by remember { mutableStateOf<Float?>(null) }
    var dragValue by remember { mutableFloatStateOf(0f) }

    Section {
        Slider(
            value = dragging ?: if (duration > 0) (position.toFloat() / duration).coerceIn(0f, 1f) else 0f,
            onValueChange = {
                dragging = it
                dragValue = it
            },
            onValueChangeFinished = {
                if (isCurrent) vm.seek(dragValue)
                dragging = null
            },
            colors = SliderDefaults.colors(thumbColor = c.accent, activeTrackColor = c.accent, inactiveTrackColor = c.surfaceSunken),
            modifier = Modifier.semantics { contentDescription = "Перемотка" },
        )
        Row(Modifier.fillMaxWidth()) {
            Text(formatTime(dragging?.let { (it * duration).toLong() } ?: position), style = NapevTheme.type.caption, color = c.inkSecondary)
            Spacer(Modifier.weight(1f))
            Text(formatTime(duration), style = NapevTheme.type.caption, color = c.inkSecondary)
        }
        Spacer(Modifier.height(8.dp))
        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
            Box(
                Modifier
                    .size(76.dp)
                    .clip(CircleShape)
                    .background(c.accent)
                    .pressable(onClick = { vm.toggle(song) }, haptic = true)
                    .semantics {
                        contentDescription = if (playing) "Пауза" else "Слушать"
                        stateDescription = if (playing) "Играет" else "На паузе"
                    },
                contentAlignment = Alignment.Center,
            ) {
                if (isCurrent && player.isBuffering) {
                    CircularProgressIndicator(Modifier.size(28.dp), color = c.onAccent, strokeWidth = 2.5.dp)
                } else {
                    Icon(if (playing) Icons.Rounded.Pause else Icons.Rounded.PlayArrow, contentDescription = null, tint = c.onAccent, modifier = Modifier.size(40.dp))
                }
            }
        }
        player.error?.takeIf { isCurrent }?.let {
            Text(it, style = NapevTheme.type.footnote, color = c.danger, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth().padding(top = 8.dp))
        }
    }
}
