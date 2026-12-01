package ru.napev.app.data.repository

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import ru.napev.app.data.network.NapevApi
import ru.napev.app.data.network.apiCall
import ru.napev.app.domain.AnalyticsBatch
import ru.napev.app.domain.AnalyticsEvent
import java.time.Instant

/**
 * Product analytics for the admin dashboard: a handful of named events, batched.
 * No personal content (names, lyrics, stories) is ever sent here.
 */
class AnalyticsRepository(
    private val api: NapevApi,
    private val scope: CoroutineScope,
    private val deviceId: () -> String,
) {
    private val mutex = Mutex()
    private val buffer = mutableListOf<AnalyticsEvent>()
    private var scheduled = false

    fun track(type: String, props: Map<String, String> = emptyMap()) {
        scope.launch {
            mutex.withLock {
                buffer += AnalyticsEvent(type, deviceId(), props, Instant.now().toString())
                if (scheduled) return@launch
                scheduled = true
            }
            delay(3_000)
            flush()
        }
    }

    private suspend fun flush() {
        val batch = mutex.withLock {
            scheduled = false
            buffer.toList().also { buffer.clear() }
        }
        if (batch.isNotEmpty()) apiCall { api.events(AnalyticsBatch(batch)) }
    }
}
