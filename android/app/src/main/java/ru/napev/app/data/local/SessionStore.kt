package ru.napev.app.data.local

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import ru.napev.app.data.network.AppJson
import ru.napev.app.domain.Session
import java.security.KeyStore
import java.util.UUID
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

private val Context.dataStore: DataStore<Preferences> by preferencesDataStore(name = "napev")

/**
 * Keeps the session encrypted with an Android Keystore key (AES-GCM), plus small app flags.
 * The decrypted session is held in memory so the HTTP layer can read it synchronously.
 */
class SessionStore(private val context: Context) {
    private val sessionKey = stringPreferencesKey("session")
    private val onboardingKey = booleanPreferencesKey("onboarding_done")
    private val guestKey = booleanPreferencesKey("guest_mode")
    private val deviceKey = stringPreferencesKey("device_id")

    private val _session = MutableStateFlow<Session?>(null)
    val session: StateFlow<Session?> = _session

    data class Flags(val onboardingDone: Boolean, val guest: Boolean, val deviceId: String)

    /** Loads persisted state; called once on start before the first screen is chosen. */
    suspend fun load(): Flags {
        val prefs = context.dataStore.data.first()
        _session.value = prefs[sessionKey]?.let { encrypted ->
            runCatching { AppJson.decodeFromString(Session.serializer(), Crypto.decrypt(encrypted)) }.getOrNull()
        }
        var deviceId = prefs[deviceKey]
        if (deviceId == null) {
            deviceId = UUID.randomUUID().toString()
            context.dataStore.edit { it[deviceKey] = deviceId }
        }
        return Flags(prefs[onboardingKey] ?: false, prefs[guestKey] ?: false, deviceId)
    }

    fun current(): Session? = _session.value

    suspend fun save(session: Session) {
        _session.value = session
        val encrypted = Crypto.encrypt(AppJson.encodeToString(Session.serializer(), session))
        context.dataStore.edit {
            it[sessionKey] = encrypted
            it[guestKey] = false
        }
    }

    suspend fun clear() {
        _session.value = null
        context.dataStore.edit { it.remove(sessionKey) }
    }

    fun saveBlocking(session: Session) = runBlocking { save(session) }
    fun clearBlocking() = runBlocking { clear() }

    suspend fun setOnboardingDone() = context.dataStore.edit { it[onboardingKey] = true }
    suspend fun setGuest(guest: Boolean) = context.dataStore.edit { it[guestKey] = guest }

    private object Crypto {
        private const val ALIAS = "napev_session_key"

        private fun key(): SecretKey {
            val keyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
            (keyStore.getKey(ALIAS, null) as? SecretKey)?.let { return it }
            val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
            generator.init(
                KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .build(),
            )
            return generator.generateKey()
        }

        fun encrypt(plain: String): String {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, key()) }
            val payload = cipher.iv + cipher.doFinal(plain.toByteArray())
            return Base64.encodeToString(payload, Base64.NO_WRAP)
        }

        fun decrypt(encoded: String): String {
            val payload = Base64.decode(encoded, Base64.NO_WRAP)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply {
                init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, payload.copyOfRange(0, 12)))
            }
            return String(cipher.doFinal(payload.copyOfRange(12, payload.size)))
        }
    }
}
