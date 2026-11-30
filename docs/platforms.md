# macOS 与 Linux 平台后端

状态：代码已实现；Linux 已通过交叉构建和 ONIE 纯逻辑测试。macOS 的 CGO 后端已在 Apple Silicon Mac 上编译，ScreenCaptureKit/AVFoundation 采集、CGEvent 输入和权限诊断已做本机验证；真实跨机 P2P/TURN 会话仍在验收。Windows 仍是唯一完成完整真实端到端会话验收的平台。仓库 CI 会在 `macos-latest` 上以 CGO 编译 macOS 后端，并在 `ubuntu-latest` 上执行纯逻辑测试。

## Linux

### 屏幕

- X11：通过 `kbinani/screenshot` 的 Xinerama/X11 后端枚举显示器并截图。
- Wayland：优先 `grim`（wlroots 系）按选中显示器区域截图；没有 `grim` 时回退 `gnome-screenshot` 或 `spectacle` 全屏截图，再按显示器几何裁剪。上述工具都不可用时，`kbinani/screenshot` 仍会尝试 Screenshot portal，但可能每次授权，适合诊断而非持续采集。

```sh
sudo apt install grim
# 或
sudo apt install gnome-screenshot spectacle
```

- 多显示器输入：Agent 先把当前选中显示器的归一化坐标映射到虚拟桌面，再交给平台注入器。

### 输入

X11 默认使用 XTEST：

- 鼠标移动、左/右/中键、滚轮。
- HID 物理键码映射为 X11 keysym，普通按键不依赖 xdotool。
- Unicode 文本若无法由 ASCII 键位映射，则调用 `xdotool type`；需安装 `xdotool`。

Wayland 使用 `ydotool`：

```sh
sudo apt install ydotool
sudo systemctl enable --now ydotoold
# ydotoold 需要访问 /dev/uinput
```

也可以强制选择后端：

```sh
DESKPEER_LINUX_INPUT=x11      # X11 / XWayland
DESKPEER_LINUX_INPUT=ydotool  # Wayland
```

Wayland 下若无法从 XWayland/环境变量得到屏幕尺寸，显式设置：

```sh
DESKPEER_WAYLAND_SCREEN_WIDTH=2560
DESKPEER_WAYLAND_SCREEN_HEIGHT=1440
# 或显式多屏：x,y,w,h;x,y,w,h
DESKPEER_WAYLAND_MONITORS="0,0,2560,1440;2560,0,1920,1080"
```

### Attended 本地确认

- Windows：`MessageBoxTimeoutW`，默认 No，30 秒超时。
- Linux：`zenity --question`；安装：`sudo apt install zenity`。
- macOS：系统 `osascript` 对话框，默认 Reject，30 秒超时。
- `DESKPEER_AUTO_APPROVE_ATTENDED=1` 只用于 headless/CI；正常设备不要设置。

### 剪贴板

- Wayland：`wl-copy` / `wl-paste`，文本和 `image/png`。
- X11：`xclip`，文本和 `image/png`。

```sh
# Wayland
sudo apt install wl-clipboard
# X11
sudo apt install xclip
```

### 音频

使用 PulseAudio/PipeWire 兼容接口：

```sh
sudo apt install pulseaudio-utils   # parec, paplay, pactl
```

- 麦克风：默认 source。
- 系统声音：默认 sink 的 `.monitor` source。
- 播放：`paplay --raw --format=s16le --rate=48000 --channels=2`。

### 登录自启

`deskpeer-agent autostart install --config <path>` 写入 `~/.config/systemd/user/deskpeer-agent.service`，然后执行 `systemctl --user daemon-reload` 和 `enable --now`。需要可用的 systemd user session；无桌面的服务器需先登录用户会话。

## macOS

### 构建

macOS 平台真实后端需要 CGO、Xcode Command Line Tools 和 macOS 13+：

```sh
go run ./cmd/deskpeer-buildprep
go tool mygo build -skip-dmg -sign "GoNavi Dev Signing"
# 或自动选择本机可用的开发签名：
make mac-dev

# 热重载同样必须固定签名，否则每次重建都会重新申请 TCC 权限：
make mac-dev-run
```

视频主链路需要 FFmpeg 的 AVFoundation 采集和 VideoToolbox 编码：

```sh
brew install ffmpeg
```

`cmd/deskpeer-buildprep` 会生成 `resources/darwin-<arch>/DeskPeerAgent.app`，其中包含：

- `Contents/Info.plist`：固定 bundle ID `top.syngnat.deskpeer.agent` 和屏幕/麦克风用途说明。
- `Contents/MacOS/deskpeer-agent`：使用 CGO 构建的 ScreenCaptureKit/CGEvent 后端。
- 麦克风 entitlement：`com.apple.security.device.audio-input`。

