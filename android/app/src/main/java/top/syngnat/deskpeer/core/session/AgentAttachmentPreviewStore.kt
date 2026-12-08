package top.syngnat.deskpeer.core.session

import java.util.LinkedHashMap

/**
 * Bounded in-memory cache of recently uploaded or attached image bytes so
 * Compose pending strips and sent user bubbles can render inline thumbnails
 * and open full-screen image previews without re-fetching from the host.
 */
object AgentAttachmentPreviewStore {
    private const val MAX_ENTRIES = 32

    private val lock = Any()
    private val cache = object : LinkedHashMap<String, ByteArray>(MAX_ENTRIES + 1, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, ByteArray>?): Boolean =
            size > MAX_ENTRIES
    }

    fun put(id: String, bytes: ByteArray) {
        val key = id.trim()
        if (key.isEmpty() || bytes.isEmpty()) return
        synchronized(lock) {
            cache[key] = bytes
        }
    }

    fun get(id: String): ByteArray? {
        val key = id.trim()
        if (key.isEmpty()) return null
        synchronized(lock) {
            return cache[key]
        }
    }

    fun remove(id: String) {
        val key = id.trim()
        if (key.isEmpty()) return
        synchronized(lock) {
            cache.remove(key)
        }
    }
}
