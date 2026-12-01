package ru.napev.app.core.designsystem.theme

import android.provider.Settings
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.platform.LocalContext

private val LocalColors = staticCompositionLocalOf { LightColors }
private val LocalReduceMotion = staticCompositionLocalOf { false }

object NapevTheme {
    val colors: NapevColors
        @Composable @ReadOnlyComposable get() = LocalColors.current
    val type: NapevTypography
        @Composable @ReadOnlyComposable get() = Typography

    /** True when the person turned animations off in system settings. */
    val reduceMotion: Boolean
        @Composable @ReadOnlyComposable get() = LocalReduceMotion.current
}

@Composable
fun NapevTheme(darkTheme: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val colors = if (darkTheme) DarkColors else LightColors
    val context = LocalContext.current
    val reduceMotion = remember {
        Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f
    }

    // Material components (sheets, sliders, dialogs) pick up the same roles.
    val material = if (darkTheme) {
        darkColorScheme(
            primary = colors.accent, onPrimary = colors.onAccent, background = colors.background,
            surface = colors.surface, onSurface = colors.ink, onBackground = colors.ink,
            surfaceVariant = colors.surfaceSunken, onSurfaceVariant = colors.inkSecondary,
            surfaceContainerLow = colors.surface, surfaceContainer = colors.surface, surfaceContainerHigh = colors.surfaceRaised,
            outline = colors.separator, error = colors.danger,
        )
    } else {
        lightColorScheme(
            primary = colors.accent, onPrimary = colors.onAccent, background = colors.background,
            surface = colors.surface, onSurface = colors.ink, onBackground = colors.ink,
            surfaceVariant = colors.surfaceSunken, onSurfaceVariant = colors.inkSecondary,
            surfaceContainerLow = colors.surface, surfaceContainer = colors.surface, surfaceContainerHigh = colors.surface,
            outline = colors.separator, error = colors.danger,
        )
    }

    CompositionLocalProvider(LocalColors provides colors, LocalReduceMotion provides reduceMotion) {
        MaterialTheme(colorScheme = material, content = content)
    }
}
