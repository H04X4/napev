package ru.napev.app.core.designsystem.glass

import android.os.Build
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.kyant.backdrop.Backdrop
import com.kyant.backdrop.drawBackdrop
import com.kyant.backdrop.effects.blur
import com.kyant.backdrop.effects.lens
import com.kyant.backdrop.effects.vibrancy
import ru.napev.app.core.designsystem.theme.NapevColors
import ru.napev.app.core.designsystem.theme.NapevTheme
import kotlin.math.abs
import kotlin.math.roundToInt

/*
 * Liquid Glass lives only in the functional layer — the tab bar, the create button and the
 * mini player that float over content. Content itself uses opaque cards.
 *
 * Real backdrop blur needs Android 12+. Older devices get a near-opaque fill instead of a
 * fake, unreadable translucency.
 */

private val blurSupported = Build.VERSION.SDK_INT >= Build.VERSION_CODES.S

private fun NapevColors.glassFill(): Color =
    if (blurSupported) glassTint else surface.copy(alpha = 0.96f)

/** The glass material itself: vibrancy, blur, lens refraction and a rim of light. */
fun Modifier.liquidGlass(
    backdrop: Backdrop,
    colors: NapevColors,
    shape: RoundedCornerShape,
    blurRadius: Dp = 14.dp,
    lensHeight: Dp = 22.dp,
    lensAmount: Dp = 44.dp,
    tint: Color = colors.glassFill(),
): Modifier = this.drawBackdrop(
    backdrop = backdrop,
    shape = { shape },
    effects = {
        vibrancy()
        blur(blurRadius.toPx())
        lens(lensHeight.toPx(), lensAmount.toPx())
    },
    onDrawSurface = {
        drawRect(tint)
        // Light catches the upper edge; this is what reads as thickness.
        drawRect(
            brush = Brush.verticalGradient(
                colors = listOf(colors.glassRim, Color.Transparent),
                endY = size.height * 0.55f,
            ),
        )
    },
)

data class GlassTab(val label: String, val icon: ImageVector, val selectedIcon: ImageVector)

/**
 * Floating tab bar. The selection is a drop of lighter glass that flows to the chosen tab:
 * it stretches in the direction of travel and settles with a soft spring. You can also
 * slide a finger along the bar to scrub between tabs.
 */
