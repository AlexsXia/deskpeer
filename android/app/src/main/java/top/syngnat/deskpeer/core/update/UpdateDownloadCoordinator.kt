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
 * concurrent active OkHttp call cancellation, and serialized idle cache cleanup.
 */
internal class UpdateDownloadCoordinator(
    private val scope: CoroutineScope,
    val operationMutex: Mutex = Mutex(),
) {
    private val controlLock = Any()
    private var activeDownloadJob: Job? = null
    private val activeDownloadCalls = linkedSetOf<Call>()
    private var activeCancelFlag: AtomicBoolean? = null

    fun activeJob(): Job? = synchronized(controlLock) { activeDownloadJob }

    fun startDownload(block: suspend (cancelFlag: AtomicBoolean) -> Unit): Job? {
        synchronized(controlLock) {
            if (activeDownloadJob?.isActive == true) return null
            val cancelFlag = AtomicBoolean(false)
            activeCancelFlag = cancelFlag
            activeDownloadCalls.clear()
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
                            activeDownloadCalls.clear()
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
            activeDownloadCalls.clear()
        }
        return flag
    }

    fun unregisterDirectCancelFlag(flag: AtomicBoolean) {
        synchronized(controlLock) {
            if (activeCancelFlag === flag) {
                activeCancelFlag = null
                activeDownloadCalls.clear()
            }
        }
    }

    fun registerCall(cancelFlag: AtomicBoolean, call: Call?) {
        var cancelImmediately = false
        synchronized(controlLock) {
            if (call == null) {
                if (activeCancelFlag === cancelFlag) {
                    activeDownloadCalls.clear()
                }
            } else if (cancelFlag.get()) {
                cancelImmediately = true
            } else if (activeCancelFlag === cancelFlag) {
                activeDownloadCalls.add(call)
            }
        }
        if (cancelImmediately) {
            call?.cancel()
        }
    }

    fun unregisterCall(cancelFlag: AtomicBoolean, call: Call?) {
        if (call == null) return
        synchronized(controlLock) {
            if (activeCancelFlag === cancelFlag) {
                activeDownloadCalls.remove(call)
            }
        }
    }

    fun cancelDownload(onIdleCleanup: (suspend () -> Unit)? = null) {
        val jobToCancel: Job?
        val callsToCancel: List<Call>
        val flagToCancel: AtomicBoolean?
        synchronized(controlLock) {
            jobToCancel = activeDownloadJob
            callsToCancel = activeDownloadCalls.toList()
            flagToCancel = activeCancelFlag
            activeDownloadJob = null
            activeDownloadCalls.clear()
            activeCancelFlag = null
        }
        flagToCancel?.set(true)
        callsToCancel.forEach { it.cancel() }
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
