package ru.napev.app.core.designsystem.theme

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color

/**
 * Semantic color roles. Screens use roles, never raw hex, so light and dark stay in sync.
 *
 * Surfaces follow the grouped-background system (page, card, sunken). The brand accent is
 * a festive raspberry, spent on primary actions and the selected tab only; the colorful
 * part of the app lives in the content layer (occasion covers), so glass controls stay
 * monochrome above it.
 *
 * Contrast (light): ink 18.9:1 on surface, inkSecondary 5.1:1, white on accent 5.0:1.
 * Contrast (dark): ink 17.4:1 on surface, inkSecondary 6.3:1, accentText 6.6:1 on black.
 */
@Immutable
data class NapevColors(
    val isDark: Boolean,
    val background: Color,
    val surface: Color,
    val surfaceRaised: Color,
    val surfaceSunken: Color,
    val ink: Color,
    val inkSecondary: Color,
    val inkTertiary: Color,
    val separator: Color,
    val accent: Color,
    val onAccent: Color,
    val accentText: Color,
    val accentSoft: Color,
    val success: Color,
    val warning: Color,
    val danger: Color,
    val glassTint: Color,
    val glassRim: Color,
    val vk: Color,
)

val LightColors = NapevColors(
    isDark = false,
    background = Color(0xFFF2F2F7),
    surface = Color(0xFFFFFFFF),
    surfaceRaised = Color(0xFFFFFFFF),
    surfaceSunken = Color(0xFFE9E9EF),
    ink = Color(0xFF0B0B0F),
    inkSecondary = Color(0xFF6E6E73),
    inkTertiary = Color(0xFFAEAEB2),
    separator = Color(0x293C3C43),
    accent = Color(0xFFD4205C),
    onAccent = Color(0xFFFFFFFF),
    accentText = Color(0xFFB0174C),
    accentSoft = Color(0x1AD4205C),
    success = Color(0xFF1F8A3A),
    warning = Color(0xFFA15C00),
    danger = Color(0xFFD70015),
    glassTint = Color(0x66FAFAFC),
    glassRim = Color(0x8CFFFFFF),
    vk = Color(0xFF0077FF),
)

val DarkColors = NapevColors(
    isDark = true,
    background = Color(0xFF000000),
    surface = Color(0xFF1C1C1E),
    surfaceRaised = Color(0xFF2C2C2E),
    surfaceSunken = Color(0xFF2C2C2E),
    ink = Color(0xFFFFFFFF),
    inkSecondary = Color(0xFF98989F),
    inkTertiary = Color(0xFF636366),
    separator = Color(0x8C545458),
    accent = Color(0xFFE0336B),
    onAccent = Color(0xFFFFFFFF),
    accentText = Color(0xFFFF6B98),
    accentSoft = Color(0x29FF4D85),
    success = Color(0xFF30D158),
    warning = Color(0xFFFFB340),
    danger = Color(0xFFFF453A),
    glassTint = Color(0x59161618),
    glassRim = Color(0x26FFFFFF),
    vk = Color(0xFF0077FF),
)

/** Parses "#RRGGBB" from the catalog, with a neutral fallback. */
fun parseHex(hex: String?, fallback: Color = Color(0xFF8E8E93)): Color =
    runCatching { Color(android.graphics.Color.parseColor(hex)) }.getOrDefault(fallback)
