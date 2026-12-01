package ru.napev.app.data.network

import kotlinx.coroutines.CancellationException
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNamingStrategy
import okhttp3.Authenticator
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.Route
import okhttp3.logging.HttpLoggingInterceptor
import retrofit2.HttpException
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import ru.napev.app.BuildConfig
import ru.napev.app.data.local.SessionStore
import ru.napev.app.domain.RefreshRequest
import ru.napev.app.domain.Session
import java.io.IOException
import java.util.concurrent.TimeUnit

@OptIn(ExperimentalSerializationApi::class)
val AppJson = Json {
    ignoreUnknownKeys = true
    explicitNulls = false
    coerceInputValues = true
    namingStrategy = JsonNamingStrategy.SnakeCase
}

/** A failure explained in words people can act on. */
class AppError(val code: String, override val message: String, val status: Int = 0) : Exception(message)

@Serializable
private data class ErrorEnvelope(val error: ErrorPayload? = null)

@Serializable
private data class ErrorPayload(val code: String = "error", val message: String = "")

/** Runs an API call and converts transport and HTTP failures into [AppError]. */
suspend fun <T> apiCall(block: suspend () -> T): Result<T> = try {
    Result.success(block())
} catch (e: CancellationException) {
    throw e
} catch (e: HttpException) {
    val body = e.response()?.errorBody()?.string().orEmpty()
    val payload = runCatching { AppJson.decodeFromString<ErrorEnvelope>(body).error }.getOrNull()
    Result.failure(
        AppError(
            code = payload?.code ?: "http_${e.code()}",
            message = payload?.message?.takeIf { it.isNotBlank() } ?: "Сервер ответил ошибкой ${e.code()}",
            status = e.code(),
        ),
    )
} catch (e: IOException) {
    Result.failure(AppError("network", "Нет соединения с интернетом. Проверьте сеть и попробуйте снова."))
} catch (e: Exception) {
    Result.failure(AppError("unknown", "Что-то пошло не так. Попробуйте ещё раз."))
}

object Network {
    fun baseUrl(): String = BuildConfig.API_BASE_URL.trimEnd('/') + "/"

    /** Turns "/media/x.wav" into an absolute URL on the gateway. */
    fun absolute(path: String): String =
        if (path.startsWith("http")) path else BuildConfig.API_BASE_URL.trimEnd('/') + path

    fun client(sessions: SessionStore): OkHttpClient {
        val builder = OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(30, TimeUnit.SECONDS)
            .addInterceptor(AuthInterceptor(sessions))
            .authenticator(TokenAuthenticator(sessions))
        if (BuildConfig.DEBUG) {
            builder.addInterceptor(HttpLoggingInterceptor().apply { level = HttpLoggingInterceptor.Level.BASIC })
        }
        return builder.build()
    }

    fun api(client: OkHttpClient): NapevApi = Retrofit.Builder()
        .baseUrl(baseUrl())
        .client(client)
        .addConverterFactory(AppJson.asConverterFactory("application/json".toMediaType()))
        .build()
        .create(NapevApi::class.java)
}

private class AuthInterceptor(private val sessions: SessionStore) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val token = sessions.current()?.accessToken
        val request = chain.request()
        if (token == null || request.url.encodedPath.startsWith("/v1/auth/")) return chain.proceed(request)
        return chain.proceed(request.newBuilder().header("Authorization", "Bearer $token").build())
    }
}

/**
 * Refreshes the access token once when the gateway answers 401, then retries.
 * Concurrent 401s share one refresh; if it fails the session is cleared and the app
 * returns to sign-in.
 */
private class TokenAuthenticator(private val sessions: SessionStore) : Authenticator {
    private val lock = Any()
    private val refreshClient = OkHttpClient.Builder().connectTimeout(15, TimeUnit.SECONDS).build()

    override fun authenticate(route: Route?, response: Response): Request? {
        if (response.request.url.encodedPath.startsWith("/v1/auth/")) return null
        if (responseCount(response) >= 2) return null
        val sentToken = response.request.header("Authorization")?.removePrefix("Bearer ")

        synchronized(lock) {
            val current = sessions.current() ?: return null
            // Another request already refreshed while we waited.
            if (current.accessToken != sentToken) {
                return response.request.newBuilder().header("Authorization", "Bearer ${current.accessToken}").build()
            }
            return when (val result = refresh(current.refreshToken)) {
                is Refresh.Ok -> {
                    sessions.saveBlocking(result.session)
                    response.request.newBuilder().header("Authorization", "Bearer ${result.session.accessToken}").build()
                }
                Refresh.Rejected -> {
                    sessions.clearBlocking()
                    null
                }
                // Offline or server trouble: keep the session and let the call fail normally.
                Refresh.Unavailable -> null
            }
        }
    }

    private sealed interface Refresh {
        data class Ok(val session: Session) : Refresh
        data object Rejected : Refresh
        data object Unavailable : Refresh
    }

    private fun refresh(refreshToken: String): Refresh = try {
        val body = AppJson.encodeToString(RefreshRequest.serializer(), RefreshRequest(refreshToken))
            .toRequestBody("application/json".toMediaType())
        val request = Request.Builder().url(Network.baseUrl() + "v1/auth/refresh").post(body).build()
        refreshClient.newCall(request).execute().use { resp ->
            when {
                resp.isSuccessful -> Refresh.Ok(AppJson.decodeFromString(Session.serializer(), resp.body!!.string()))
                resp.code == 401 -> Refresh.Rejected
                else -> Refresh.Unavailable
            }
        }
    } catch (e: IOException) {
        Refresh.Unavailable
    }

    private fun responseCount(response: Response): Int {
        var count = 1
        var prior = response.priorResponse
        while (prior != null) {
            count++
            prior = prior.priorResponse
        }
        return count
    }
}
