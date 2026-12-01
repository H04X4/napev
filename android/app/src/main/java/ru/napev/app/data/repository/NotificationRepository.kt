package ru.napev.app.data.repository

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import ru.napev.app.BuildConfig
import ru.napev.app.data.network.NapevApi
import ru.napev.app.data.network.apiCall
import ru.napev.app.domain.AppNotification
import ru.napev.app.domain.NotificationInbox
import ru.napev.app.domain.NotificationSettingsRequest
import ru.napev.app.domain.ReadNotificationsRequest

/** The person's notifications: shared by the inbox screen, the home badge and the background check. */
class NotificationRepository(private val api: NapevApi) {
    private val _items = MutableStateFlow<List<AppNotification>?>(null)
    val items: StateFlow<List<AppNotification>?> = _items

    private val _unread = MutableStateFlow(0)
    val unread: StateFlow<Int> = _unread

    /** Fetches the inbox; notifications seen for the first time come back with [AppNotification.new]. */
    suspend fun refresh(): Result<NotificationInbox> = apiCall { api.notifications() }.onSuccess {
        _items.value = it.items
        _unread.value = it.unread
    }

    suspend fun markRead(id: String): Result<Unit> {
        val wasUnread = _items.value?.any { it.id == id && !it.isRead } == true
        _items.update { list -> list?.map { if (it.id == id && !it.isRead) it.copy(readAt = "now") else it } }
        if (wasUnread) _unread.update { (it - 1).coerceAtLeast(0) }
        return apiCall { api.readNotifications(ReadNotificationsRequest(listOf(id))) }
    }

    suspend fun markAllRead(): Result<Unit> {
        _items.update { list -> list?.map { if (it.isRead) it else it.copy(readAt = "now") } }
        _unread.value = 0
        return apiCall { api.readNotifications(ReadNotificationsRequest(emptyList())) }
    }

    /** Tells the server whether system notifications are allowed, for the admin's audience numbers. */
    suspend fun reportPermission(enabled: Boolean): Result<Unit> =
        apiCall { api.notificationSettings(NotificationSettingsRequest(enabled, BuildConfig.VERSION_NAME)) }

    fun clear() {
        _items.value = null
        _unread.value = 0
    }
}
