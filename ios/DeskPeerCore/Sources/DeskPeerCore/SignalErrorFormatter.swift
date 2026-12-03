import Foundation

public enum SignalErrorFormatter {
    public static func format(_ raw: String?) -> String {
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if trimmed.isEmpty {
            return "信令服务返回错误"
        }
        if trimmed.lowercased() == "target device is offline" {
            return "目标设备当前未连接到信令服务器，请检查目标电脑的网络、代理设置或 DeskPeer 运行状态。"
        }
        return trimmed
    }
}
