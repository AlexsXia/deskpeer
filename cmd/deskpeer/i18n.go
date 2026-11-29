package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var zhHansMessages = map[string]string{
	"Language":      "语言",
	"Follow system": "跟随系统",
	"Appearance":    "外观",
	"Light":         "浅色",
	"Dark":          "深色",
	"Choose how DeskPeer looks on this computer.": "选择 DeskPeer 在此电脑上的界面外观。",
	"Enabled":             "已开启",
	"Disabled":            "未开启",
	"Sign in & workspace": "登录与工作区",
	"Local host":          "本机状态",
	"Sign in to DeskPeer": "登录 DeskPeer",
	"Connect to your registered computers, or share this PC with your other devices.": "连接你的已注册设备，或将本机加入你的远程设备网络。",
	"Sign in to manage this PC":   "登录后管理本机",
	"This computer":               "本机信息",
	"Device name":                 "设备名称",
	"Client version":              "客户端版本",
	"Operating system":            "操作系统",
	"Architecture":                "处理器架构",
	"Configure unattended access": "配置无人值守 PIN",
	"Local Agent readiness":       "本机被控准备情况",
	"This PC readiness":           "本机远控准备情况",
	"Local sharing":               "本机分享",
	"Unavailable":                 "不可用",
	"Starting":                    "启动中",
	"Ready":                       "已就绪",
	"Syncing":                     "同步中",
	"Account changed":             "账号已变化",
	"DeskPeer could not start local sharing on this PC.":                                 "DeskPeer 无法在本机启动分享服务。",
	"DeskPeer is preparing this PC for remote access.":                                   "DeskPeer 正在准备本机远控。",
	"Restart DeskPeer to reconnect this PC to the current account.":                      "请重新登录 DeskPeer，将本机连接到当前账号。",
	"This PC is connecting to your account.":                                             "本机正在连接你的账号。",
	"This PC is available from your other devices and remote codes.":                     "本机可通过你的其他设备或远控码访问。",
	"Ready for remote access from your other devices or a remote code.":                  "已就绪，可使用你的其他设备或远控码访问本机。",
	"Unattended PIN allows trusted controllers to connect without local popup approval.": "开启无人值守 PIN 后，受信任的控制端可通过加密验证直接连接，无需本地弹窗确认。",
	"Search devices":      "搜索设备",
	"Search devices…":     "搜索设备名、系统或 ID…",
	"Clear search":        "清空搜索",
	"No matching devices": "没有匹配的设备",
	"Try another keyword or clear the search filter.": "尝试更换关键词或清空搜索条件。",
	"Start remote session":                            "发起远程会话",
	"Attended (ask approval)":                         "有人值守（对方确认）",
	"Unattended (PIN)":                                "无人值守（PIN 验证）",
	"Remote user sees a local confirmation prompt for 30 seconds before media begins.": "连接请求到达后，对方电脑会弹出本地确认框，同意后开始传输画面与键鼠控制。",
	"Encrypts the unattended PIN to this device's X25519 key with no local prompt.":    "使用对方设备的 X25519 公钥加密 PIN 发送，验证通过后直接进入会话。",
	"Connect now":                      "立即连接",
	"Connection mode":                  "连接方式",
	"Attended":                         "有人值守",
	"Unattended":                       "无人值守 PIN",
	"Enter the 6-digit unattended PIN": "输入远端设备 6 位无人值守 PIN",
	"Enter a 6-digit PIN":              "输入 6 位 PIN",
	"Encrypts the unattended PIN to the target device's X25519 key with no local prompt.": "使用目标设备的 X25519 公钥加密 PIN，无需对方手动确认。",
	"No remote devices yet": "暂无远端设备",
	"Install DeskPeer and sign in with the same account on another computer to control it from here in one click.": "在另一台电脑安装并登录同一 DeskPeer 账号后，即可在这里一键发起远程控制。",
	"Refresh devices": "刷新设备列表",
	"Ready for remote access from your other devices signed in to this account.": "已就绪，可使用同一账号在其他电脑远程控制本机。",
	"Unattended settings": "无人值守设置",
	"P2P first · E2EE":    "P2P 优先 · 端到端加密",
	"Device details":      "设备详情",
	"Local PC":            "本机",
	"P2P first · TURN fallback · End-to-end encrypted":             "P2P 优先 · TURN 兜底 · 端到端加密",
	"Manage appearance, language, unattended access, and updates.": "管理外观主题、界面语言、无人值守访问与版本更新。",
	"Follow Windows system theme or choose manually.":              "默认跟随 Windows 系统深浅色，也可手动指定。",
	"Choose your preferred interface language.":                    "选择你习惯的界面显示语言。",
	"Platform":                  "平台",
	"Ed25519 · DTLS-SRTP":       "Ed25519 · DTLS-SRTP",
	"Appearance & language":     "外观与语言",
	"Display language":          "界面语言",
	"Window & tray":             "窗口与系统托盘",
	"About & updates":           "关于与更新",
	"Version":                   "版本",
	"My devices":                "我的设备",
	"Current account":           "当前账号",
	"This PC":                   "本机",
	"Remote devices":            "远端设备",
	"This PC is registered":     "本机已注册",
	"How to connect to this PC": "如何让其他设备控制本机",
	"Copy Device ID":            "复制设备 ID",
	"Copied":                    "已复制",
	"Copy failed":               "复制失败",
	"This is the computer you are currently using. DeskPeer does not start a self-control session to the same PC.":     "这是你当前正在使用的电脑，无需自己远控自己。",
	"1. Keep deskpeer-agent (or DeskPeerService) running on this PC so it can accept incoming sessions.":               "1. 在本机保持运行 deskpeer-agent（或已安装的 DeskPeerService 服务）以接收远端连接；当前的 DeskPeer.exe 仅负责控制端与设备管理。",
	"2. Open DeskPeer on another computer with the same account, then select this PC from the device list to connect.": "2. 在另一台电脑登录同一个账号，在设备列表里选中本机即可发起远程控制。",
	"To control another computer from here, register that computer under the same account and click Refresh.":          "如果你想用本机去控制另一台电脑，请在对方电脑上登录同一账号并注册设备，然后点击右上角「刷新」。",
	"Back to devices": "返回设备列表",
	"Back to sign in": "返回登录",
	"Direct P2P preferred, private TURN fallback only when needed.":     "优先点对点直连，仅在无法穿透时走私有 TURN 中继。",
	"Protected by end-to-end DTLS encryption and device identity keys.": "媒体与输入通道全程端到端加密，受设备公钥指纹保护。",
	"Guest mode":               "访客模式",
	"Not signed in":            "未登录",
	"Sign in to continue":      "登录后继续",
	"Check for updates":        "检查更新",
	"Update available: %s":     "发现新版本：%s",
	"YOUR PRIVATE REMOTE DESK": "你的私有远程桌面",
	"What do you want to do?":  "你想做什么？",
	"You can explore DeskPeer first. Sign-in is only required when you start controlling another computer or share this one.": "可以先浏览 DeskPeer；只有开始控制另一台电脑或分享本机时才需要登录。",
	"Control a computer": "控制一台电脑",
	"Open an encrypted session to a device on your DeskPeer account.": "通过加密会话连接你的 DeskPeer 设备。",
	"Sign in to control":  "登录并控制",
	"Share this computer": "分享本机",

	"Sign in to share": "登录并分享",
	"Accounts are created by an administrator on this DeskPeer server.": "账号由该 DeskPeer 服务器的管理员创建。",
	"Back":                  "返回",
	"← Back":                "← 返回",
	"PRIVATE REMOTE ACCESS": "私有远程访问",
	"Your desktop.":         "你的桌面。",
	"Your rules.":           "由你掌控。",
	"Direct, encrypted access to the computers you trust.":    "直接、加密地访问你信任的电脑。",
	"P2P when the network allows it":                          "网络允许时优先 P2P",
	"TURN relay as a private fallback":                        "必要时使用私有 TURN 中继",
	"Your session stays end-to-end encrypted":                 "会话始终保持端到端加密",
	"Self-hosted control plane":                               "自托管控制面",
	"SECURE SIGN-IN":                                          "安全登录",
	"Welcome back":                                            "欢迎回来",
	"Sign in to the DeskPeer workspace on this server.":       "登录到此服务器上的 DeskPeer 工作区。",
	"Sign in to choose a computer to control.":                "登录后选择要控制的电脑。",
	"Sign in to share this computer with your other devices.": "登录后将本机分享给你的其他设备。",
	"Unable to sign in":                                       "无法登录",
	"Email":                                                   "邮箱",
	"Password":                                                "密码",
	"Enter your password":                                     "输入密码",
	"Show":                                                    "显示",
	"Hide":                                                    "隐藏",
	"Show password":                                           "显示密码",
	"Hide password":                                           "隐藏密码",
	"Sign in":                                                 "登录",
	"Create account":                                          "创建账号",
	"Creating account…":                                       "正在创建账号…",
	"Create your DeskPeer account":                            "创建 DeskPeer 账号",
	"Create an account to connect your computers and share this PC.": "创建账号后即可连接电脑并分享本机。",
	"Confirm password":                                                   "确认密码",
	"Repeat your password":                                               "再次输入密码",
	"Unable to create account":                                           "无法创建账号",
	"Use at least 10 characters.":                                        "至少使用 10 个字符。",
	"Passwords do not match.":                                            "两次输入的密码不一致。",
	"Enter your password again.":                                         "请再次输入密码。",
	"Password must be at least 10 characters.":                           "密码至少需要 10 个字符。",
	"Sign in with the email and password you registered.":                "使用注册时的邮箱和密码登录。",
	"No invitation required. Create an account directly on this server.": "无需邀请，可直接在此服务器创建账号。",
	"Account access":                                                     "账号访问",
	"Invalid email or password.":                                         "邮箱或密码错误。",
	"This email is already registered.":                                  "该邮箱已注册。",
	"Enter a valid email address.":                                       "请输入有效的邮箱地址。",
	"Please use a permanent email address instead of a disposable one.":  "请使用长期可用的邮箱地址，不支持一次性邮箱。",
	"Registration is currently disabled.":                                "当前已关闭注册。",
	"Too many attempts. Please wait before trying again.":                "尝试次数过多，请稍后再试。",
	"Remote code is invalid or expired.":                                 "远控码无效或已过期。",
	"The remote PC is not available for sharing.":                        "远端电脑当前不可用于分享。",
	"Remote code":                "远控码",
	"Connect with a remote code": "使用远控码连接",
	"No DeskPeer account is required. The shared PC must approve the connection.": "无需 DeskPeer 账号；分享方需要在本机确认连接。",
	"Your account stays signed in while you use a remote code.":                   "使用远控码时不会退出当前账号。",
	"Enter the remote code.": "请输入远控码。",
	"9 digits. Input or paste is grouped automatically as 123 456 789.": "9 位数字，输入或粘贴后会自动按 3 位分组显示。",
	"Unable to connect": "无法连接",
	"The remote PC will show a local approval prompt before screen or input is shared.": "屏幕或输入开始传输前，远端电脑会弹出本地确认。",
	"Share this PC": "分享本机",
	"On another device, open Remote code and enter this temporary code.":                       "在另一台设备打开“远控码”，输入这个临时码。",
	"Start DeskPeer Agent on this PC to generate a share code.":                                "请在本机启动 DeskPeer Agent 以生成分享码。",
	"Remote code expired. Keep DeskPeer Agent running; a new code will refresh automatically.": "远控码已过期；请保持 DeskPeer Agent 运行，稍后会自动刷新新码。",
	"DeskPeer is preparing this PC for remote sharing...":                                      "DeskPeer 正在准备本机远控分享…",
	"Remote code expired. DeskPeer will refresh a new code automatically.":                     "远控码已过期；DeskPeer 会自动刷新新码。",
	"Expires at %s":      "有效期至 %s",
	"Copy code":          "复制远控码",
	"Remote code copied": "远控码已复制",
	"Signing in…":        "正在登录…",
	"Updates":            "更新",
	"Refresh":            "刷新",
	"Security":           "安全",
	"Settings":           "设置",
	"Remote access":      "远程访问",
	"Control another computer, or let another device connect to this PC.": "控制另一台电脑，或允许其他设备连接本机。",
	"Control another computer":                             "控制另一台电脑",
	"Open an encrypted session to a registered device.":    "通过加密会话连接已注册的设备。",
	"Let others connect to this PC":                        "允许其他设备连接本机",
	"Sign in and register this PC for your other devices.": "登录并注册本机，供你的其他设备访问。",
	"Connection status":                                    "连接状态",
	"State":                                                "状态",
	"Guest session":                                        "访客会话",
	"Server":                                               "服务器",
	"Transport policy":                                     "传输策略",
	"P2P first / TURN fallback":                            "P2P 优先 / TURN 兜底",
	"End-to-end encrypted":                                 "端到端加密",
	"Encryption":                                           "加密",
	"Use the account created by your administrator.":       "使用管理员创建的账号继续。",
	"Choose what the close button does.":                   "选择点击关闭按钮时的行为。",
	"Window close behavior":                                "窗口关闭行为",
	"When closing DeskPeer":                                "关闭 DeskPeer 时",
	"Minimize to tray":                                     "最小化到托盘",
	"Exit directly":                                        "直接退出",
	"DeskPeer keeps running in the background and can be reopened from the notification area.": "DeskPeer 会继续在后台运行，可从系统托盘重新打开。",
	"Closing DeskPeer quits it completely.":                                                    "关闭 DeskPeer 将完全退出应用。",
	"Open DeskPeer":                                                                            "打开 DeskPeer",
	"Quit DeskPeer":                                                                            "退出 DeskPeer",
	"Sign out":                                                                                 "退出登录",
	"Devices":                                                                                  "设备",
	"Choose a computer to connect to.":                                                         "选择要连接的电脑。",
	"No devices yet":                                                                           "还没有设备",
	"Sign in on another computer, or start DeskPeer Agent to share this PC.": "请在其他电脑登录，或启动本机 DeskPeer Agent 来分享这台电脑。",
	"Select a device": "选择设备",
	"Local Agent":     "本机 Agent",
	"Not installed":   "未安装",
	"Not registered":  "未注册",
	"Other account":   "其他账号",
	"Not available":   "不可用",
	"DeskPeer Agent is not installed on this PC.":                      "这台电脑未安装 DeskPeer Agent。",
	"Start DeskPeerService to let Agent register this PC.":             "启动 DeskPeerService 后，本机 Agent 会自动注册这台电脑。",
	"DeskPeer Agent is signed in with a different account.":            "本机 DeskPeer Agent 登录的是另一个账号。",
	"DeskPeer Agent is registered, but not available to this account.": "本机 DeskPeer Agent 已注册，但当前账号不可用。",
	"This PC is available through DeskPeer Agent.":                     "这台电脑已通过 DeskPeer Agent 自动注册，可被当前账号访问。",
	"Registered devices appear in the left panel.":                     "已注册设备会显示在左侧。",
	"Registered":                "已注册",
	"Device ID":                 "设备 ID",
	"Created":                   "创建时间",
	"Last seen":                 "最近在线",
	"Transport":                 "传输路径",
	"P2P first · TURN fallback": "P2P 优先 · TURN 兜底",
	"Connection":                "连接",
	"DeskPeer tries a direct path first, then falls back to the private TURN relay only when ICE cannot connect.": "DeskPeer 会优先尝试直连；只有在 ICE 无法建立连接时才回退到专用 TURN 中继。",
	"Use unattended PIN":     "使用无人值守 PIN",
	"Unattended PIN":         "无人值守 PIN",
	"Use exactly %d digits.": "请使用 %d 位数字。",
	"Connect":                "连接",
	"Connecting…":            "正在连接…",
	"Connect unattended":     "无人值守连接",
	"Session window open":    "会话窗口已打开",
	"Unattended access":      "无人值守访问",
	"The PIN is stored only on this PC as an Argon2id hash. A controller encrypts it to this device's X25519 key.": "PIN 只以 Argon2id 哈希保存在本机；控制端会用此设备的 X25519 公钥加密后发送。",
	"New unattended PIN":       "新的无人值守 PIN",
	"Show unattended PIN":      "显示无人值守 PIN",
	"Hide unattended PIN":      "隐藏无人值守 PIN",
	"Enable unattended access": "启用无人值守访问",
	"Disable":                  "禁用",
	"Close":                    "关闭",
	"Exactly %d digits.":       "正好 %d 位数字。",
	"Could not read the local unattended setting.":                         "无法读取本机无人值守设置。",
	"Unattended access is on for this PC's Agent.":                         "本机 Agent 的无人值守访问已开启。",
	"Unattended access is off for this PC's Agent.":                        "本机 Agent 的无人值守访问已关闭。",
	"Enter a %d-digit PIN before enabling unattended access.":              "启用无人值守访问前请输入 %d 位 PIN。",
	"Could not enable unattended access.":                                  "无法启用无人值守访问。",
	"Unattended access is on. This PC's Agent will require the PIN.":       "无人值守访问已开启，本机 Agent 将要求输入 PIN。",
	"Unattended access is on. DeskPeer will require the PIN.":              "无人值守访问已开启，DeskPeer 将要求输入 PIN。",
	"Unattended access enabled":                                            "无人值守访问已启用",
	"Could not disable unattended access.":                                 "无法关闭无人值守访问。",
	"Unattended access is off. The Agent will reject unattended requests.": "无人值守访问已关闭，Agent 将拒绝无人值守请求。",
	"Unattended access is off. DeskPeer will reject unattended requests.":  "无人值守访问已关闭，DeskPeer 将拒绝无人值守请求。",
	"Unattended access disabled":                                           "无人值守访问已禁用",
	"Select a device first.":                                               "请先选择设备。",
	"Enter the device's %d-digit unattended PIN.":                          "请输入该设备的 %d 位无人值守 PIN。",
	"This device has no encryption key. Re-register its DeskPeer Agent.":   "此设备没有加密密钥，请重新注册它的 DeskPeer Agent。",
	"This device has no encryption key. Sign in again on the target PC.":   "此设备没有加密密钥，请在目标电脑重新登录 DeskPeer。",
	"Preparing session…":                                                   "正在准备会话…",
	"Negotiating…":                                                         "正在协商…",
	"Negotiating unattended access…":                                       "正在协商无人值守访问…",
	"Waiting for remote approval…":                                         "等待远端确认…",
	"Session connecting":                                                   "会话连接中",
	"Session failed":                                                       "会话失败",
	"Disconnected":                                                         "已断开",
	"Signal lost; media may continue":                                      "信令中断，媒体可能仍在继续",
	"Control plane signal lost":                                            "控制面信令中断",
	"Accepted":                                                             "已接受",
	"Session declined":                                                     "会话被拒绝",
	"Closed by peer":                                                       "对方已关闭会话",
	"Screen":                                                               "屏幕",
	"DeskPeer Session":                                                     "DeskPeer 会话",
	"System sound":                                                         "系统声音",
	"Microphone":                                                           "麦克风",
	"on":                                                                   "开",
	"off":                                                                  "关",
	"Send file…":                                                           "发送文件…",
	"Disconnect":                                                           "断开连接",
	"Frame rate":                                                           "帧率",
	"Resolution":                                                           "分辨率",
	"Remote session active":                                                "远程控制进行中",
	"Another device is controlling this PC.":                               "另一台设备正在控制本机。",
	"Another device is controlling this PC. You can stop it here.":     "另一台设备正在控制本机，可在此立即断开。",
	"Another device is controlling this PC. Open DeskPeer to stop it.": "另一台设备正在控制本机。打开 DeskPeer 可断开控制。",
	"Remote session ended":                        "远程控制已结束",
	"Disconnecting remote session…":               "正在断开远程控制…",
	"Could not disconnect the remote controller.": "无法断开远程控制。",
	"Hardware H.264 RTP targets 60 fps. 120/240 fps requests are capped to keep latency low.": "硬件 H.264 RTP 默认目标 60 fps；120/240 fps 请求会自动限速以保持低延迟。",
	"JPEG fallback: %d fps · %dx%d":              "JPEG 回退：%d fps · %dx%d",
	"H.264 stream: %d fps · %dx%d":               "H.264 码流：%d fps · %dx%d",
	"H.264 RTP unavailable; using JPEG fallback": "H.264 RTP 不可用，已回退到 JPEG。",
	"H.264 decoding requires ffmpeg on this PC.": "本机需要 ffmpeg 才能解码 H.264。",
	"Could not start the H.264 decoder.":         "无法启动 H.264 解码器。",
	"H.264 decoder stopped: ":                    "H.264 解码器已停止：",
	"Direct P2P":                                 "P2P 直连",
	"TURN relay":                                 "TURN 中继",
	"Waiting for screen…":                        "等待画面…",
	"primary":                                    "主屏",
	"Signed in":                                  "已登录",
	"Signed in as %s":                            "已登录：%s",
	"Signed in; could not load devices":          "已登录，但无法加载设备",

	"Frame rate: %d fps":      "帧率：%d fps",
	"Resolution: %s":          "分辨率：%s",
	"%d fps · %dx%d":          "%d fps · %dx%d",
	"Switching to display %d": "正在切换到显示器 %d",
	"Declined: %s":            "已拒绝：%s",
	"Error: %s":               "错误：%s",
	"Remote error: %s":        "远端错误：%s",
	"Audio playback: %s":      "音频播放：%s",
	"File picker: %s":         "文件选择器：%s",
	"Sending %s: %d/%d":       "正在发送 %s：%d/%d",
	"File send failed: %s":    "文件发送失败：%s",
	"Sent %s":                 "已发送 %s",
	"File %s: %d/%d":          "文件 %s：%d/%d",
	"Clipboard update failed": "剪贴板更新失败",
	"Unattended PIN must be exactly %d digits.": "无人值守 PIN 必须正好是 %d 位数字。",
	"Enter your email address.":                 "请输入邮箱地址。",
	"Enter your password.":                      "请输入密码。",
	"Use at least %d characters.":               "至少使用 %d 个字符。",
	"Send a file to the remote device":          "发送文件到远端设备",
	"The remote device declined the session.":   "远端设备拒绝了这次会话。",
	"Declined: ":         "已拒绝：",
	"Error: ":            "错误：",
	"Remote error: ":     "远端错误：",
	"Audio playback: ":   "音频播放：",
	"File picker: ":      "文件选择器：",
	"File send failed: ": "文件发送失败：",
	"Sent":               "已发送",
}

