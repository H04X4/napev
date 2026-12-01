package ru.napev.app.ui.auth

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withLink
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.launch
import ru.napev.app.BuildConfig
import ru.napev.app.R
import ru.napev.app.auth.SocialResult
import ru.napev.app.auth.SocialSignIn
import ru.napev.app.auth.rememberYandexSignIn
import ru.napev.app.core.designsystem.components.TextAction
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.components.pressable
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.di.AppContainer
import ru.napev.app.di.appViewModel

class AuthViewModel(private val app: AppContainer) : ViewModel() {
    var busy by mutableStateOf<String?>(null)
        private set
    var error by mutableStateOf<String?>(null)
        private set

    init {
        app.analytics.track("auth.viewed")
    }

    fun onSocialResult(provider: String, result: SocialResult, onSignedIn: () -> Unit) {
        when (result) {
            is SocialResult.Token -> viewModelScope.launch {
                busy = provider
                error = null
                val outcome = if (provider == "vk") app.auth.signInWithVk(result.value) else app.auth.signInWithYandex(result.value)
                busy = null
                outcome.onSuccess { onSignedIn() }.onFailure { error = it.message }
            }
            SocialResult.Cancelled -> busy = null
            is SocialResult.Error -> {
                busy = null
                error = result.message
            }
        }
    }

    fun startVk(onSignedIn: () -> Unit) = viewModelScope.launch {
        busy = "vk"
        error = null
        SocialSignIn.signInWithVk { onSocialResult("vk", it, onSignedIn) }
    }
}

@Composable
fun AuthScreen(
    canContinueAsGuest: Boolean,
    onSignedIn: () -> Unit,
    onGuest: () -> Unit,
    onClose: (() -> Unit)?,
) {
    val vm = appViewModel { AuthViewModel(it) }
    val c = NapevTheme.colors
    val startYandex = rememberYandexSignIn { vm.onSocialResult("yandex", it, onSignedIn) }

    Box(
        Modifier
            .fillMaxSize()
            .background(c.background)
            .background(Brush.verticalGradient(listOf(Color(0x33FF5F6D), Color.Transparent), endY = 1400f)),
    ) {
        Column(
            Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 24.dp),
        ) {
            Row(Modifier.fillMaxWidth().height(48.dp), horizontalArrangement = Arrangement.End) {
                if (onClose != null) {
                    IconButton(onClick = onClose) { Icon(Icons.Rounded.Close, contentDescription = "Закрыть", tint = c.inkSecondary) }
                }
            }
            Box(Modifier.fillMaxWidth().height(250.dp).clearAndSetSemantics { }, contentAlignment = Alignment.Center) {
                Vinyl("#C471F5", "#FA71CD", "💍", size = 120.dp, modifier = Modifier.offset((-92).dp, 30.dp))
                Vinyl("#00C6FB", "#005BEA", "🎄", size = 120.dp, modifier = Modifier.offset(92.dp, 36.dp))
                Vinyl("#FF5F6D", "#FFC371", "🎂", size = 180.dp, spinning = true)
            }
            Spacer(Modifier.height(12.dp))
            Text("Сохраним ваши песни", style = NapevTheme.type.largeTitle, color = c.ink, textAlign = TextAlign.Center, modifier = Modifier.fillMaxWidth())
            Spacer(Modifier.height(10.dp))
            Text(
                "Войдите, чтобы песни были с вами на любом телефоне. Каждый день — 2 песни бесплатно.",
                style = NapevTheme.type.body,
                color = c.inkSecondary,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(32.dp))

            AnimatedVisibility(vm.error != null) {
                Row(
                    Modifier.fillMaxWidth().padding(bottom = 12.dp).clip(RoundedCornerShape(14.dp)).background(c.danger.copy(alpha = 0.12f)).padding(12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Rounded.ErrorOutline, contentDescription = null, tint = c.danger)
                    Spacer(Modifier.width(8.dp))
                    Text(vm.error.orEmpty(), style = NapevTheme.type.subhead, color = c.ink)
                }
            }

            ProviderButton(
                text = "Войти через VK ID",
                container = c.vk,
                content = Color.White,
                loading = vm.busy == "vk",
                enabled = vm.busy == null,
                onClick = { vm.startVk(onSignedIn) },
                logo = { Icon(painterResource(R.drawable.ic_vk), contentDescription = null, tint = Color.White, modifier = Modifier.size(26.dp)) },
            )
            Spacer(Modifier.height(12.dp))
            ProviderButton(
                text = "Войти с Яндекс ID",
                container = if (c.isDark) Color.White else Color(0xFF0B0B0F),
                content = if (c.isDark) Color.Black else Color.White,
                loading = vm.busy == "yandex",
                enabled = vm.busy == null,
                onClick = startYandex,
                logo = {
                    Box(Modifier.size(24.dp).clip(CircleShape).background(Color(0xFFFC3F1D)), contentAlignment = Alignment.Center) {
                        Text("Я", color = Color.White, fontSize = 15.sp, fontWeight = FontWeight.Bold)
                    }
                },
            )

            if (canContinueAsGuest) {
                TextAction("Посмотреть без входа", onClick = onGuest, color = c.inkSecondary, modifier = Modifier.fillMaxWidth())
            }
            val links = TextLinkStyles(SpanStyle(color = c.accentText, textDecoration = TextDecoration.Underline))
            Text(
                buildAnnotatedString {
                    append("Продолжая, вы принимаете ")
                    withLink(LinkAnnotation.Url(BuildConfig.TERMS_URL, links)) { append("пользовательское соглашение") }
                    append(" и ")
                    withLink(LinkAnnotation.Url(BuildConfig.PRIVACY_URL, links)) { append("политику конфиденциальности") }
                    append(". Мы получаем только имя, фото профиля и почту.")
                },
                style = NapevTheme.type.caption,
                color = c.inkSecondary,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 16.dp),
            )
        }
    }
}

@Composable
private fun ProviderButton(
    text: String,
    container: Color,
    content: Color,
    loading: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
    logo: @Composable () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 56.dp)
            .clip(RoundedCornerShape(16.dp))
            .background(container.copy(alpha = if (enabled || loading) 1f else 0.5f))
            .pressable(onClick = onClick, enabled = enabled, haptic = true)
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (loading) {
            CircularProgressIndicator(Modifier.size(22.dp), color = content, strokeWidth = 2.dp)
        } else {
            logo()
            Spacer(Modifier.width(10.dp))
            Text(text, style = NapevTheme.type.headline, color = content)
        }
    }
}
