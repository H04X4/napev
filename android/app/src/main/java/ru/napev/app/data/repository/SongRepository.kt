package ru.napev.app.data.repository

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import ru.napev.app.data.network.NapevApi
import ru.napev.app.data.network.apiCall
import ru.napev.app.domain.Catalog
import ru.napev.app.domain.CreateSongRequest
import ru.napev.app.domain.Song
import ru.napev.app.domain.UpdateSongRequest

/** Catalog and the person's songs, shared by every screen that shows them. */
class SongRepository(private val api: NapevApi) {
    private val _catalog = MutableStateFlow(Catalog())
    val catalog: StateFlow<Catalog> = _catalog

    private val _songs = MutableStateFlow<List<Song>?>(null)
    val songs: StateFlow<List<Song>?> = _songs

    suspend fun refreshCatalog(): Result<Catalog> = apiCall { api.catalog() }.onSuccess { _catalog.value = it }

    suspend fun refreshSongs(): Result<List<Song>> = apiCall { api.songs().items }.onSuccess { _songs.value = it }

    suspend fun create(request: CreateSongRequest): Result<Song> =
        apiCall { api.createSong(request) }.onSuccess { song -> _songs.update { listOf(song) + it.orEmpty() } }

    suspend fun song(id: String): Result<Song> = apiCall { api.song(id) }.onSuccess(::upsert)

    suspend fun setFavorite(id: String, favorite: Boolean): Result<Song> =
        apiCall { api.updateSong(id, UpdateSongRequest(isFavorite = favorite)) }.onSuccess(::upsert)

    suspend fun delete(id: String): Result<Unit> =
        apiCall { api.deleteSong(id) }.onSuccess { _songs.update { list -> list?.filterNot { it.id == id } } }

    fun cached(id: String): Song? = _songs.value?.firstOrNull { it.id == id }

    fun clear() {
        _songs.value = null
    }

    private fun upsert(song: Song) {
        _songs.update { list ->
            when {
                list == null -> listOf(song)
                list.any { it.id == song.id } -> list.map { if (it.id == song.id) song else it }
                else -> listOf(song) + list
            }
        }
    }
}
