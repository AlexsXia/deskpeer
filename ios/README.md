# DeskPeer iOS 控制端

原生 SwiftUI + WebRTC (Metal 渲染) iOS 控制端，与桌面端 / Android 控制端共用同一套信令协议、Ed25519/X25519 加密认证与 P2P-first / 手动 ONIE TURN 媒体通道。

## 自签安装（无需开发者付费证书）

Release 页面提供**未签名安装包** `deskpeer-ios-<version>-unsigned.ipa`，用户下载后可用自己的个人 Apple ID 免费自签安装（7 天有效期，到期自动/手动续签）：

- **Sideloadly**（Windows / macOS）：连接 iPhone，拖入 `.ipa`，填入个人 Apple ID 完成签名安装。
- **AltStore / SideStore**：在 iPhone 本地或同一局域网直接导入 `.ipa` 并使用个人 Apple ID 签名，支持后台自动续签。
- **TrollStore**（兼容设备）：直接导入 `.ipa` 永久签名安装。

首次打开前请前往 iPhone **设置 -> 通用 -> VPN 与设备管理** 信任对应的个人 Apple ID 开发者证书。

## 本地开发与构建未签名 IPA

需要安装完整 `Xcode`（含 `iphoneos` SDK）与 `xcodegen`：

```sh
# 1. 运行核心协议/加密单元测试（macOS 命令行工具链即可运行）
cd ios/DeskPeerCore && swift test

# 2. 生成工程并打出未签名 IPA（输出至 out/deskpeer-ios-<version>-unsigned.ipa）
brew install xcodegen
./ios/scripts/build-unsigned-ipa.sh
```
