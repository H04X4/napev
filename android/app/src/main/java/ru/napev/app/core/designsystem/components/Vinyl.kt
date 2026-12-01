package ru.napev.app.core.designsystem.components

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.designsystem.theme.parseHex

/**
 * The signature element: every song is a vinyl record with a label printed in the colors
 * of its occasion. It spins while the song plays or is being "pressed".
 */
@Composable
fun Vinyl(
    colorFrom: String,
    colorTo: String,
    emoji: String,
    modifier: Modifier = Modifier,
    size: Dp = 200.dp,
    spinning: Boolean = false,
) {
    val from = parseHex(colorFrom, Color(0xFFFF5F6D))
    val to = parseHex(colorTo, Color(0xFFFFC371))
    val reduceMotion = NapevTheme.reduceMotion
    val rotation = if (spinning && !reduceMotion) {
        val transition = rememberInfiniteTransition(label = "vinyl")
        val angle by transition.animateFloat(
            initialValue = 0f,
            targetValue = 360f,
            animationSpec = infiniteRepeatable(tween(3600, easing = LinearEasing), RepeatMode.Restart),
            label = "vinyl-rotation",
        )
        angle
    } else {
        0f
    }

    Box(modifier.size(size).aspectRatio(1f).clearAndSetSemantics { }, contentAlignment = Alignment.Center) {
        Canvas(Modifier.matchParentSize()) {
            val r = this.size.minDimension / 2
            val c = center
            // Soft shadow under the record.
            drawCircle(Color.Black.copy(alpha = 0.22f), radius = r * 0.98f, center = c + Offset(0f, r * 0.04f))
            drawCircle(Color(0xFF141418), radius = r * 0.96f, center = c)
            // Grooves.
            val grooves = 14
            for (i in 0 until grooves) {
                val gr = r * (0.42f + 0.52f * i / grooves)
                drawCircle(Color.White.copy(alpha = if (i % 3 == 0) 0.07f else 0.035f), radius = gr, center = c, style = Stroke(width = r * 0.006f))
            }
            rotate(rotation, c) {
                // Moving light sheen that makes the spin readable.
                drawCircle(
                    brush = Brush.sweepGradient(
                        0f to Color.Transparent, 0.12f to Color.White.copy(alpha = 0.14f), 0.25f to Color.Transparent,
                        0.5f to Color.Transparent, 0.62f to Color.White.copy(alpha = 0.08f), 0.75f to Color.Transparent,
                        center = c,
                    ),
                    radius = r * 0.95f,
                    center = c,
                )
                // Label.
                drawCircle(Brush.linearGradient(listOf(from, to), start = c - Offset(r * 0.36f, r * 0.36f), end = c + Offset(r * 0.36f, r * 0.36f)), radius = r * 0.36f, center = c)
                drawCircle(Color.White.copy(alpha = 0.18f), radius = r * 0.30f, center = c, style = Stroke(width = r * 0.008f))
            }
            drawCircle(Color(0xFF141418), radius = r * 0.035f, center = c)
        }
        Text(
            text = emoji,
            fontSize = (size.value * 0.19f).sp,
            modifier = Modifier.graphicsLayer { rotationZ = rotation },
        )
    }
}
