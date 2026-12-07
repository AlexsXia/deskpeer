package top.syngnat.deskpeer.host.core

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.withTimeoutOrNull
import top.syngnat.deskpeer.MainActivity
import top.syngnat.deskpeer.R
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicLong

object HostServiceBus {
    private val _disconnectRequests = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val disconnectRequests: SharedFlow<Unit> = _disconnectRequests

    fun requestDisconnect() {
        _disconnectRequests.tryEmit(Unit)
    }
}

class HostDisconnectReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        if (intent?.action != HostForegroundService.ACTION_DISCONNECT) return
        HostServiceBus.requestDisconnect()
        HostForegroundService.stop(context.applicationContext)
    }
}

/**
 * Foreground service keeping Android Host sessions alive.
 * Uses `FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION` (plus optional `MICROPHONE` when audio capture
 * is permitted) during rootless MediaProjection capture, and `FOREGROUND_SERVICE_TYPE_SPECIAL_USE`
 * for privileged or online-standby mode.
 */
class HostForegroundService : Service() {
    private var wakeLock: PowerManager.WakeLock? = null

    override fun onCreate() {
        super.onCreate()
        createChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_DISCONNECT) {
            HostServiceBus.requestDisconnect()
            stopCleanly()
            return START_NOT_STICKY
        }
        val controllerName = intent?.getStringExtra(EXTRA_CONTROLLER_NAME).orEmpty()
        val mediaProjection = intent?.getBooleanExtra(EXTRA_MEDIA_PROJECTION, false) == true
        val audioCapture = intent?.getBooleanExtra(EXTRA_AUDIO_CAPTURE, false) == true
        val standby = intent?.getBooleanExtra(EXTRA_STANDBY, false) == true
        val promoSeq = intent?.getLongExtra(EXTRA_PROMOTION_SEQ, 0L) ?: 0L

