package ru.napev.app.ui.navigation

import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import androidx.navigation.toRoute
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.data.local.SessionStore
import ru.napev.app.di.AppContainer
import ru.napev.app.di.appContainer
import ru.napev.app.notifications.Notifier
import ru.napev.app.notifications.NotificationSync
import ru.napev.app.ui.auth.AuthScreen
import ru.napev.app.ui.create.CreateSongScreen
import ru.napev.app.ui.create.GeneratingScreen
import ru.napev.app.ui.notifications.NotificationsScreen
import ru.napev.app.ui.onboarding.OnboardingScreen
import ru.napev.app.ui.song.SongScreen

@Serializable data object OnboardingRoute
@Serializable data class AuthRoute(val afterSignIn: String = "main")
@Serializable data object MainRoute
@Serializable data class CreateRoute(val occasion: String = "", val retryOf: String = "")
@Serializable data class GeneratingRoute(val songId: String)
@Serializable data class SongRoute(val songId: String)
@Serializable data object NotificationsRoute

@Composable
fun NapevRoot(initialFlags: SessionStore.Flags) {
    val container = appContainer()
    val nav = rememberNavController()
    val scope = rememberCoroutineScope()
    val session by container.auth.session.collectAsState()

    // Chosen once: changing a NavHost's start destination would reset the back stack.
    val start: Any = remember {
        when {
            !initialFlags.onboardingDone -> OnboardingRoute
            container.auth.session.value == null && !initialFlags.guest -> AuthRoute()
            else -> MainRoute
        }
    }

    val context = LocalContext.current
    // A session can end outside the app's control (refresh rejected): drop the private data.
    LaunchedEffect(session?.user?.id) {
        if (session == null) {
            container.songs.clear()
            container.billing.clear()
            container.notifications.clear()
            NotificationSync.cancel(context.applicationContext)
        } else {
            NotificationSync.schedule(context.applicationContext)
            container.notifications.refresh()
            container.notifications.reportPermission(Notifier.canPost(context))
        }
    }

    // A tapped system notification opens what it is about.
    val pendingOpen by container.pendingNotificationOpen.collectAsState()
    LaunchedEffect(pendingOpen, session != null) {
        val open = pendingOpen ?: return@LaunchedEffect
        if (session == null) return@LaunchedEffect
        container.pendingNotificationOpen.value = null
        launch { container.notifications.markRead(open.id) }
        nav.openNotificationTarget(open.action, container)
    }

    NavHost(
        navController = nav,
        startDestination = start,
        modifier = Modifier.fillMaxSize().background(NapevTheme.colors.background),
        enterTransition = { slideIntoContainer(AnimatedContentTransitionScope.SlideDirection.Start, tween(320)) + fadeIn(tween(220)) },
        exitTransition = { fadeOut(tween(180)) },
        popEnterTransition = { fadeIn(tween(220)) },
        popExitTransition = { slideOutOfContainer(AnimatedContentTransitionScope.SlideDirection.End, tween(280)) + fadeOut(tween(200)) },
    ) {
        composable<OnboardingRoute> {
            OnboardingScreen(
                onFinished = { skipped ->
                    scope.launch { container.sessionStore.setOnboardingDone() }
                    container.analytics.track(if (skipped) "onboarding.skipped" else "onboarding.completed")
                    nav.navigate(if (session != null) MainRoute else AuthRoute()) { popUpTo(OnboardingRoute) { inclusive = true } }
                },
            )
        }
        composable<AuthRoute> { entry ->
            val route = entry.toRoute<AuthRoute>()
            AuthScreen(
                canContinueAsGuest = route.afterSignIn == "main",
                onSignedIn = {
                    if (route.afterSignIn == "main") nav.goMain() else nav.popBackStack()
                },
                onGuest = {
                    scope.launch { container.auth.continueAsGuest() }
                    nav.goMain()
                },
                onClose = if (route.afterSignIn == "main") null else ({ nav.popBackStack() }),
            )
        }
        composable<MainRoute> {
            MainScreen(
                onCreate = { occasion ->
                    if (container.auth.session.value == null) nav.navigate(AuthRoute(afterSignIn = "back"))
                    else nav.navigate(CreateRoute(occasion = occasion))
                },
                onOpenSong = { nav.navigate(SongRoute(it)) },
                onSignIn = { nav.navigate(AuthRoute(afterSignIn = "back")) },
                onSignedOut = { nav.navigate(AuthRoute()) { popUpTo(MainRoute) { inclusive = true } } },
                onOpenNotifications = { nav.navigate(NotificationsRoute) },
            )
        }
        composable<NotificationsRoute> {
            NotificationsScreen(
                onBack = { nav.popBackStack() },
                onOpen = { n -> nav.openNotificationTarget(n.action, container) },
            )
        }
        composable<CreateRoute> { entry ->
            val route = entry.toRoute<CreateRoute>()
            CreateSongScreen(
                initialOccasion = route.occasion,
                retryOf = route.retryOf,
                onClose = { nav.popBackStack() },
                onCreated = { songId -> nav.navigate(GeneratingRoute(songId)) { popUpTo<CreateRoute> { inclusive = true } } },
            )
        }
        composable<GeneratingRoute> { entry ->
            val route = entry.toRoute<GeneratingRoute>()
            GeneratingScreen(
                songId = route.songId,
                onClose = { nav.popBackStack() },
                onReady = { nav.navigate(SongRoute(route.songId)) { popUpTo<GeneratingRoute> { inclusive = true } } },
                onRetry = { nav.navigate(CreateRoute(retryOf = route.songId)) { popUpTo<GeneratingRoute> { inclusive = true } } },
            )
        }
        composable<SongRoute> { entry ->
            val route = entry.toRoute<SongRoute>()
            SongScreen(
                songId = route.songId,
                onBack = { nav.popBackStack() },
                onRetry = { nav.navigate(CreateRoute(retryOf = route.songId)) },
                onCreateAnother = { occasion -> nav.navigate(CreateRoute(occasion = occasion)) { popUpTo<SongRoute> { inclusive = true } } },
            )
        }
    }
}

/** Opens what a notification is about: a song, the song wizard, packages or the song list. */
private fun NavHostController.openNotificationTarget(action: String, container: AppContainer) {
    when {
        action.startsWith("song:") -> navigate(SongRoute(action.removePrefix("song:")))
        action == "create" -> navigate(CreateRoute())
        action == "paywall" -> {
            container.openTab(2)
            container.paywallRequested.value = true
            popBackStack(MainRoute, inclusive = false)
        }
        action == "library" -> {
            container.openTab(1)
            popBackStack(MainRoute, inclusive = false)
        }
        else -> popBackStack(MainRoute, inclusive = false)
    }
}

private fun NavHostController.goMain() = navigate(MainRoute) {
    popUpTo(graph.id) { inclusive = true }
    launchSingleTop = true
}
