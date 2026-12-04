package top.syngnat.deskpeer.core.update

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import okhttp3.Call
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Coordinates single-flight update download jobs, per-download cancellation flags,
 * active OkHttp call cancellation, and serialized idle cache cleanup.
 */
internal class UpdateDownloadCoordinator(
    private val scope: CoroutineScope,
    val operationMutex: Mutex = Mutex(),
) {
    private val controlLock = Any()
    private var activeDownloadJob: Job? = null
    private var activeDownloadCall: Call? = null
    private var activeCancelFlag: AtomicBoolean? = null

    fun activeJob(): Job? = synchronized(controlLock) { activeDownloadJob }

    fun startDownload(block: suspend (cancelFlag: AtomicBoolean) -> Unit): Job? {
        synchronized(controlLock) {
            if (activeDownloadJob?.isActive == true) return null
            val cancelFlag = AtomicBoolean(false)
            activeCancelFlag = cancelFlag
            val job = scope.launch {
                val myJob = coroutineContext[Job]
                try {
                    block(cancelFlag)
                } finally {
                    synchronized(controlLock) {
                        if (activeDownloadJob === myJob) {
                            activeDownloadJob = null
                        }
                        if (activeCancelFlag === cancelFlag) {
                            activeCancelFlag = null
                            activeDownloadCall = null
                        }
                    }
                }
            }
            activeDownloadJob = job
            return job
        }
    }

    fun registerDirectCancelFlag(): AtomicBoolean {
        val flag = AtomicBoolean(false)
        synchronized(controlLock) {
            activeCancelFlag = flag
        }
        return flag
    }

    fun unregisterDirectCancelFlag(flag: AtomicBoolean) {
        synchronized(controlLock) {
            if (activeCancelFlag === flag) {
                activeCancelFlag = null
                activeDownloadCall = null
            }
        }
    }

    fun registerCall(cancelFlag: AtomicBoolean, call: Call?) {
        var cancelImmediately = false
        synchronized(controlLock) {
            if (call != null && cancelFlag.get()) {
                cancelImmediately = true
            } else if (activeCancelFlag === cancelFlag) {
                activeDownloadCall = call
            }
        }
        if (cancelImmediately) {
            call?.cancel()
        }
    }

    fun cancelDownload(onIdleCleanup: (suspend () -> Unit)? = null) {
        val jobToCancel: Job?
        val callToCancel: Call?
        val flagToCancel: AtomicBoolean?
        synchronized(controlLock) {
            jobToCancel = activeDownloadJob
            callToCancel = activeDownloadCall
            flagToCancel = activeCancelFlag
            activeDownloadJob = null
            activeDownloadCall = null
            activeCancelFlag = null
        }
        flagToCancel?.set(true)
        callToCancel?.cancel()
        jobToCancel?.cancel()
        if (jobToCancel == null && onIdleCleanup != null) {
            scope.launch(Dispatchers.IO) {
                operationMutex.withLock {
                    onIdleCleanup()
                }
            }
        }
    }
}