        val promoted = runCatching {
            promoteForeground(controllerName, mediaProjection, audioCapture, standby)
        }.isSuccess
        if (!promoted) {
            completePromotion(promoSeq, false)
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
            val stop = stopPending
            if (stop) stopPending = false
            stop
        }
        if (shouldStop) {
            completePromotion(promoSeq, false)
            stopCleanly()
            return START_NOT_STICKY
        }
        acquireWakeLock()
        completePromotion(promoSeq, true)
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        failAllPendingPromotions()
        releaseWakeLock()
        synchronized(stateLock) {
            startPending = false
            stopPending = false
        }
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun stopCleanly() {
        releaseWakeLock()
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    private fun promoteForeground(
        controllerName: String,
        mediaProjection: Boolean,
        audioCapture: Boolean,
        standby: Boolean,
    ) {
        val notification = buildNotification(controllerName, standby)
        if (Build.VERSION.SDK_INT >= 34) {
            var serviceType = if (mediaProjection) {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION
            } else {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
            }
            if (audioCapture &&
                ContextCompat.checkSelfPermission(this, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
            ) {
                serviceType = serviceType or ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE
            }
            startForeground(NOTIFICATION_ID, notification, serviceType)
        } else if (Build.VERSION.SDK_INT >= 29 && mediaProjection) {
            startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION)
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    private fun buildNotification(controllerName: String, standby: Boolean): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val contentIntent = PendingIntent.getActivity(
            this,
            11,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val disconnectIntent = Intent(this, HostDisconnectReceiver::class.java).apply {
            action = ACTION_DISCONNECT
        }
        val disconnectPending = PendingIntent.getBroadcast(
            this,
            12,
            disconnectIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val text = when {
            standby -> getString(R.string.host_service_notification_standby)
            controllerName.isNotBlank() -> getString(R.string.host_service_notification_active, controllerName)
            else -> getString(R.string.host_service_notification_active_short)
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
                getString(R.string.host_service_action_stop),
                disconnectPending,
            )
            .build()
    }

    private fun createChannel() {
        val manager = getSystemService(NotificationManager::class.java) ?: return
        val channel = NotificationChannel(
            CHANNEL_ID,
            getString(R.string.host_service_channel),
            NotificationManager.IMPORTANCE_LOW,
        ).apply {
            description = getString(R.string.host_service_channel_description)
            setShowBadge(false)
        }
        manager.createNotificationChannel(channel)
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
            if (lock.isHeld) lock.release()
        }
    }

    companion object {
        private const val CHANNEL_ID = "deskpeer_host_session"
        private const val NOTIFICATION_ID = 4103
        private const val WAKE_LOCK_TAG = "DeskPeer:HostWakeLock"
        private const val WAKE_LOCK_TIMEOUT_MS = 30 * 60 * 1000L
        internal const val ACTION_DISCONNECT = "top.syngnat.deskpeer.HOST_DISCONNECT"
        private const val EXTRA_CONTROLLER_NAME = "controller_name"
        private const val EXTRA_MEDIA_PROJECTION = "media_projection"
        private const val EXTRA_AUDIO_CAPTURE = "audio_capture"
        private const val EXTRA_STANDBY = "standby"
        private const val EXTRA_PROMOTION_SEQ = "promotion_seq"

        private val stateLock = Any()
        private var startPending = false
        private var stopPending = false
        private val promoSeqGen = AtomicLong(1L)
        private val pendingPromotions = ConcurrentHashMap<Long, CompletableDeferred<Boolean>>()

        fun start(
            context: Context,
            controllerName: String = "",
            mediaProjection: Boolean = false,
            audioCapture: Boolean = false,
            standby: Boolean = false,
        ) {
            startInternal(context, controllerName, mediaProjection, audioCapture, standby, promoSeq = 0L)
        }

        /**
         * Starts [HostForegroundService] and suspends until `startForeground(...)` has completed
         * with the requested service type (critical on Android 14+ before invoking
         * `MediaProjectionManager.getMediaProjection`).
         */
        suspend fun startAndAwait(
            context: Context,
            controllerName: String = "",
            mediaProjection: Boolean = false,
            audioCapture: Boolean = false,
            standby: Boolean = false,
            timeoutMs: Long = 4_000L,
        ): Boolean {
            val seq = promoSeqGen.getAndIncrement()
            val deferred = CompletableDeferred<Boolean>()
            pendingPromotions[seq] = deferred
            val launched = startInternal(context, controllerName, mediaProjection, audioCapture, standby, promoSeq = seq)
            if (!launched) {
                pendingPromotions.remove(seq)
                deferred.complete(false)
                return false
            }
            return try {
                withTimeoutOrNull(timeoutMs) { deferred.await() } ?: false
            } finally {
                pendingPromotions.remove(seq)
            }
        }

        private fun startInternal(
            context: Context,
            controllerName: String,
            mediaProjection: Boolean,
            audioCapture: Boolean,
            standby: Boolean,
            promoSeq: Long,
        ): Boolean {
            val appContext = context.applicationContext
            val intent = Intent(appContext, HostForegroundService::class.java).apply {
                putExtra(EXTRA_CONTROLLER_NAME, controllerName)
                putExtra(EXTRA_MEDIA_PROJECTION, mediaProjection)
                putExtra(EXTRA_AUDIO_CAPTURE, audioCapture)
                putExtra(EXTRA_STANDBY, standby)
                if (promoSeq != 0L) putExtra(EXTRA_PROMOTION_SEQ, promoSeq)
            }
            synchronized(stateLock) {
                stopPending = false
                startPending = true
            }
            return runCatching {
                ContextCompat.startForegroundService(appContext, intent)
                true
            }.getOrElse {
                synchronized(stateLock) { startPending = false }
                false
            }
        }

        private fun completePromotion(seq: Long, success: Boolean) {
            if (seq == 0L) return
            pendingPromotions.remove(seq)?.complete(success)
        }

        private fun failAllPendingPromotions() {
            val keys = pendingPromotions.keys.toList()
            keys.forEach { k -> pendingPromotions.remove(k)?.complete(false) }
        }

        fun stop(context: Context) {
            failAllPendingPromotions()
            val appContext = context.applicationContext
            val shouldStopImmediately = synchronized(stateLock) {
                stopPending = true
                !startPending
            }
            if (shouldStopImmediately) {
                runCatching {
                    appContext.stopService(Intent(appContext, HostForegroundService::class.java))
                }
            }
        }
    }
}
