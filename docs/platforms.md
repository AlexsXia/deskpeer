# macOS 与 Linux 平台后端

状态：代码已实现；Linux 已通过交叉构建和 ONIE 纯逻辑测试。macOS 的 CGO 后端尚未在 Mac 上编译，也未在 macOS/Linux 真机完成输入、采集、音频和权限验收。Windows 仍是唯一完成真实端到端会话验收的平台。仓库 CI 会在 `macos-latest` 上以 CGO 编译 macOS 后端，并在 `ubuntu-latest` 上执行纯逻辑测试。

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
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -o dist/deskpeer-agent-darwin-arm64 ./cmd/deskpeer-agent
CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -o dist/deskpeer-agent-darwin-amd64 ./cmd/deskpeer-agent
```

`CGO_ENABLED=0 GOOS=darwin` 只用于无 Mac 环境的构建骨架/占位检查，不包含 CaptureKit/CGEvent 真实后端。

### 权限

首次运行需在“系统设置 -> 隐私与安全性”授予：

- 屏幕录制：ScreenCaptureKit 截图。
- 辅助功能：CGEvent 键鼠注入。
- 麦克风：麦克风采集。

### 声音

当前使用 FFmpeg AVFoundation 后端：

```sh
brew install ffmpeg
```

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

- macOS：ScreenCaptureKit 画面、CGEvent 鼠标/键盘/Unicode、三处隐私权限、麦克风和 BlackHole 系统声音、pbcopy/pbpaste PNG。
- Linux X11：Xinerama 双屏、XTEST 鼠标/键盘、xclip 文本和 PNG、PulseAudio monitor 系统声音。
- Linux Wayland：grim 或 gnome-screenshot/spectacle 截图、ydotool/ydotoold 输入、wl-clipboard、显式屏幕尺寸。
- 两端均需补：断网重连、2 小时稳定性、真实文件传输和 P2P/TURN 双路径。
