package ru.napev.app.ui.create

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.TextAction
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.designsystem.theme.parseHex
import ru.napev.app.di.AppContainer
import ru.napev.app.di.appViewModel
import ru.napev.app.domain.Song
import ru.napev.app.domain.SongStatus
import ru.napev.app.notifications.NotificationSync
import ru.napev.app.notifications.rememberNotificationPermission
import kotlin.math.cos
import kotlin.math.sin
import kotlin.random.Random

class GeneratingViewModel(private val app: AppContainer, private val songId: String) : ViewModel() {
    var song by mutableStateOf(app.songs.cached(songId))
        private set

    init {
        viewModelScope.launch {
            while (isActive) {
                app.songs.song(songId).onSuccess { song = it }
                if (song?.isWorking == false) {
                    app.billing.refresh()
                    break
                }
                delay(3_000)
            }
        }
    }
}

private val stages = listOf(
    SongStatus.writing_lyrics to "Пишем текст",
    SongStatus.composing to "Сочиняем музыку",
    SongStatus.ready to "Сводим трек",
)

@Composable
fun GeneratingScreen(songId: String, onClose: () -> Unit, onReady: () -> Unit, onRetry: () -> Unit) {
    val vm = appViewModel(key = "gen-$songId") { GeneratingViewModel(it, songId) }
    val c = NapevTheme.colors
    val song = vm.song
    val haptics = LocalHapticFeedback.current
    val failed = song?.status == SongStatus.failed
    val ready = song?.status == SongStatus.ready
    val context = LocalContext.current
    val permission = rememberNotificationPermission()

    LaunchedEffect(songId) {
        NotificationSync.burst(context.applicationContext, NotificationSync.waitSong(songId))
        // The moment people most want to hear back: ask for notifications once.
        if (permission.canAskAutomatically) permission.request()
    }

    LaunchedEffect(ready) {
        if (ready) {
            haptics.performHapticFeedback(HapticFeedbackType.LongPress)
            delay(1_600)
            onReady()
        }
    }

    val glow = parseHex(song?.colorFrom, Color(0xFFFF5F6D))
    Box(
        Modifier
            .fillMaxSize()
            .background(c.background)
            .background(Brush.radialGradient(listOf(glow.copy(alpha = if (c.isDark) 0.35f else 0.25f), Color.Transparent), radius = 1200f)),
    ) {
        if (ready) Confetti(Modifier.fillMaxSize())

        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().padding(horizontal = 24.dp)) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                IconButton(onClick = onClose) { Icon(Icons.Rounded.Close, contentDescription = "Закрыть", tint = c.inkSecondary) }
            }
            Spacer(Modifier.weight(0.6f))
            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                Vinyl(song?.colorFrom ?: "#FF5F6D", song?.colorTo ?: "#FFC371", if (failed) "😔" else "🎵", size = 240.dp, spinning = !failed)
            }
            Spacer(Modifier.height(36.dp))

            AnimatedContent(
                targetState = when {
                    ready -> "Песня готова!"
                    failed -> "Не получилось"
                    else -> "Создаём песню"
                },
                transitionSpec = { fadeIn(tween(300)) togetherWith fadeOut(tween(200)) },
                label = "title",
                modifier = Modifier.fillMaxWidth(),
            ) { title ->
                Text(title, style = NapevTheme.type.largeTitle, color = c.ink, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth())
            }
            Spacer(Modifier.height(10.dp))
            Text(
                when {
                    failed -> song?.error ?: "Попробуйте ещё раз — попытка вернулась на баланс."
                    ready -> song?.title.orEmpty()
                    else -> if (permission.granted) {
                        "Обычно это занимает пару минут. Можно закрыть приложение — пришлём уведомление, когда песня будет готова."
                    } else {
                        "Обычно это занимает пару минут. Можно закрыть экран — песня появится в разделе «Песни»."
                    }
                },
                style = NapevTheme.type.body,
                color = c.inkSecondary,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite },
            )
            Spacer(Modifier.height(28.dp))

            if (!failed) {
                Column(Modifier.fillMaxWidth().padding(horizontal = 24.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                    stages.forEach { (stage, label) -> StageRow(label, stageState(song, stage)) }
                }
            }
            Spacer(Modifier.weight(1f))
            if (failed) {
                PrimaryButton("Попробовать снова", onClick = onRetry, modifier = Modifier.fillMaxWidth())
                TextAction("Закрыть", onClick = onClose, modifier = Modifier.fillMaxWidth())
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

private enum class StageState { Waiting, Active, Done }

private fun stageState(song: Song?, stage: SongStatus): StageState {
    val order = listOf(SongStatus.queued, SongStatus.writing_lyrics, SongStatus.composing, SongStatus.ready)
    val current = order.indexOf(song?.status ?: SongStatus.queued).coerceAtLeast(0)
    val target = order.indexOf(stage)
    return when {
        song?.status == SongStatus.ready -> StageState.Done
        current > target -> StageState.Done
        current == target || (stage == SongStatus.writing_lyrics && current == 0) -> StageState.Active
        else -> StageState.Waiting
    }
}

@Composable
private fun StageRow(label: String, state: StageState) {
    val c = NapevTheme.colors
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.size(26.dp), contentAlignment = Alignment.Center) {
            when (state) {
                StageState.Done -> Box(Modifier.size(24.dp).clip(CircleShape).background(c.success), contentAlignment = Alignment.Center) {
                    Icon(Icons.Rounded.Check, contentDescription = null, tint = Color.White, modifier = Modifier.size(16.dp))
                }
                StageState.Active -> CircularProgressIndicator(Modifier.size(20.dp), color = c.accent, strokeWidth = 2.5.dp)
                StageState.Waiting -> Box(Modifier.size(10.dp).clip(CircleShape).background(c.inkTertiary.copy(alpha = 0.5f)))
            }
        }
        Spacer(Modifier.width(14.dp))
        Text(
            label,
            style = NapevTheme.type.headline,
            color = if (state == StageState.Waiting) c.inkTertiary else c.ink,
        )
    }
}

/** One celebratory burst when the song is ready; skipped with reduced motion. */
@Composable
private fun Confetti(modifier: Modifier) {
    if (NapevTheme.reduceMotion) return
    val progress = remember { Animatable(0f) }
    LaunchedEffect(Unit) { progress.animateTo(1f, tween(1600)) }
    val pieces = remember {
        val palette = listOf(0xFFFF5F6D, 0xFFFFC371, 0xFF7B61FF, 0xFF00C6FB, 0xFF43E97B, 0xFFFA71CD)
        List(90) {
            Triple(Random.nextFloat() * 360f, 0.4f + Random.nextFloat() * 0.6f, Color(palette[it % palette.size]))
        }
    }
    Canvas(modifier) {
        val t = progress.value
        val origin = Offset(size.width / 2, size.height * 0.34f)
        pieces.forEachIndexed { i, (angle, speed, color) ->
            val rad = Math.toRadians(angle.toDouble())
            val distance = size.minDimension * 0.75f * speed * t
            val gravity = size.height * 0.35f * t * t
            val x = origin.x + (cos(rad) * distance).toFloat()
            val y = origin.y + (sin(rad) * distance).toFloat() + gravity
            val s = 7f + (i % 4) * 2f
            drawRect(color.copy(alpha = 1f - t * 0.8f), topLeft = Offset(x, y), size = androidx.compose.ui.geometry.Size(s, s * 0.6f))
        }
    }
}
