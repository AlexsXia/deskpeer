package top.syngnat.deskpeer

import android.app.Application
import top.syngnat.deskpeer.core.net.ApiClient
import top.syngnat.deskpeer.core.security.IdentityManager
import top.syngnat.deskpeer.core.security.SecureStore
import top.syngnat.deskpeer.core.update.UpdateManager

class AppContainer(context: Application) {
    val secureStore = SecureStore(context)
    val api = ApiClient(secureStore)
    val identity = IdentityManager(secureStore)
    val update = UpdateManager(context)
}

class DeskPeerApp : Application() {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer(this)
    }
}
