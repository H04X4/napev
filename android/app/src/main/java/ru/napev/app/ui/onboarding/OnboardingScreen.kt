package ru.napev.app.ui.onboarding

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.TextAction
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.theme.NapevTheme

private data class Page(val title: String, val body: String, val glow: Color)

private val pages = listOf(
    Page(
        "Песня, которой\nещё не было",
        "Напев сочиняет личную песню к празднику: с именем, словами и музыкой — за пару минут.",
        Color(0xFFFF5F6D),
    ),
    Page(
        "Расскажите\nо человеке",
        "Имя, пара историй, общие шутки. Мы вплетём их в куплеты — и это будет песня только про него.",
        Color(0xFF7B61FF),
    ),
    Page(
        "Выберите,\nкак она звучит",
        "Поп, шансон, рок или колыбельная. Каждый день 2 песни — бесплатно.",
        Color(0xFF00C6FB),
    ),
)

@Composable
fun OnboardingScreen(onFinished: (skipped: Boolean) -> Unit) {
    val c = NapevTheme.colors
    val pager = rememberPagerState { pages.size }
    val scope = rememberCoroutineScope()
    val glow by animateColorAsState(pages[pager.currentPage].glow, tween(500), label = "glow")

    Box(
        Modifier
            .fillMaxSize()
            .background(c.background)
            .background(Brush.radialGradient(listOf(glow.copy(alpha = if (c.isDark) 0.35f else 0.22f), Color.Transparent), radius = 1100f)),
    ) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
            Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp), horizontalArrangement = Arrangement.End) {
                if (pager.currentPage < pages.lastIndex) {
                    TextAction("Пропустить", onClick = { onFinished(true) }, color = c.inkSecondary)
                } else {
                    Spacer(Modifier.height(44.dp))
                }
            }

            HorizontalPager(state = pager, modifier = Modifier.weight(1f)) { index ->
                Column(Modifier.fillMaxSize().padding(horizontal = 28.dp)) {
                    Box(Modifier.fillMaxWidth().weight(1f), contentAlignment = Alignment.Center) {
                        when (index) {
                            0 -> RecordArt()
                            1 -> StoryArt()
                            else -> SoundArt()
                        }
                    }
                    Text(pages[index].title, style = NapevTheme.type.largeTitle, color = c.ink)
                    Spacer(Modifier.height(12.dp))
                    Text(pages[index].body, style = NapevTheme.type.body, color = c.inkSecondary)
                    Spacer(Modifier.height(24.dp))
                }
            }

            Column(Modifier.padding(horizontal = 24.dp, vertical = 12.dp)) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
                    pages.indices.forEach { i ->
                        val selected = i == pager.currentPage
                        val width by animateDpAsState(if (selected) 22.dp else 8.dp, label = "dot")
                        Box(
                            Modifier
                                .padding(horizontal = 3.dp)
                                .height(8.dp)
                                .width(width)
                                .clip(RoundedCornerShape(50))
                                .background(if (selected) c.accent else c.inkTertiary.copy(alpha = 0.5f)),
                        )
                    }
                }
                Spacer(Modifier.height(20.dp))
                val last = pager.currentPage == pages.lastIndex
                PrimaryButton(
                    text = if (last) "Начать" else "Далее",
                    onClick = {
                        if (last) onFinished(false) else scope.launch { pager.animateScrollToPage(pager.currentPage + 1) }
                    },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}

@Composable
private fun RecordArt() {
    Box(Modifier.size(300.dp).clearAndSetSemantics { }, contentAlignment = Alignment.Center) {
        Vinyl("#FF5F6D", "#FFC371", "🎂", size = 230.dp, spinning = true)
        FloatingBadge("🎁", Modifier.align(Alignment.TopStart).offset(12.dp, 18.dp), delay = 0)
        FloatingBadge("🥂", Modifier.align(Alignment.BottomEnd).offset((-8).dp, (-16).dp), delay = 700)
        FloatingBadge("🎉", Modifier.align(Alignment.TopEnd).offset((-4).dp, 36.dp), delay = 1300)
    }
}

