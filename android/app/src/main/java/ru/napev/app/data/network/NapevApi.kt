package ru.napev.app.data.network

import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import retrofit2.http.Query
import ru.napev.app.domain.AnalyticsBatch
import ru.napev.app.domain.Balance
import ru.napev.app.domain.Catalog
import ru.napev.app.domain.CreateSongRequest
import ru.napev.app.domain.NotificationInbox
import ru.napev.app.domain.NotificationSettingsRequest
import ru.napev.app.domain.ReadNotificationsRequest
import ru.napev.app.domain.Purchase
import ru.napev.app.domain.PurchaseRequest
import ru.napev.app.domain.RefreshRequest
import ru.napev.app.domain.Session
import ru.napev.app.domain.SignInRequest
import ru.napev.app.domain.Song
import ru.napev.app.domain.SongPage
import ru.napev.app.domain.UpdateSongRequest
import ru.napev.app.domain.User

/** The gateway API used by the app. */
interface NapevApi {
    @POST("v1/auth/vk")
    suspend fun signInVk(@Body body: SignInRequest): Session

    @POST("v1/auth/yandex")
    suspend fun signInYandex(@Body body: SignInRequest): Session

    @POST("v1/auth/logout")
    suspend fun logout(@Body body: RefreshRequest)

    @GET("v1/me")
    suspend fun me(): User

    @DELETE("v1/me")
    suspend fun deleteAccount()

    @GET("v1/catalog")
    suspend fun catalog(): Catalog

    @POST("v1/songs")
    suspend fun createSong(@Body body: CreateSongRequest): Song

    @GET("v1/songs")
    suspend fun songs(@Query("limit") limit: Int = 50, @Query("cursor") cursor: String? = null): SongPage

    @GET("v1/songs/{id}")
    suspend fun song(@Path("id") id: String): Song

    @PATCH("v1/songs/{id}")
    suspend fun updateSong(@Path("id") id: String, @Body body: UpdateSongRequest): Song

    @DELETE("v1/songs/{id}")
    suspend fun deleteSong(@Path("id") id: String)

    @GET("v1/billing/balance")
    suspend fun balance(): Balance

    @POST("v1/billing/purchases")
    suspend fun createPurchase(@Body body: PurchaseRequest): Purchase

    @GET("v1/billing/purchases/{id}")
    suspend fun purchase(@Path("id") id: String): Purchase

    @POST("v1/events")
    suspend fun events(@Body body: AnalyticsBatch)

    @GET("v1/notifications")
    suspend fun notifications(@Query("limit") limit: Int = 50): NotificationInbox

    @POST("v1/notifications/read")
    suspend fun readNotifications(@Body body: ReadNotificationsRequest)

    @PUT("v1/notifications/settings")
    suspend fun notificationSettings(@Body body: NotificationSettingsRequest)
}