var (
	appLocale       = func() string { return mygo.App.Locale() }
	appChosenLocale = func() string { return mygo.App.ChosenLocale() }
	appSetLocale    = func(tag string) { mygo.App.SetLocale(tag) }
	appVersion      = func() string { return mygo.App.Version() }
	appIsDev        = mygo.IsDev
)

func tr(text string) string {
	if strings.HasPrefix(strings.ToLower(appLocale()), "zh") {
		if translated, ok := zhHansMessages[text]; ok {
			return translated
		}
	}
	return text
}

func signOutCompactLabel() string {
	if strings.HasPrefix(strings.ToLower(appLocale()), "zh") {
		return "退出"
	}
	return "Sign out"
}

func trf(format string, args ...any) string {
	return fmt.Sprintf(tr(format), args...)
}

func tText(c *ui.Context, text string) ui.Element {
	return ui.Text(c, tr(text))
}

func tButton(c *ui.Context, label string) ui.Element {
	return ui.Button(c, tr(label))
}

func tPrimaryButton(c *ui.Context, label string) ui.Element {
	return ui.PrimaryButton(c, tr(label))
}

func tField(c *ui.Context, label string, build func()) ui.Element {
	return ui.Field(c, tr(label), build)
}

func tCheckbox(c *ui.Context, checked *bool, label string) ui.Element {
	return ui.Checkbox(c, checked, tr(label))
}

func tToggle(c *ui.Context, on *bool, label string) ui.Element {
	return ui.Toggle(c, on, tr(label))
}

func currentLanguageIndex() int {
	switch appChosenLocale() {
	case "zh-Hans":
		return 1
	case "en":
		return 2
	default:
		return 0
	}
}

func setLanguageByIndex(idx int) {
	switch idx {
	case 1:
		appSetLocale("zh-Hans")
	case 2:
		appSetLocale("en")
	default:
		appSetLocale("")
	}
}
