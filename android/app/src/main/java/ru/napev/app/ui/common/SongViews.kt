package ru.napev.app.ui.common

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.GraphicEq
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import ru.napev.app.core.designsystem.components.StatusPill
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.components.pressable
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.designsystem.theme.parseHex
import ru.napev.app.core.util.formatTime
import ru.napev.app.domain.Catalog
import ru.napev.app.domain.CatalogItem
import ru.napev.app.domain.Song
import ru.napev.app.domain.SongStatus

@Composable
fun SongRow(song: Song, catalog: Catalog, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val c = NapevTheme.colors
    val occasion = catalog.occasion(song.occasion)
    Row(
        modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(18.dp))
            .pressable(onClick)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Vinyl(song.colorFrom, song.colorTo, occasion?.emoji ?: "🎵", size = 56.dp, spinning = false)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(song.title.ifBlank { song.recipientName }, style = NapevTheme.type.headline, color = c.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Spacer(Modifier.height(2.dp))
            val details = listOfNotNull(occasion?.title, catalog.genre(song.genre)?.title, song.durationSec.takeIf { it > 0 }?.let { formatTime(it * 1000L) })
            Text(details.joinToString(" · "), style = NapevTheme.type.footnote, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            when {
                song.isWorking -> {
                    Spacer(Modifier.height(6.dp))
                    StatusPill(statusText(song.status), c.warning, Icons.Rounded.GraphicEq)
                }
                song.status == SongStatus.failed -> {
                    Spacer(Modifier.height(6.dp))
                    StatusPill("Не получилось", c.danger, Icons.Rounded.ErrorOutline)
                }
            }
        }
        if (song.isFavorite) {
            Icon(Icons.Rounded.Favorite, contentDescription = "В избранном", tint = c.accent, modifier = Modifier.size(20.dp))
        }
    }
}

fun statusText(status: SongStatus) = when (status) {
    SongStatus.queued -> "В очереди"
    SongStatus.writing_lyrics -> "Пишем текст"
    SongStatus.composing -> "Сочиняем музыку"
    SongStatus.ready -> "Готово"
    SongStatus.failed -> "Не получилось"
}

/** Occasion tile with its own gradient: the colorful part of the content layer. */
@Composable
fun OccasionCard(item: CatalogItem, onClick: () -> Unit, modifier: Modifier = Modifier, compact: Boolean = false) {
    val from = parseHex(item.colorFrom)
    val to = parseHex(item.colorTo)
    Box(
        modifier
            .clip(RoundedCornerShape(22.dp))
            .background(Brush.linearGradient(listOf(from, to)))
            // A scrim under the text keeps white type readable on the lightest gradients.
            .background(Brush.verticalGradient(0.35f to Color.Transparent, 1f to Color.Black.copy(alpha = 0.38f)))
            .pressable(onClick)
            .padding(14.dp),
    ) {
        Column(verticalArrangement = Arrangement.SpaceBetween, modifier = Modifier.fillMaxWidth()) {
            Text(item.emoji, style = if (compact) NapevTheme.type.title3 else NapevTheme.type.largeTitle)
            Spacer(Modifier.height(if (compact) 12.dp else 22.dp))
            Text(item.title, style = NapevTheme.type.headline, color = Color.White, maxLines = 2)
            if (!compact && item.subtitle.isNotBlank()) {
                Text(item.subtitle, style = NapevTheme.type.footnote, color = Color.White.copy(alpha = 0.92f), maxLines = 2)
            }
        }
    }
}
