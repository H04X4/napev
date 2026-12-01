package ru.napev.app.ui.create

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.launch
import ru.napev.app.data.network.AppError
import ru.napev.app.di.AppContainer
import ru.napev.app.domain.CreateSongRequest

class CreateViewModel(private val app: AppContainer, initialOccasion: String, retryOf: String) : ViewModel() {
    val catalog = app.songs.catalog
    val balance = app.billing.balance

    var step by mutableIntStateOf(0)
        private set

    var occasion by mutableStateOf(initialOccasion)
    var name by mutableStateOf("")
    var relation by mutableStateOf("")
    var genre by mutableStateOf("pop")
    var voice by mutableStateOf("female")
    var mood by mutableStateOf("joyful")
    var details by mutableStateOf("")
    var ownLyrics by mutableStateOf(false)
    var lyrics by mutableStateOf("")

    var submitting by mutableStateOf(false)
        private set
    var error by mutableStateOf<String?>(null)
        private set
    var showPaywall by mutableStateOf(false)

    init {
        app.analytics.track("create.started", mapOf("occasion" to initialOccasion))
        // "Try again" starts from the failed song's answers.
        app.songs.cached(retryOf)?.let { s ->
            occasion = s.occasion
            name = s.recipientName
            relation = s.relation
            genre = s.genre
            voice = s.voice
            mood = s.mood
            details = s.details
            if (s.lyricsSource == "user") {
                ownLyrics = true
                lyrics = s.lyrics
            }
        }
        viewModelScope.launch {
            if (catalog.value.occasions.isEmpty()) app.songs.refreshCatalog()
            app.billing.refresh()
        }
    }

    val canContinue: Boolean
        get() = when (step) {
            0 -> name.isNotBlank() && occasion.isNotBlank()
            1 -> genre.isNotBlank() && voice.isNotBlank() && mood.isNotBlank()
            else -> !ownLyrics || lyrics.trim().length >= 40
        }

    val stepHint: String?
        get() = when {
            step == 0 && name.isBlank() -> "Напишите имя — оно прозвучит в припеве"
            step == 0 && occasion.isBlank() -> "Выберите повод"
            step == 2 && ownLyrics && lyrics.trim().length < 40 -> "Добавьте хотя бы пару строк текста"
            else -> null
        }

    fun next(onCreated: (String) -> Unit) {
        if (!canContinue) return
        if (step < 2) {
            step++
            error = null
        } else {
            submit(onCreated)
        }
    }

    fun back(): Boolean {
        if (step == 0) return false
        step--
        return true
    }

    private fun submit(onCreated: (String) -> Unit) {
        if (submitting) return
        val b = balance.value
        if (b != null && b.totalAvailable <= 0) {
            openPaywall()
            return
        }
        submitting = true
        error = null
        viewModelScope.launch {
            app.songs.create(
                CreateSongRequest(
                    occasion = occasion,
                    recipientName = name.trim(),
                    relation = relation.trim(),
                    details = details.trim(),
                    genre = genre,
                    voice = voice,
                    mood = mood,
                    customLyrics = if (ownLyrics) lyrics.trim() else "",
                ),
            ).onSuccess { song ->
                app.billing.refresh()
                onCreated(song.id)
            }.onFailure { e ->
                if ((e as? AppError)?.code == "quota_exceeded") openPaywall() else error = e.message
            }
            submitting = false
        }
    }

    private fun openPaywall() {
        showPaywall = true
        app.analytics.track("paywall.viewed", mapOf("from" to "create"))
    }
}
