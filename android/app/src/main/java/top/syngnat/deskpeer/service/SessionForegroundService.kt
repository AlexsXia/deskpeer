package top.syngnat.deskpeer.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import top.syngnat.deskpeer.MainActivity
import top.syngnat.deskpeer.R

object SessionServiceBus {
    private val _disconnectRequests = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val disconnectRequests: SharedFlow<Unit> = _disconnectRequests

    fun requestDisconnect() {
        _disconnectRequests.tryEmit(Unit)
    }
}

class SessionDisconnectReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        if (intent?.action != SessionForegroundService.ACTION_DISCONNECT) return
        SessionServiceBus.requestDisconnect()
        SessionForegroundService.stop(context.applicationContext)
    }
}

class SessionForegroundService : Service() {
    private var wakeLock: PowerManager.WakeLock? = null

    override fun onCreate() {
        super.onCreate()
        createChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val target = intent?.getStringExtra(EXTRA_TARGET).orEmpty()
        val promoted = runCatching { promoteForeground(target) }.isSuccess
        if (!promoted) {
            releaseWakeLock()
            synchronized(stateLock) {
                startPending = false
                stopPending = false
            }
            stopSelf()
            return START_NOT_STICKY
        }
        val shouldStop = synchronized(stateLock) {
            startPending = false
            val stop = stopPending || intent?.action == ACTION_DISCONNECT
            if (stop) stopPending = false
            stop
        }
        if (shouldStop) {
            releaseWakeLock()
            if (intent?.action == ACTION_DISCONNECT) {
                SessionServiceBus.requestDisconnect()
            }
            ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
            stopSelf()
            return START_NOT_STICKY
        }
        acquireWakeLock()
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        releaseWakeLock()
        synchronized(stateLock) {
            startPending = false
            stopPending = false
        }
        super.onDestroy()
    }

    private fun acquireWakeLock() {
        runCatching {
            val pm = getSystemService(PowerManager::class.java) ?: return
            val lock = wakeLock ?: pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, WAKE_LOCK_TAG).apply {
                setReferenceCounted(false)
                wakeLock = this
            }
            lock.acquire(WAKE_LOCK_TIMEOUT_MS)
        }
    }

    private fun releaseWakeLock() {
        val lock = wakeLock ?: return
        wakeLock = null
        runCatching {
            if (lock.isHeld) {
                lock.release()
            }
        }
    }

    private fun promoteForeground(target: String) {
        val notification = buildNotification(target)
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(
                NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE,
            )
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun buildNotification(target: String): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val contentIntent = PendingIntent.getActivity(
            this,
            1,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val disconnectIntent = Intent(this, SessionDisconnectReceiver::class.java).apply {
            action = ACTION_DISCONNECT
        }
        val disconnectPending = PendingIntent.getBroadcast(
            this,
            2,
            disconnectIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val text = if (target.isBlank()) {
            getString(R.string.remote_session_active_short)
        } else {
            getString(R.string.remote_session_active, target)
        }
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_stat_deskpeer)
            .setContentTitle(getString(R.string.app_name))
            .setContentText(text)
            .setContentIntent(contentIntent)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .addAction(
                R.drawable.ic_stat_deskpeer,
                getString(R.string.disconnect),
                disconnectPending,
            )
            .build()
    }

    private fun createChannel() {
        val manager = getSystemService(NotificationManager::class.java)
        val channel = NotificationChannel(
            CHANNEL_ID,
            getString(R.string.remote_session_channel),
            NotificationManager.IMPORTANCE_LOW,
        ).apply {
            description = getString(R.string.remote_session_channel_description)
            setShowBadge(false)
        }
        manager.createNotificationChannel(channel)
    }

    companion object {
        private const val CHANNEL_ID = "deskpeer_remote_session"
        private const val NOTIFICATION_ID = 4101
        private const val WAKE_LOCK_TAG = "DeskPeer:SessionWakeLock"
        private const val WAKE_LOCK_TIMEOUT_MS = 10 * 60 * 1000L
        internal const val ACTION_DISCONNECT = "top.syngnat.deskpeer.DISCONNECT_SESSION"
        private const val EXTRA_TARGET = "target_name"

        private val stateLock = Any()
        private var startPending = false
        private var stopPending = false

        fun start(context: Context, targetName: String) {
            val appContext = context.applicationContext
            val intent = Intent(appContext, SessionForegroundService::class.java).apply {
                putExtra(EXTRA_TARGET, targetName)
            }
            synchronized(stateLock) {
                stopPending = false
                startPending = true
            }
            runCatching {
                ContextCompat.startForegroundService(appContext, intent)
            }.onFailure {
                synchronized(stateLock) {
                    startPending = false
                }
            }
        }

        fun stop(context: Context) {
            val appContext = context.applicationContext
            val shouldStopImmediately = synchronized(stateLock) {
                stopPending = true
                !startPending
            }
            if (shouldStopImmediately) {
                runCatching {
                    appContext.stopService(Intent(appContext, SessionForegroundService::class.java))
                }
            }
        }
    }
}
