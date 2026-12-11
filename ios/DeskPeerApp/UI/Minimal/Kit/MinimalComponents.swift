import DeskPeerCore
import SwiftUI

struct MinimalCard<Content: View>: View {
    @Environment(\.deskPeerPalette) private var p
    var padding: CGFloat = 16
    var background: Color? = nil
    var borderColor: Color? = nil
    var radius: CGFloat = 16
    var onTap: (() -> Void)? = nil
    @ViewBuilder var content: () -> Content

    var body: some View {
        DeskPeerCard(
            padding: padding,
            radius: radius,
            interactive: onTap != nil,
            surfaceStyle: DeskPeerSurfaceStyle(
                fill: background ?? p.surface,
                border: borderColor ?? p.border,
                borderWidth: 1,
                content: p.textPrimary
            ),
            onTap: onTap
        ) {
            content()
        }
        .environment(\.deskPeerThemeStyle, .minimal(dark: p.dark, highContrast: false))
    }
}

struct MinimalSectionHeader: View {
    @Environment(\.deskPeerPalette) private var p
    let title: String
    var count: Int? = nil
    var expanded: Bool? = nil
    var onTap: (() -> Void)? = nil

    var body: some View {
        HStack(spacing: 8) {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(p.textSecondary)
                .lineLimit(1)
            if let count {
                Text("\(count)")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(p.textMuted)
            }
            Spacer(minLength: 0)
            if let expanded {
                Image(systemName: expanded ? "chevron.down" : "chevron.right")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(p.textMuted)
            }
        }
        .padding(.horizontal, 2)
        .padding(.vertical, 4)
        .contentShape(Rectangle())
        .onTapGesture { onTap?() }
    }
}

struct MinimalPillButton: View {
    @Environment(\.deskPeerPalette) private var p
    let title: String
    var icon: String? = nil
    var filled: Bool = true
    var disabled: Bool = false
    var loading: Bool = false
    var expands: Bool = false
    var action: () -> Void

    var body: some View {
        DeskPeerButton(
            label: title,
            variant: filled ? .primary : .secondary,
            icon: icon,
            loading: loading,
            disabled: disabled,
            fullWidth: expands,
            height: 44,
            padding: 18,
            radius: 999,
            iconSize: 14,
            textStyleOverride: DeskPeerTextStyle(size: 13, weight: 600),
            textMinimumScale: 1,
            foregroundOverride: filled ? p.accentText : (disabled ? p.textMuted : p.textPrimary),
            surfaceStyleOverride: filled
                ? nil
                : DeskPeerSurfaceStyle(
                    fill: p.surface,
                    border: p.border,
                    borderWidth: 1,
                    content: p.textPrimary
                ),
            disabledOpacity: 1,
            disabledFillOpacity: filled ? 0.35 : 1,
            loadingMode: .inline,
            loadingScale: 0.65,
            loadingBox: 16,
            action: action
        )
        .environment(\.deskPeerThemeStyle, .minimal(dark: p.dark, highContrast: false))
    }
}

struct MinimalIconButton: View {
    @Environment(\.deskPeerPalette) private var p
    let icon: String
    let label: String
    var disabled: Bool = false
    var action: () -> Void

    var body: some View {
        DeskPeerButton(
            label: "",
            variant: .secondary,
            icon: icon,
            disabled: disabled,
            fullWidth: false,
            height: 38,
            padding: 11,
            radius: 999,
            iconSize: 16,
            iconForeground: disabled ? p.textMuted : p.textSecondary,
            foregroundOverride: disabled ? p.textMuted : p.textSecondary,
            surfaceStyleOverride: DeskPeerSurfaceStyle(
                fill: p.surface,
                border: p.border,
                borderWidth: 1,
                content: p.textPrimary
            ),
            disabledOpacity: 1,
            action: action
        )
        .environment(\.deskPeerThemeStyle, .minimal(dark: p.dark, highContrast: false))
        .accessibilityLabel(Text(label))
    }
}

