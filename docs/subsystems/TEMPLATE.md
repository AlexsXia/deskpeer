# <子系统名>

## 职责与边界

- 负责：
- 不负责：

## 真源

- 类型/接口：
- 配置/状态文件：
- 唯一写入点：

## 运行时路径

```text
控制端入口（桌面 MyGo / Android / iOS）
  -> 信令 / REST（deskpeer-server）或直连 / TURN
  -> WebRTC / SCTP / 媒体链路
  -> 被控端（deskpeer-agent / deskpeer-service）
  -> OS 采集 / 输入注入 / 剪贴板 / 文件 / 隐私黑屏副作用
```

## 状态与不变量

- 不变量：

## 失败语义

- 读/解码失败：
- 信令/连接失败：
- 取消/超时：
- 降级/回退：

## 验证

```bash
# Go
# Android / iOS（如适用）
# 构建/真机
```

## 已知边界 / 未确认

- 未确认：