@Composable
fun LiquidGlassTabBar(
    backdrop: Backdrop,
    tabs: List<GlassTab>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = NapevTheme.colors
    val haptics = LocalHapticFeedback.current
    val reduceMotion = NapevTheme.reduceMotion
    val shape = RoundedCornerShape(percent = 50)

    val position = remember { Animatable(selectedIndex.toFloat()) }
    LaunchedEffect(selectedIndex) {
        if (reduceMotion) position.snapTo(selectedIndex.toFloat())
        else position.animateTo(selectedIndex.toFloat(), spring(dampingRatio = 0.72f, stiffness = 420f))
    }
    val stretch = (abs(position.velocity) / 12f).coerceIn(0f, 0.35f)

    BoxWithConstraints(
        modifier
            .height(64.dp)
            .liquidGlass(backdrop, c, shape)
            .pointerInput(tabs.size) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    fun indexAt(x: Float) = ((x / size.width) * tabs.size).toInt().coerceIn(0, tabs.lastIndex)
                    var last = indexAt(down.position.x)
                    while (true) {
                        val event = awaitPointerEvent()
                        val change = event.changes.firstOrNull() ?: break
                        val next = indexAt(change.position.x)
                        if (next != last) {
                            last = next
                            haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            onSelect(next)
                        }
                        if (!change.pressed) break
                    }
                }
            }
            .padding(4.dp),
    ) {
        val density = LocalDensity.current
        val slot = maxWidth / tabs.size
        // The drop.
        Box(
            Modifier
                .offset { IntOffset((with(density) { slot.toPx() } * position.value).roundToInt(), 0) }
                .width(slot)
                .fillMaxHeight()
                .graphicsLayer {
                    scaleX = 1f + stretch
                    scaleY = 1f - stretch * 0.35f
                }
                .drop(c),
        )
        Row(Modifier.fillMaxWidth().fillMaxHeight()) {
            tabs.forEachIndexed { index, tab ->
                TabItem(
                    tab = tab,
                    selected = index == selectedIndex,
                    onClick = {
                        if (index != selectedIndex) haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                        onSelect(index)
                    },
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

/** The selection drop: a lighter lens of glass with its own highlight. */
private fun Modifier.drop(c: NapevColors): Modifier = drawBehind {
    val radius = CornerRadius(size.height / 2, size.height / 2)
    drawRoundRect(color = if (c.isDark) Color.White.copy(alpha = 0.14f) else Color.White.copy(alpha = 0.62f), cornerRadius = radius)
    drawRoundRect(
        brush = Brush.verticalGradient(listOf(Color.White.copy(alpha = 0.4f), Color.Transparent), endY = size.height * 0.5f),
        topLeft = Offset.Zero,
        size = Size(size.width, size.height),
        cornerRadius = radius,
        alpha = if (c.isDark) 0.35f else 0.6f,
    )
}

@Composable
private fun TabItem(tab: GlassTab, selected: Boolean, onClick: () -> Unit, modifier: Modifier) {
    val c = NapevTheme.colors
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.88f else 1f, spring(dampingRatio = 0.5f, stiffness = 650f), label = "tab-press")
    val tint = if (selected) c.accentText else c.ink.copy(alpha = 0.72f)
    Column(
        modifier
            .fillMaxHeight()
            .clip(RoundedCornerShape(percent = 50))
            .selectable(selected = selected, onClick = onClick, role = Role.Tab, interactionSource = interaction, indication = null)
            .graphicsLayer { scaleX = scale; scaleY = scale },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(if (selected) tab.selectedIcon else tab.icon, contentDescription = null, tint = tint, modifier = Modifier.size(24.dp))
        Spacer(Modifier.height(2.dp))
        Text(
            tab.label,
            style = NapevTheme.type.caption.copy(fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium),
            color = tint,
            maxLines = 1,
        )
    }
}

/**
 * Round glass button. [prominent] tints the glass with the accent — reserved for the
 * single primary action on screen ("create a song").
 */
@Composable
fun GlassCircleButton(
    backdrop: Backdrop,
    icon: ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    size: Dp = 64.dp,
    prominent: Boolean = false,
) {
    val c = NapevTheme.colors
    val haptics = LocalHapticFeedback.current
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.9f else 1f, spring(dampingRatio = 0.45f, stiffness = 600f), label = "glass-press")
    val tint = if (prominent) c.accent.copy(alpha = if (blurSupported) 0.82f else 1f) else c.glassFill()
    Box(
        modifier
            .size(size)
            .graphicsLayer { scaleX = scale; scaleY = scale }
            .liquidGlass(backdrop, c, RoundedCornerShape(percent = 50), lensHeight = 14.dp, lensAmount = 28.dp, tint = tint)
            .selectable(selected = false, onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                onClick()
            }, role = Role.Button, interactionSource = interaction, indication = null)
            .semantics { this.contentDescription = contentDescription },
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = null, tint = if (prominent) c.onAccent else c.ink, modifier = Modifier.size(size * 0.42f))
    }
}

/** Glass capsule that hosts arbitrary content, e.g. the mini player. */
@Composable
fun GlassCapsule(backdrop: Backdrop, modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    val c = NapevTheme.colors
    Box(
        modifier
            .height(60.dp)
            .liquidGlass(backdrop, c, RoundedCornerShape(percent = 50), lensHeight = 16.dp, lensAmount = 32.dp)
            .clip(RoundedCornerShape(percent = 50)),
        contentAlignment = Alignment.CenterStart,
    ) { content() }
}