struct MinimalStatusPill: View {
    @Environment(\.deskPeerPalette) private var p
    let text: String
    var dotColor: Color? = nil
    var background: Color? = nil
    var foreground: Color? = nil

    var body: some View {
        DeskPeerStatusPill(
            label: text,
            showDot: dotColor != nil,
            foreground: foreground ?? p.textPrimary,
            background: background ?? p.surface,
            borderColor: p.border,
            dotColor: dotColor,
            spacing: 5,
            fontWeight: 500,
            fixedSize: false
        )
        .environment(\.deskPeerThemeStyle, .minimal(dark: p.dark, highContrast: false))
    }
}

struct MinimalChip: View {
    @Environment(\.deskPeerPalette) private var p
    let text: String
    let selected: Bool
    var expands: Bool = true
    var action: () -> Void

    var body: some View {
        DeskPeerButton(
            label: text,
            variant: .secondary,
            fullWidth: expands,
            height: 38,
            padding: 12,
            radius: 999,
            textStyleOverride: DeskPeerTextStyle(size: 12, weight: 600),
            textMinimumScale: 0.86,
            foregroundOverride: selected ? p.accent : p.textSecondary,
            surfaceStyleOverride: DeskPeerSurfaceStyle(
                fill: selected ? p.accentSoft : p.surfaceAlt,
                border: selected ? p.accentBorder : p.border,
                borderWidth: 1,
                content: p.textPrimary
            ),
            isSelected: selected,
            action: action
        )
        .environment(\.deskPeerThemeStyle, .minimal(dark: p.dark, highContrast: false))
    }
}

struct MinimalQuickChip: View {
    @Environment(\.deskPeerPalette) private var p
    let icon: String
    let label: String
    let action: () -> Void

    var body: some View {
        DeskPeerCard(
            variant: .base,
            padding: 0,
            gap: 0,
            radius: 14,
            interactive: true,
            surfaceStyle: DeskPeerSurfaceStyle(
                fill: p.surface,
                border: p.border,
                borderWidth: 1,
                content: p.textPrimary
            ),
            onTap: action
        ) {
            VStack(spacing: 5) {
                Image(systemName: icon)
                    .font(.system(size: 18, weight: .medium))
                    .foregroundStyle(p.accent)
                Text(label)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(p.textPrimary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
            }
            .frame(maxWidth: .infinity, minHeight: 68)
        }
        .environment(\.deskPeerThemeStyle, .minimal(dark: p.dark, highContrast: false))
        .accessibilityAddTraits(.isButton)
    }
}

struct MinimalAvatar: View {
    @Environment(\.deskPeerPalette) private var p
    let label: String
    var size: CGFloat = 56

    var body: some View {
        Text(label)
            .font(.system(size: size * 0.36, weight: .bold))
            .foregroundStyle(p.accent)
            .frame(width: size, height: size)
            .background(p.accentSoft, in: Circle())
            .overlay(Circle().stroke(p.accentBorder, lineWidth: 1))
    }
}

struct MinimalFieldBox<Content: View>: View {
    @Environment(\.deskPeerPalette) private var p
    var focused: Bool = false
    @ViewBuilder var content: () -> Content

    var body: some View {
        DeskPeerSurface(
            role: .groove,
            radius: 12,
            styleOverride: DeskPeerSurfaceStyle(
                fill: p.surfaceAlt,
                border: focused ? p.accent : Color.clear,
                borderWidth: 1,
                content: p.textPrimary
            )
        ) {
            content()
                .padding(.horizontal, 13)
                .frame(minHeight: 46)
        }
        .environment(\.deskPeerThemeStyle, .minimal(dark: p.dark, highContrast: false))
    }
}

struct MinimalToggleRow: View {
    @Environment(\.deskPeerPalette) private var p
    let title: String
    var subtitle: String = ""
    @Binding var isOn: Bool

    var body: some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(p.textPrimary)
                if !subtitle.isEmpty {
                    Text(subtitle)
                        .font(.system(size: 12))
                        .foregroundStyle(p.textMuted)
                }
            }
            Spacer(minLength: 0)
            Toggle("", isOn: $isOn)
                .labelsHidden()
                .tint(p.accent)
        }
    }
}

