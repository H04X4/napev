package ru.napev.app

import android.app.Application
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.ProcessLifecycleOwner
import kotlinx.coroutines.launch
import ru.napev.app.auth.SocialSignIn
import ru.napev.app.di.AppContainer
import ru.napev.app.notifications.Notifier
import ru.napev.app.notifications.NotificationSync

class NapevApp : Application() {
    lateinit var container: AppContainer
        private set

    /** While the app is on screen, new notifications update the inbox instead of the status bar. */
    @Volatile
    var inForeground = false
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer(this)
        SocialSignIn.init(this)
        Notifier.createChannels(this)

        ProcessLifecycleOwner.get().lifecycle.addObserver(object : DefaultLifecycleObserver {
            override fun onStart(owner: LifecycleOwner) {
                inForeground = true
                container.appScope.launch {
                    if (container.auth.session.value != null) {
                        container.notifications.refresh()
                        container.notifications.reportPermission(Notifier.canPost(this@NapevApp))
                        NotificationSync.schedule(this@NapevApp)
                    }
                }
            }

            override fun onStop(owner: LifecycleOwner) {
                inForeground = false
            }
        })
    }
}
