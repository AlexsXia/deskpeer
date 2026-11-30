package top.syngnat.deskpeer.core.update

internal fun selectAndroidApkName(assetNames: List<String>, primaryAbi: String): String? {
    if (primaryAbi == "arm64-v8a") {
        assetNames.firstOrNull { it.endsWith("-arm64-v8a.apk") }?.let { return it }
    }
    return assetNames.firstOrNull { it.endsWith("-universal.apk") }
}