func minimalDeviceMetaText(_ device: Device) -> String {
    let platform: String = {
        switch device.platform.lowercased() {
        case "windows": return "Windows"
        case "darwin", "macos": return "macOS"
        case "linux": return "Linux"
        case "android": return "Android"
        case "ios": return "iOS"
        default: return device.platform.isEmpty ? "Unknown" : device.platform
        }
    }()
    let status: String = {
        if device.isWoLRelay { return L10n.t("WoL 网关") }
        if device.role.lowercased() == "controller" { return L10n.t("控制器") }
        return device.online ? L10n.t("在线") : L10n.t("离线")
    }()
    let code = RemoteCodeFormatter.format(device.deviceCode)
    return code.isEmpty ? "\(platform) · \(status)" : "\(platform) · \(status) · \(code)"
}

struct MinimalDeviceRow: View {
    @Environment(\.deskPeerPalette) private var p
    let device: Device
    let onTap: () -> Void
    let onToggleFavorite: () -> Void

    var body: some View {
        HStack(spacing: 11) {
            Image(systemName: device.isMobilePlatform ? "iphone" : "desktopcomputer")
                .font(.system(size: 17, weight: .medium))
                .foregroundStyle(device.online ? p.accent : p.textMuted)
                .frame(width: 38, height: 38)
                .background(
                    device.online ? p.accentSoft : p.surfaceAlt,
                    in: RoundedRectangle(cornerRadius: 11, style: .continuous)
                )

            VStack(alignment: .leading, spacing: 3) {
                Text(device.name)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(p.textPrimary)
                    .lineLimit(1)
                Text(minimalDeviceMetaText(device))
                    .font(.system(size: 12))
                    .foregroundStyle(p.textMuted)
                    .lineLimit(1)
            }
            Spacer(minLength: 0)

            Button(action: onToggleFavorite) {
                Image(systemName: device.favorite ? "star.fill" : "star")
                    .font(.system(size: 16, weight: .medium))
                    .foregroundStyle(device.favorite ? p.warning : p.textMuted)
                    .frame(width: 34, height: 34)
            }
            .buttonStyle(.plain)
            .accessibilityLabel(device.favorite ? L10n.t("取消收藏") : L10n.t("收藏"))

            MinimalStatusPill(
                text: device.online ? L10n.t("在线") : L10n.t("离线"),
                dotColor: device.online ? p.success : p.textMuted,
                background: device.online ? p.successSoft : p.surfaceAlt,
                foreground: device.online ? p.success : p.textMuted
            )
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 11)
        .background(p.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).stroke(p.border, lineWidth: 1))
        .contentShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .onTapGesture(perform: onTap)
    }
}

struct MinimalBottomBar: View {
    @Environment(\.deskPeerPalette) private var p
    @Binding var selectedTab: AppTab
    let isLoggedIn: Bool

    private var items: [DeskPeerBarItem] {
        [
            DeskPeerBarItem(id: AppTab.devices.navigationID, label: L10n.t("我的设备"), icon: "desktopcomputer"),
            DeskPeerBarItem(id: AppTab.guestCode.navigationID, label: L10n.t("协助"), icon: "qrcode.viewfinder"),
            DeskPeerBarItem(id: AppTab.settings.navigationID, label: L10n.t("我的"), icon: "person"),
        ]
    }

    var body: some View {
        DeskPeerBottomBarView(
            items: items,
            selected: selectedTab.navigationID,
            selectionAnimation: .easeOut(duration: 0.18),
            pressAnimation: nil,
            selectedColor: p.accent,
            inactiveColor: p.textMuted,
            dividerColor: p.border,
            backgroundColor: p.surface
        ) { id in
            if let tab = AppTab(navigationID: id) {
                selectedTab = tab
            }
        }
        .background(p.surface.ignoresSafeArea(edges: .bottom))
        .environment(\.deskPeerThemeStyle, .minimal(dark: p.dark, highContrast: false))
    }
}