最终 `DeskPeer.app/Contents/Resources/DeskPeerAgent.app` 由 MyGo 一起签名。`CGO_ENABLED=0 GOOS=darwin` 只用于无 Mac 环境的构建骨架/占位检查，不包含 CaptureKit/CGEvent 真实后端。

**开发签名很重要**：macOS TCC 把权限绑定到代码签名，ad-hoc 或每次重建都改变签名会让已授权项失效。`mygo dev` 在没有 Apple Development 证书时会回退到 ad-hoc，并明确警告“macOS asks again for its permissions ... after each build”。开发时固定使用同一个证书（例如 `GoNavi Dev Signing` 或本机 Apple Development）；正式分发必须使用 Developer ID 并完成 notarization。

另外，Agent 启动时只做权限状态预检，不再实际抓屏；实际抓屏只发生在你点击“请求授权/重新检查”或开始远程会话时，避免启动和热重载时无意义地触发 TCC。

### 权限

首次运行需在“系统设置 -> 隐私与安全性”授予：

- 屏幕录制：ScreenCaptureKit 截图。
- 辅助功能：CGEvent 键鼠注入。
- 麦克风：麦克风采集。

DeskPeer 的“本机”页有 **macOS 权限** 卡片，显示 Screen Recording、Accessibility 和 Microphone 的当前状态，并提供“请求授权 / 重新检查 / 对应设置页”按钮。权限状态由 Agent 写入：

```text
~/Library/Application Support/DeskPeer/permission-status.json
```

修改权限后必须退出并重新打开 DeskPeer。若同一台 Mac 上同时出现 `DeskPeer` 和 `DeskPeer Agent`，以实际发起采集的进程为准：当前客户端托管的 Agent 由 DeskPeer 启动，通常授权 `DeskPeer` 即可；通过 LaunchAgent 独立启动时授权 `DeskPeer Agent`。两者都保持允许最稳妥。

可独立运行诊断：

```sh
build/darwin-arm64/DeskPeer.app/Contents/Resources/DeskPeerAgent.app/Contents/MacOS/deskpeer-agent \
  doctor --json --input --capture-file /tmp/deskpeer-capture.png
```

诊断会输出权限、显示器数量、实际采集尺寸/是否黑屏、输入注入结果和 FFmpeg 编码器检测。`--request` 会请求权限；`--write-status` 可指定报告路径。

### 声音

当前使用 FFmpeg AVFoundation 后端：

```sh
brew install ffmpeg
```

DeskPeer 会额外查找 `/opt/homebrew/bin/ffmpeg`、`/usr/local/bin/ffmpeg` 和 `/opt/local/bin/ffmpeg`，因此从 Finder 启动时不必依赖 shell 的 `PATH`。macOS 屏幕主链路已与 Windows 对齐为 `avfoundation + h264_videotoolbox + H.264 RTP`；FFmpeg 缺失、编码器启动失败或 8 秒内没有首帧时，自动回退到 `screen` DataChannel 的 JPEG。系统声音仍需 FFmpeg/AVFoundation 与 BlackHole 等虚拟设备。

- 麦克风设备索引默认 `:0`，可用 `DESKPEER_DARWIN_MIC_INPUT` 覆盖。
- macOS 不允许普通进程直接采集系统混音；需安装 BlackHole 等虚拟音频设备，并把其 AVFoundation 设备索引写入：

```sh
DESKPEER_DARWIN_SYSTEM_AUDIO_INPUT=2
```

### 剪贴板

- 文本：系统自带 `pbcopy` / `pbpaste`。
- PNG：通过系统自带 `osascript` 写入/读取 `«class PNGf»`。

### 登录自启

`deskpeer-agent autostart install --config <path>` 写入 `~/Library/LaunchAgents/top.syngnat.deskpeer.agent.plist`，通过 `launchctl bootstrap gui/$UID` 加载。真实登录启动待 Mac 真机验收。

## 真机验收清单

- macOS：ScreenCaptureKit 画面、CGEvent 鼠标/键盘/Unicode、三处隐私权限、麦克风和 BlackHole 系统声音、pbcopy/pbpaste PNG、固定开发签名后的 TCC 复授权、`DeskPeerAgent.app` helper 签名与 entitlements、真实跨机 P2P/TURN 会话。
- Linux X11：Xinerama 双屏、XTEST 鼠标/键盘、xclip 文本和 PNG、PulseAudio monitor 系统声音。
- Linux Wayland：grim 或 gnome-screenshot/spectacle 截图、ydotool/ydotoold 输入、wl-clipboard、显式屏幕尺寸。
- 两端均需补：断网重连、2 小时稳定性、真实文件传输和 P2P/TURN 双路径。
