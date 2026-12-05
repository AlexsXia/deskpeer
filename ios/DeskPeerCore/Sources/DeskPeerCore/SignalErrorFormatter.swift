import Foundation

public enum SignalErrorFormatter {
    public static func format(_ raw: String?) -> String {
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if trimmed.isEmpty {
            return CoreL10n.t("信令服务返回错误")
        }
        let lower = trimmed.lowercased()
        if lower == "target device is offline" {
            return CoreL10n.t("目标设备当前未连接到信令服务器，请检查目标电脑的网络、代理设置或 DeskPeer 运行状态。")
        }
        if lower.contains("target device has no encryption key") ||
            lower.contains("target device is missing signing key") {
            return CoreL10n.t("目标设备的安全密钥为空或不完整，请重启对方电脑上的 DeskPeer 后重试连接。")
        }
        if lower.contains("dtls fingerprint") ||
            lower.contains("session security verification failed") ||
            lower.contains("missing signing key") {
            return CoreL10n.t("会话安全签名校验失败，请重启本机和目标电脑上的 DeskPeer 后重新连接。")
        }
        if lower.contains("identity is incomplete") ||
            lower.contains("identity is corrupted") ||
            lower.contains("decode identity") ||
            lower.contains("invalid ed25519 private key") ||
            lower.contains("invalid x25519 private key") ||
            lower.contains("identity is required") {
            return CoreL10n.t("本机身份密钥为空或已损坏，重启 DeskPeer 即可自动重建；如仍异常，请退出账号后重新登录。")
        }
        if lower.contains("remote device authentication expired") {
            return CoreL10n.t("目标设备登录凭证已过期，请在目标电脑上重新登录 DeskPeer 后再连接。")
        }
        return trimmed
    }
}
