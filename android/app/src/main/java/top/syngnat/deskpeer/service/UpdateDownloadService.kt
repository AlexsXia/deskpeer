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
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import top.syngnat.deskpeer.DeskPeerApp
import top.syngnat.deskpeer.MainActivity
import top.syngnat.deskpeer.R

class UpdateDownloadCancelReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        if (intent?.action != UpdateDownloadService.ACTION_CANCEL_DOWNLOAD) return
        (context.applicationContext as? DeskPeerApp)?.container?.update?.cancelDownload()
        UpdateDownloadService.stopProgress(context.applicationContext)
    }
}

class UpdateDownloadService : Service() {
    override fun onCreate() {
        super.onCreate()
        createChannels(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_CANCEL_DOWNLOAD) {
            (applicationContext as? DeskPeerApp)?.container?.update?.cancelDownload()
            synchronized(stateLock) {
                startPending = false
                stopPending = false
            }
            ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
            stopSelf()
            return START_NOT_STICKY
        }

        val version = intent?.getStringExtra(EXTRA_VERSION).orEmpty()
        val progress = intent?.getIntExtra(EXTRA_PROGRESS, 0)?.coerceIn(0, 100) ?: 0
        val promoted = runCatching { promoteForeground(version, progress) }.isSuccess
        if (!promoted) {
            synchronized(stateLock) {
                startPending = false
                stopPending = false
            }
            stopSelf()
            return START_NOT_STICKY
        }

        val shouldStop = synchronized(stateLock) {
            startPending = false
            val stop = stopPending
            if (stop) stopPending = false
            stop
        }
        if (shouldStop) {
            ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
            stopSelf()
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        synchronized(stateLock) {
            startPending = false
            stopPending = false
        }
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun promoteForeground(version: String, progress: Int) {
        val notification = buildProgressNotification(this, version, progress)
        if (Build.VERSION.SDK_INT >= 29) {
            startForeground(
                PROGRESS_NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC,
            )
        } else {
            startForeground(PROGRESS_NOTIFICATION_ID, notification)
        }
    }

    companion object {
        private const val PROGRESS_CHANNEL_ID = "deskpeer_app_update"
        private const val READY_CHANNEL_ID = "deskpeer_app_update_ready"
        private const val PROGRESS_NOTIFICATION_ID = 4201
        private const val READY_NOTIFICATION_ID = 4202
        internal const val ACTION_CANCEL_DOWNLOAD = "top.syngnat.deskpeer.CANCEL_APP_UPDATE_DOWNLOAD"
        internal const val EXTRA_INSTALL_UPDATE = "deskpeer_install_downloaded_update"
        private const val EXTRA_VERSION = "update_version"
        private const val EXTRA_PROGRESS = "update_progress"

        private val stateLock = Any()
        private var startPending = false
        private var stopPending = false

        fun start(context: Context, version: String, progress: Int = 0) {
            val appContext = context.applicationContext
            clearReadyNotification(appContext)
            val intent = Intent(appContext, UpdateDownloadService::class.java).apply {
                putExtra(EXTRA_VERSION, version)
                putExtra(EXTRA_PROGRESS, progress.coerceIn(0, 100))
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

        fun updateProgress(context: Context, version: String, progress: Int) {
            val appContext = context.applicationContext
            synchronized(stateLock) {
                if (stopPending) return
            }
            runCatching {
                createChannels(appContext)
                val manager = appContext.getSystemService(NotificationManager::class.java) ?: return
                manager.notify(PROGRESS_NOTIFICATION_ID, buildProgressNotification(appContext, version, progress.coerceIn(0, 100)))
            }
        }

        fun stopProgress(context: Context) {
            val appContext = context.applicationContext
            val shouldStopImmediately = synchronized(stateLock) {
                stopPending = true
                !startPending
            }
            if (shouldStopImmediately) {
                runCatching {
                    appContext.stopService(Intent(appContext, UpdateDownloadService::class.java))
                }
            }
            runCatching {
                appContext.getSystemService(NotificationManager::class.java)?.cancel(PROGRESS_NOTIFICATION_ID)
            }
        }

        fun notifyReadyToInstall(context: Context, version: String) {
            val appContext = context.applicationContext
            runCatching {
                createChannels(appContext)
                val openIntent = Intent(appContext, MainActivity::class.java).apply {
                    flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_NEW_TASK
                    putExtra(EXTRA_INSTALL_UPDATE, true)
                }
                val contentIntent = PendingIntent.getActivity(
                    appContext,
                    11,
                    openIntent,
                    PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
                )
                val notification = NotificationCompat.Builder(appContext, READY_CHANNEL_ID)
                    .setSmallIcon(R.drawable.ic_stat_deskpeer)
                    .setContentTitle(appContext.getString(R.string.update_notification_ready_title, version))
                    .setContentText(appContext.getString(R.string.update_notification_ready_body))
                    .setContentIntent(contentIntent)
                    .setAutoCancel(true)
                    .setCategory(NotificationCompat.CATEGORY_STATUS)
                    .setPriority(NotificationCompat.PRIORITY_DEFAULT)
                    .build()
                appContext.getSystemService(NotificationManager::class.java)?.notify(READY_NOTIFICATION_ID, notification)
            }
        }

        fun clearReadyNotification(context: Context) {
            runCatching {
                context.applicationContext.getSystemService(NotificationManager::class.java)?.cancel(READY_NOTIFICATION_ID)
            }
        }

        private fun createChannels(context: Context) {
            val manager = context.getSystemService(NotificationManager::class.java) ?: return
            val progressChannel = NotificationChannel(
                PROGRESS_CHANNEL_ID,
                context.getString(R.string.update_channel_name),
                NotificationManager.IMPORTANCE_LOW,
            ).apply {
                description = context.getString(R.string.update_channel_description)
                setShowBadge(false)
            }
            val readyChannel = NotificationChannel(
                READY_CHANNEL_ID,
                context.getString(R.string.update_ready_channel_name),
                NotificationManager.IMPORTANCE_DEFAULT,
            ).apply {
                description = context.getString(R.string.update_channel_description)
            }
            manager.createNotificationChannels(listOf(progressChannel, readyChannel))
        }

        private fun buildProgressNotification(context: Context, version: String, progress: Int): Notification {
            val openIntent = Intent(context, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            }
            val contentIntent = PendingIntent.getActivity(
                context,
                10,
                openIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            val cancelIntent = Intent(context, UpdateDownloadCancelReceiver::class.java).apply {
                action = ACTION_CANCEL_DOWNLOAD
            }
            val cancelPending = PendingIntent.getBroadcast(
                context,
                12,
                cancelIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            val text = context.getString(R.string.update_notification_downloading, version, progress)
            return NotificationCompat.Builder(context, PROGRESS_CHANNEL_ID)
                .setSmallIcon(R.drawable.ic_stat_deskpeer)
                .setContentTitle(context.getString(R.string.app_name))
                .setContentText(text)
                .setContentIntent(contentIntent)
                .setProgress(100, progress, false)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setCategory(NotificationCompat.CATEGORY_PROGRESS)
                .setPriority(NotificationCompat.PRIORITY_LOW)
                .addAction(
                    R.drawable.ic_stat_deskpeer,
                    context.getString(R.string.update_notification_cancel),
                    cancelPending,
                )
                .build()
        }
    }
}
