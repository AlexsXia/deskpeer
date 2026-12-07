package top.syngnat.deskpeer.host.core

data class HostBackendSelection(
    val backend: AndroidHostBackend?,
    val mode: HostMode?,
    val transport: PrivilegedTransport,
    val fallbackReason: String? = null,
)

/**
 * Selects the active [AndroidHostBackend] according to user [HostBackendPreference].
 * Keeps M2 decoupled from M3 (`host.privileged.*`) via [privilegedBackendFactory].
 */
class HostBackendSelector(
    private val rootlessBackendFactory: () -> AndroidHostBackend,
    private val privilegedBackendFactory: (() -> AndroidHostBackend?)? = null,
) {
    fun select(preference: HostBackendPreference): HostBackendSelection = when (preference) {
        HostBackendPreference.ROOTLESS_ONLY -> {
            val rootless = rootlessBackendFactory()
            HostBackendSelection(
                backend = rootless,
                mode = rootless.mode,
                transport = PrivilegedTransport.NONE,
            )
        }

        HostBackendPreference.PRIVILEGED_ONLY -> {
            val privileged = runCatching { privilegedBackendFactory?.invoke() }.getOrNull()
            if (privileged != null && privileged.isReady()) {
                HostBackendSelection(
                    backend = privileged,
                    mode = privileged.mode,
                    transport = privileged.transport,
                )
            } else {
                HostBackendSelection(
                    backend = null,
                    mode = null,
                    transport = PrivilegedTransport.NONE,
                    fallbackReason = "privileged_backend_unavailable",
                )
            }
        }

        HostBackendPreference.AUTO -> {
            val privileged = runCatching { privilegedBackendFactory?.invoke() }.getOrNull()
            if (privileged != null && privileged.isReady()) {
                HostBackendSelection(
                    backend = privileged,
                    mode = privileged.mode,
                    transport = privileged.transport,
                )
            } else {
                val rootless = rootlessBackendFactory()
                HostBackendSelection(
                    backend = rootless,
                    mode = rootless.mode,
                    transport = PrivilegedTransport.NONE,
                    fallbackReason = if (privilegedBackendFactory == null) null else "privileged_not_ready",
                )
            }
        }
    }
}
