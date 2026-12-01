package ru.napev.app.domain

import kotlinx.serialization.Serializable

// Models mirror the gateway's JSON (snake_case is mapped by the Json naming strategy).

@Serializable
data class User(
    val id: String,
    val displayName: String = "",
    val firstName: String = "",
    val lastName: String = "",
    val email: String = "",
    val avatarUrl: String = "",
    val providers: List<String> = emptyList(),
) {
    val greetingName: String get() = firstName.ifBlank { displayName }.ifBlank { "друг" }
}

@Serializable
data class Session(
    val accessToken: String,
    val refreshToken: String,
    val expiresIn: Long = 3600,
    val user: User,
    val isNewUser: Boolean = false,
)

@Serializable
data class CatalogItem(
    val id: String,
    val kind: String,
    val slug: String,
    val title: String,
    val subtitle: String = "",
    val emoji: String = "",
    val colorFrom: String = "#8E8E93",
    val colorTo: String = "#636366",
)

@Serializable
data class Catalog(
    val occasions: List<CatalogItem> = emptyList(),
    val genres: List<CatalogItem> = emptyList(),
    val voices: List<CatalogItem> = emptyList(),
    val moods: List<CatalogItem> = emptyList(),
) {
    fun occasion(slug: String) = occasions.firstOrNull { it.slug == slug }
    fun genre(slug: String) = genres.firstOrNull { it.slug == slug }
    fun voice(slug: String) = voices.firstOrNull { it.slug == slug }
    fun mood(slug: String) = moods.firstOrNull { it.slug == slug }
}

enum class SongStatus { queued, writing_lyrics, composing, ready, failed }

@Serializable
data class Song(
    val id: String,
    val status: SongStatus,
    val occasion: String,
    val recipientName: String,
    val relation: String = "",
    val details: String = "",
    val genre: String,
    val voice: String,
    val mood: String,
    val lyricsSource: String = "ai",
    val title: String = "",
    val lyrics: String = "",
    val audioUrl: String = "",
    val durationSec: Int = 0,
    val colorFrom: String = "",
    val colorTo: String = "",
    val quotaSource: String = "",
    val error: String? = null,
    val isFavorite: Boolean = false,
    val createdAt: String = "",
) {
    val isWorking: Boolean get() = status == SongStatus.queued || status == SongStatus.writing_lyrics || status == SongStatus.composing
}

@Serializable
data class SongPage(val items: List<Song> = emptyList(), val nextCursor: String = "")

@Serializable
data class CreateSongRequest(
    val occasion: String,
    val recipientName: String,
    val relation: String,
    val details: String,
    val genre: String,
    val voice: String,
    val mood: String,
    val customLyrics: String,
)

@Serializable
data class UpdateSongRequest(val isFavorite: Boolean? = null, val title: String? = null)

@Serializable
data class SongPackage(
    val id: String,
    val title: String,
    val description: String = "",
    val generations: Int,
    val priceKopecks: Int,
    val priceLabel: String = "",
    val badge: String = "",
)

@Serializable
data class Balance(
    val freeDailyLimit: Int = 0,
    val freeUsedToday: Int = 0,
    val freeLeftToday: Int = 0,
    val paidCredits: Int = 0,
    val totalAvailable: Int = 0,
    val resetsAt: String = "",
    val packages: List<SongPackage> = emptyList(),
)

@Serializable
data class Purchase(
    val id: String,
    val title: String = "",
    val generations: Int = 0,
    val amountLabel: String = "",
    val status: String = "pending",
    val confirmationUrl: String? = null,
)

@Serializable
data class SignInRequest(val accessToken: String, val deviceId: String)

@Serializable
data class RefreshRequest(val refreshToken: String)

@Serializable
data class PurchaseRequest(val packageId: String)

/** An inbox entry: an automatic notice (song ready, payment) or a broadcast from the team. */
@Serializable
data class AppNotification(
    val id: String,
    val kind: String,
    val title: String,
    val body: String,
    /** "", "create", "paywall", "library" or "song:<id>". */
    val action: String = "",
    val createdAt: String = "",
    val readAt: String? = null,
    /** Not shown on the phone yet. */
    val new: Boolean = false,
) {
    val isRead: Boolean get() = readAt != null
}

@Serializable
data class NotificationInbox(val items: List<AppNotification> = emptyList(), val unread: Int = 0)

@Serializable
data class ReadNotificationsRequest(val ids: List<String>)

@Serializable
data class NotificationSettingsRequest(val pushEnabled: Boolean, val appVersion: String)

@Serializable
data class AnalyticsEvent(
    val type: String,
    val deviceId: String,
    val props: Map<String, String> = emptyMap(),
    val occurredAt: String,
)

@Serializable
data class AnalyticsBatch(val events: List<AnalyticsEvent>)