@Composable
private fun StoryArt() {
    val chips = listOf("Анна" to -18f, "любит горы" to 6f, "смеётся громче всех" to -4f, "30 лет" to 10f, "лучшая сестра" to -8f)
    Box(Modifier.size(320.dp).clearAndSetSemantics { }, contentAlignment = Alignment.Center) {
        Vinyl("#7B61FF", "#FF9ACD", "💌", size = 150.dp, spinning = true)
        chips.forEachIndexed { i, (text, tilt) ->
            val positions = listOf(
                Alignment.TopStart to (20.dp to 30.dp),
                Alignment.TopEnd to ((-10).dp to 10.dp),
                Alignment.CenterStart to ((-4).dp to 40.dp),
                Alignment.BottomEnd to ((-16).dp to (-50).dp),
                Alignment.BottomStart to (30.dp to (-10).dp),
            )
            val (align, offset) = positions[i]
            StoryChip(text, tilt, Modifier.align(align).offset(offset.first, offset.second), delay = i * 350)
        }
    }
}

@Composable
private fun SoundArt() {
    val c = NapevTheme.colors
    val transition = rememberInfiniteTransition(label = "eq")
    val reduceMotion = NapevTheme.reduceMotion
    Box(Modifier.size(300.dp).clearAndSetSemantics { }, contentAlignment = Alignment.Center) {
        Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.height(170.dp)) {
            val colors = listOf(Color(0xFF00C6FB), Color(0xFF005BEA), Color(0xFF7B61FF), Color(0xFFFF5F6D), Color(0xFFFFC371), Color(0xFF43E97B), Color(0xFF00C6FB))
            colors.forEachIndexed { i, color ->
                val level by transition.animateFloat(
                    initialValue = 0.25f,
                    targetValue = 1f,
                    animationSpec = infiniteRepeatable(tween(520 + i * 90, easing = FastOutSlowInEasing), RepeatMode.Reverse),
                    label = "bar$i",
                )
                val h = if (reduceMotion) 0.4f + (i % 3) * 0.2f else level
                Box(
                    Modifier
                        .width(22.dp)
                        .height(170.dp * h)
                        .clip(RoundedCornerShape(11.dp))
                        .background(Brush.verticalGradient(listOf(color, color.copy(alpha = 0.55f)))),
                )
            }
        }
        FloatingBadge("🎸", Modifier.align(Alignment.TopStart).offset(8.dp, 8.dp), delay = 0)
        FloatingBadge("🎷", Modifier.align(Alignment.TopEnd).offset((-8).dp, 28.dp), delay = 500)
        FloatingBadge("🪗", Modifier.align(Alignment.BottomStart).offset(18.dp, 0.dp), delay = 900)
        FloatingBadge("🎤", Modifier.align(Alignment.BottomEnd).offset((-16).dp, (-6).dp), delay = 1400)
        Box(Modifier.align(Alignment.BottomCenter).offset(y = 20.dp).clip(RoundedCornerShape(50)).background(c.surface).padding(horizontal = 14.dp, vertical = 8.dp)) {
            Text("2 песни в день — бесплатно", style = NapevTheme.type.footnote, color = c.ink, textAlign = TextAlign.Center)
        }
    }
}

@Composable
private fun FloatingBadge(emoji: String, modifier: Modifier, delay: Int) {
    val c = NapevTheme.colors
    val y = floatOffset(delay)
    Box(
        modifier
            .graphicsLayer { translationY = y }
            .size(58.dp)
            .clip(RoundedCornerShape(20.dp))
            .background(c.surface),
        contentAlignment = Alignment.Center,
    ) { Text(emoji, style = NapevTheme.type.title1) }
}

@Composable
private fun BoxScope.StoryChip(text: String, tilt: Float, modifier: Modifier, delay: Int) {
    val c = NapevTheme.colors
    val y = floatOffset(delay)
    Box(
        modifier
            .graphicsLayer { translationY = y; rotationZ = tilt / 3 }
            .clip(RoundedCornerShape(50))
            .background(c.surface)
            .padding(horizontal = 14.dp, vertical = 9.dp),
    ) { Text(text, style = NapevTheme.type.subhead, color = c.ink) }
}

@Composable
private fun floatOffset(delay: Int): Float {
    if (NapevTheme.reduceMotion) return 0f
    val transition = rememberInfiniteTransition(label = "float")
    val value by transition.animateFloat(
        initialValue = -10f,
        targetValue = 10f,
        animationSpec = infiniteRepeatable(tween(1800, delayMillis = delay % 600, easing = FastOutSlowInEasing), RepeatMode.Reverse),
        label = "float-y",
    )
    return value
}
