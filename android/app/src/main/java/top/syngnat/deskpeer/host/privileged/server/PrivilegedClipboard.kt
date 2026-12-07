package top.syngnat.deskpeer.host.privileged.server

import android.content.ClipData
import android.os.IBinder

/**
 * Reflection wrapper around `android.content.IClipboard` allowing UID 2000
 * (`shell`) and UID 0 (`root`) processes to read and write the system clipboard
 * even from the background across Android 8–16 (API 26–36) signature variants.
 */
class PrivilegedClipboard(private val packageName: String = "com.android.shell") {

    fun getText(): String? = runCatching {
        val service = getClipboardService() ?: return null
        val methods = service.javaClass.methods.filter { it.name == "getPrimaryClip" }
        for (method in methods.sortedByDescending { it.parameterTypes.size }) {
            val args = buildArgs(method.parameterTypes, clip = null) ?: continue
            val clip = runCatching { method.invoke(service, *args) as? ClipData }.getOrNull()
            if (clip != null && clip.itemCount > 0) {
                return clip.getItemAt(0)?.text?.toString()
            }
        }
        null
    }.getOrNull()

    fun setText(text: String): Boolean = runCatching {
        val service = getClipboardService() ?: return false
        val clip = ClipData.newPlainText("DeskPeer", text)
        val methods = service.javaClass.methods.filter { it.name == "setPrimaryClip" }
        for (method in methods.sortedByDescending { it.parameterTypes.size }) {
            val args = buildArgs(method.parameterTypes, clip = clip) ?: continue
            val ok = runCatching {
                method.invoke(service, *args)
                true
            }.getOrDefault(false)
            if (ok) return true
        }
        false
    }.getOrDefault(false)

    private fun buildArgs(paramTypes: Array<Class<*>>, clip: ClipData?): Array<Any?>? {
        var stringIdx = 0
        var intIdx = 0
        return Array(paramTypes.size) { idx ->
            val p = paramTypes[idx]
            when {
                p == ClipData::class.java -> clip ?: return null
                p == String::class.java -> {
                    val v = if (stringIdx == 0) packageName else null
                    stringIdx++
                    v
                }
                p == Int::class.javaPrimitiveType || p == Integer::class.java -> {
                    val v = if (intIdx == 0) 0 else 0 // userId = 0, deviceId = 0
                    intIdx++
                    v
                }
                p == Boolean::class.javaPrimitiveType || p == java.lang.Boolean::class.java -> false
                else -> return null
            }
        }
    }

    private fun getClipboardService(): Any? = runCatching {
        val sm = Class.forName("android.os.ServiceManager")
        val binder = sm.getMethod("getService", String::class.java).invoke(null, "clipboard") as? IBinder ?: return null
        val stub = Class.forName("android.content.IClipboard\$Stub")
        stub.getMethod("asInterface", IBinder::class.java).invoke(null, binder)
    }.getOrNull()
}
