package ru.napev.app.ui.navigation

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AccountCircle
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.LibraryMusic
import androidx.compose.material.icons.rounded.AccountCircle
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Home
import androidx.compose.material.icons.rounded.LibraryMusic
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.kyant.backdrop.backdrops.layerBackdrop
import com.kyant.backdrop.backdrops.rememberLayerBackdrop
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.components.pressable
import ru.napev.app.core.designsystem.glass.GlassCapsule
import ru.napev.app.core.designsystem.glass.GlassCircleButton
import ru.napev.app.core.designsystem.glass.GlassTab
import ru.napev.app.core.designsystem.glass.LiquidGlassTabBar
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.di.appContainer
import ru.napev.app.ui.home.HomeScreen
import ru.napev.app.ui.library.LibraryScreen
import ru.napev.app.ui.profile.ProfileScreen

/** Space screens leave at the bottom so content can scroll under the floating glass. */
val LocalBottomInset = compositionLocalOf { 96.dp }

private val Tabs = listOf(
    GlassTab("Главная", Icons.Outlined.Home, Icons.Rounded.Home),
    GlassTab("Песни", Icons.Outlined.LibraryMusic, Icons.Rounded.LibraryMusic),
    GlassTab("Профиль", Icons.Outlined.AccountCircle, Icons.Rounded.AccountCircle),
)

@Composable
fun MainScreen(
    onCreate: (occasion: String) -> Unit,
    onOpenSong: (String) -> Unit,
    onSignIn: () -> Unit,
    onSignedOut: () -> Unit,
    onOpenNotifications: () -> Unit,
) {
    val c = NapevTheme.colors
    val container = appContainer()
    val playerState by container.player.state.collectAsState()
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val requestedTab by container.requestedTab.collectAsState()
    LaunchedEffect(requestedTab) {
        requestedTab?.let {
            tab = it
            container.requestedTab.value = null
        }
    }
    val tabStates = rememberSaveableStateHolder()

    val background = c.background
    // Everything drawn into this layer is what the glass refracts.
    val backdrop = rememberLayerBackdrop {
        drawRect(background)
        drawContent()
    }

    val navBar = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
    val bottomInset: Dp = navBar + 8.dp + 64.dp + 20.dp + if (playerState.song != null) 68.dp else 0.dp

    Box(Modifier.fillMaxSize().background(background)) {
        Box(Modifier.fillMaxSize().layerBackdrop(backdrop)) {
            CompositionLocalProvider(LocalBottomInset provides bottomInset) {
                tabStates.SaveableStateProvider(tab) {
                    when (tab) {
                        0 -> HomeScreen(
                            onCreate = onCreate,
                            onOpenSong = onOpenSong,
                            onOpenLibrary = { tab = 1 },
                            onOpenNotifications = onOpenNotifications,
                        )
                        1 -> LibraryScreen(onOpenSong = onOpenSong, onCreate = { onCreate("") }, onSignIn = onSignIn)
                        else -> ProfileScreen(
                            onSignIn = onSignIn,
                            onSignedOut = onSignedOut,
                            onOpenNotifications = onOpenNotifications,
                            onCreate = { onCreate("") },
                        )
                    }
                }
            }
        }

        // Scroll edge effect: content fades out under the status bar instead of colliding with the clock.
        val statusBar = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
        Box(
            Modifier
                .align(Alignment.TopCenter)
                .fillMaxWidth()
                .height(statusBar + 24.dp)
                .background(Brush.verticalGradient(0f to background, 0.55f to background.copy(alpha = 0.92f), 1f to background.copy(alpha = 0f))),
        )

        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(start = 16.dp, end = 16.dp, bottom = 8.dp),
        ) {
            AnimatedVisibility(
                visible = playerState.song != null,
                enter = slideInVertically { it } + fadeIn(),
                exit = slideOutVertically { it } + fadeOut(),
            ) {
                val song = playerState.song
                if (song != null) {
                    GlassCapsule(backdrop, Modifier.fillMaxWidth().padding(bottom = 8.dp).pressable({ onOpenSong(song.id) })) {
                        Row(Modifier.fillMaxWidth().padding(start = 8.dp, end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                            Vinyl(song.colorFrom, song.colorTo, "", size = 44.dp, spinning = playerState.isPlaying)
                            Spacer(Modifier.width(10.dp))
                            Column(Modifier.weight(1f)) {
                                Text(song.title, style = NapevTheme.type.subhead, color = c.ink, maxLines = 1)
                                Text("Напев", style = NapevTheme.type.caption, color = c.inkSecondary)
                            }
                            IconButton(onClick = { container.player.toggle(song) }) {
                                Icon(
                                    if (playerState.isPlaying) Icons.Rounded.Pause else Icons.Rounded.PlayArrow,
                                    contentDescription = if (playerState.isPlaying) "Пауза" else "Слушать",
                                    tint = c.ink,
                                    modifier = Modifier.size(28.dp),
                                )
                            }
                            IconButton(onClick = { container.player.close() }) {
                                Icon(Icons.Rounded.Close, contentDescription = "Закрыть плеер", tint = c.inkSecondary)
                            }
                        }
                    }
                }
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                LiquidGlassTabBar(
                    backdrop = backdrop,
                    tabs = Tabs,
                    selectedIndex = tab,
                    onSelect = { tab = it },
                    modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(10.dp))
                GlassCircleButton(
                    backdrop = backdrop,
                    icon = Icons.Rounded.Add,
                    contentDescription = "Создать песню",
                    onClick = { onCreate("") },
                    prominent = true,
                )
            }
        }
    }
}

@Composable
fun BottomSpacer() = Spacer(Modifier.height(LocalBottomInset.current))
