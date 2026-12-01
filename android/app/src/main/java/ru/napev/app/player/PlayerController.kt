package ru.napev.app.player

import android.content.Context
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.exoplayer.ExoPlayer
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import ru.napev.app.data.network.Network
import ru.napev.app.domain.Song

data class PlayerState(
    val song: Song? = null,
    val isPlaying: Boolean = false,
    val isBuffering: Boolean = false,
    val positionMs: Long = 0,
    val durationMs: Long = 0,
    val error: String? = null,
)

/** One app-wide player, so the mini player and the song screen always agree. */
class PlayerController(context: Context, private val scope: CoroutineScope) {
    private val player: ExoPlayer = ExoPlayer.Builder(context)
        .setAudioAttributes(
            AudioAttributes.Builder().setUsage(C.USAGE_MEDIA).setContentType(C.AUDIO_CONTENT_TYPE_MUSIC).build(),
            true,
        )
        .setHandleAudioBecomingNoisy(true)
        .build()

    private val _state = MutableStateFlow(PlayerState())
    val state: StateFlow<PlayerState> = _state
    private var ticker: Job? = null

    init {
        player.addListener(object : Player.Listener {
            override fun onIsPlayingChanged(isPlaying: Boolean) {
                _state.update { it.copy(isPlaying = isPlaying) }
                if (isPlaying) startTicker() else ticker?.cancel()
            }

            override fun onPlaybackStateChanged(playbackState: Int) {
                _state.update {
                    it.copy(
                        isBuffering = playbackState == Player.STATE_BUFFERING,
                        durationMs = player.duration.coerceAtLeast(0),
                        positionMs = if (playbackState == Player.STATE_ENDED) 0 else player.currentPosition,
                    )
                }
                if (playbackState == Player.STATE_ENDED) {
                    player.seekTo(0)
                    player.pause()
                }
            }

            override fun onPlayerError(error: PlaybackException) {
                _state.update { it.copy(error = "Не удалось воспроизвести песню. Проверьте интернет.", isPlaying = false) }
            }
        })
    }

    fun play(song: Song) {
        if (song.audioUrl.isBlank()) return
        if (_state.value.song?.id == song.id) {
            player.play()
            return
        }
        val item = MediaItem.Builder()
            .setUri(Network.absolute(song.audioUrl))
            .setMediaId(song.id)
            .setMediaMetadata(MediaMetadata.Builder().setTitle(song.title).setArtist("Напев").build())
            .build()
        player.setMediaItem(item)
        player.prepare()
        player.play()
        _state.value = PlayerState(song = song, isBuffering = true)
    }

    fun toggle(song: Song) {
        if (_state.value.song?.id == song.id && player.isPlaying) player.pause() else play(song)
    }

    fun pause() = player.pause()

    fun seekTo(fraction: Float) {
        val duration = player.duration.takeIf { it > 0 } ?: return
        player.seekTo((duration * fraction).toLong())
        _state.update { it.copy(positionMs = player.currentPosition) }
    }

    fun close() {
        player.stop()
        player.clearMediaItems()
        _state.value = PlayerState()
    }

    private fun startTicker() {
        ticker?.cancel()
        ticker = scope.launch {
            while (isActive) {
                _state.update { it.copy(positionMs = player.currentPosition, durationMs = player.duration.coerceAtLeast(0)) }
                delay(250)
            }
        }
    }
}
