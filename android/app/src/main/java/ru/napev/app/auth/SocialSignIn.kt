package ru.napev.app.auth

import android.content.Context
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import com.vk.id.AccessToken
import com.vk.id.VKID
import com.vk.id.VKIDAuthFail
import com.vk.id.auth.VKIDAuthCallback
import com.vk.id.auth.VKIDAuthParams
import com.yandex.authsdk.YandexAuthLoginOptions
import com.yandex.authsdk.YandexAuthOptions
import com.yandex.authsdk.YandexAuthResult
import com.yandex.authsdk.YandexAuthSdk
import ru.napev.app.BuildConfig

/** Result of an SDK sign-in: a provider token for our backend, a cancel, or an error. */
sealed interface SocialResult {
    data class Token(val value: String) : SocialResult
    data object Cancelled : SocialResult
    data class Error(val message: String) : SocialResult
}

object SocialSignIn {
    val vkEnabled: Boolean get() = BuildConfig.VK_CLIENT_ID.isNotBlank()
    val yandexEnabled: Boolean get() = BuildConfig.YANDEX_CLIENT_ID.isNotBlank()

    /** VK ID must be initialised in Application.onCreate when it is configured. */
    fun init(context: Context) {
        if (vkEnabled) VKID.init(context)
    }

    /** Opens VK ID (the VK app if installed, otherwise the browser). */
    suspend fun signInWithVk(onResult: (SocialResult) -> Unit) {
        if (!vkEnabled) {
            onResult(SocialResult.Error("Вход через VK ID ещё не настроен"))
            return
        }
        VKID.instance.authorize(
            callback = object : VKIDAuthCallback {
                override fun onAuth(accessToken: AccessToken) = onResult(SocialResult.Token(accessToken.token))

                override fun onFail(fail: VKIDAuthFail) = onResult(
                    when (fail) {
                        is VKIDAuthFail.Canceled -> SocialResult.Cancelled
                        else -> SocialResult.Error("Не удалось войти через VK ID")
                    },
                )
            },
            params = VKIDAuthParams { scopes = setOf("email") },
        )
    }
}

/** Returns a launcher for Yandex ID; call it to start sign-in. */
@Composable
fun rememberYandexSignIn(onResult: (SocialResult) -> Unit): () -> Unit {
    if (!SocialSignIn.yandexEnabled) {
        return { onResult(SocialResult.Error("Вход с Яндекс ID ещё не настроен")) }
    }
    val context = LocalContext.current
    val sdk = remember { YandexAuthSdk.create(YandexAuthOptions(context)) }
    val launcher = rememberLauncherForActivityResult(sdk.contract) { result ->
        onResult(
            when (result) {
                is YandexAuthResult.Success -> SocialResult.Token(result.token.value)
                is YandexAuthResult.Failure -> SocialResult.Error("Не удалось войти с Яндекс ID")
                YandexAuthResult.Cancelled -> SocialResult.Cancelled
            },
        )
    }
    return { launcher.launch(YandexAuthLoginOptions()) }
}
