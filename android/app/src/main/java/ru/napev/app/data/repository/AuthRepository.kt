package ru.napev.app.data.repository

import kotlinx.coroutines.flow.StateFlow
import ru.napev.app.data.local.SessionStore
import ru.napev.app.data.network.NapevApi
import ru.napev.app.data.network.apiCall
import ru.napev.app.domain.RefreshRequest
import ru.napev.app.domain.Session
import ru.napev.app.domain.SignInRequest

class AuthRepository(
    private val api: NapevApi,
    private val store: SessionStore,
    private val deviceId: () -> String,
) {
    val session: StateFlow<Session?> = store.session

    suspend fun signInWithVk(vkAccessToken: String): Result<Session> =
        apiCall { api.signInVk(SignInRequest(vkAccessToken, deviceId())) }.onSuccess { store.save(it) }

    suspend fun signInWithYandex(yandexToken: String): Result<Session> =
        apiCall { api.signInYandex(SignInRequest(yandexToken, deviceId())) }.onSuccess { store.save(it) }

    suspend fun continueAsGuest() = store.setGuest(true)

    suspend fun refreshProfile() {
        val current = store.current() ?: return
        apiCall { api.me() }.onSuccess { store.save(current.copy(user = it)) }
    }

    suspend fun signOut() {
        store.current()?.let { s -> apiCall { api.logout(RefreshRequest(s.refreshToken)) } }
        store.clear()
    }

    suspend fun deleteAccount(): Result<Unit> = apiCall { api.deleteAccount() }.onSuccess { store.clear() }
}
