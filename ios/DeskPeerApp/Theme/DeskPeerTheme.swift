import SwiftUI

public struct DeskPeerPalette: Sendable {
    public let dark: Bool
    public let bg: Color
    public let surface: Color
    public let surfaceAlt: Color
    public let border: Color
    public let textPrimary: Color
    public let textSecondary: Color
    public let accent: Color
    public let accentSoft: Color
    public let accentBorder: Color
    public let accentText: Color
    public let success: Color
    public let successSoft: Color
    public let warning: Color
    public let warningSoft: Color
    public let danger: Color
    public let dangerSoft: Color
    public let amethyst: Color
    public let amethystSoft: Color
    public let stageBg: Color

    public static let obsidianDark = DeskPeerPalette(
        dark: true,
        bg: Color(hex: 0x141117),
        surface: Color(hex: 0x1D1821),
        surfaceAlt: Color(hex: 0x241E29),
        border: Color(hex: 0x322938),
        textPrimary: Color(hex: 0xF6EFFA),
        textSecondary: Color(hex: 0xA498B0),
        accent: Color(hex: 0xF0A66D),
        accentSoft: Color(hex: 0x2F211B),
        accentBorder: Color(hex: 0x6B4429),
        accentText: Color(hex: 0x141117),
        success: Color(hex: 0x34D399),
        successSoft: Color(hex: 0x142E27),
        warning: Color(hex: 0xFBBF24),
        warningSoft: Color(hex: 0x352814),
        danger: Color(hex: 0xFB7185),
        dangerSoft: Color(hex: 0x381922),
        amethyst: Color(hex: 0xC06CFF),
        amethystSoft: Color(hex: 0x2B1B3B),
        stageBg: Color(hex: 0x0D0B10)
    )

    public static let paperLight = DeskPeerPalette(
        dark: false,
        bg: Color(hex: 0xF6F2F9),
        surface: Color(hex: 0xFFFFFF),
        surfaceAlt: Color(hex: 0xF2ECF7),
        border: Color(hex: 0xDDD3E8),
        textPrimary: Color(hex: 0x1E1826),
        textSecondary: Color(hex: 0x625673),
        accent: Color(hex: 0x9E4711),
        accentSoft: Color(hex: 0xFCEEE4),
        accentBorder: Color(hex: 0xE8C4AD),
        accentText: Color(hex: 0xFFFFFF),
        success: Color(hex: 0x047857),
        successSoft: Color(hex: 0xE1F5EE),
        warning: Color(hex: 0x8A5600),
        warningSoft: Color(hex: 0xF5E9D3),
        danger: Color(hex: 0xB4233C),
        dangerSoft: Color(hex: 0xFCE8EC),
        amethyst: Color(hex: 0x6D28D9),
        amethystSoft: Color(hex: 0xF1E9FE),
        stageBg: Color(hex: 0x0D0B10)
    )
}

private struct DeskPeerPaletteKey: EnvironmentKey {
    static let defaultValue: DeskPeerPalette = .obsidianDark
}

public extension EnvironmentValues {
    var deskPeerPalette: DeskPeerPalette {
        get { self[DeskPeerPaletteKey.self] }
        set { self[DeskPeerPaletteKey.self] = newValue }
    }
}

public extension Color {
    init(hex: UInt32, opacity: Double = 1.0) {
        let r = Double((hex >> 16) & 0xFF) / 255.0
        let g = Double((hex >> 8) & 0xFF) / 255.0
        let b = Double(hex & 0xFF) / 255.0
        self.init(.sRGB, red: r, green: g, blue: b, opacity: opacity)
    }
}

/// Native FE01 Golden Ginkgo vector mark matching the Desktop and Android brand assets.
public struct DeskPeerMark: View {
    @Environment(\.deskPeerPalette) private var p
    public var size: CGFloat

    public init(size: CGFloat = 44) {
        self.size = size
    }

    public var body: some View {
        ZStack {
            RoundedRectangle(cornerRadius: size * 0.25, style: .continuous)
                .fill(Color(hex: 0xFDF9EE))
                .overlay(
                    RoundedRectangle(cornerRadius: size * 0.25, style: .continuous)
                        .stroke(p.dark ? Color(hex: 0xE8DFCE) : Color(hex: 0xD5CCB9), lineWidth: max(1, size * 0.025))
                )
            GinkgoRightLobeShape()
                .fill(Color(hex: 0xDD5628))
                .frame(width: size * 0.78, height: size * 0.78)
            GinkgoLeftLobeShape()
                .fill(Color(hex: 0x303030))
                .frame(width: size * 0.78, height: size * 0.78)
        }
        .frame(width: size, height: size)
    }
}

private struct GinkgoRightLobeShape: Shape {
    func path(in rect: CGRect) -> Path {
        let sx = rect.width / 24.0
        let sy = rect.height / 24.0
        func pt(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: rect.minX + x * sx, y: rect.minY + y * sy) }
        var p = Path()
        p.move(to: pt(16.43, 3.66))
        p.addCurve(to: pt(16.91, 4.42), control1: pt(16.55, 3.93), control2: pt(16.68, 4.21))
        p.addCurve(to: pt(21.45, 9.43), control1: pt(18.78, 5.68), control2: pt(20.60, 7.26))
        p.addCurve(to: pt(21.58, 10.04), control1: pt(21.51, 9.62), control2: pt(21.57, 9.83))
        p.addCurve(to: pt(21.17, 10.89), control1: pt(21.59, 10.36), control2: pt(21.46, 10.71))
        p.addCurve(to: pt(12.46, 17.00), control1: pt(17.79, 12.04), control2: pt(14.35, 13.82))
        p.addCurve(to: pt(12.20, 17.85), control1: pt(12.32, 17.26), control2: pt(12.24, 17.55))
        p.addLine(to: pt(12.01, 17.85))
        p.addCurve(to: pt(15.97, 4.54), control1: pt(11.81, 13.16), control2: pt(12.65, 8.10))
        p.addCurve(to: pt(16.39, 3.81), control1: pt(16.15, 4.32), control2: pt(16.30, 4.08))
        p.closeSubpath()
        return p
    }
}

private struct GinkgoLeftLobeShape: Shape {
    func path(in rect: CGRect) -> Path {
        let sx = rect.width / 24.0
        let sy = rect.height / 24.0
        func pt(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: rect.minX + x * sx, y: rect.minY + y * sy) }
        var p = Path()
        p.move(to: pt(12.23, 1.79))
        p.addCurve(to: pt(16.01, 2.74), control1: pt(13.52, 1.85), control2: pt(14.93, 1.96))
        p.addCurve(to: pt(16.44, 3.32), control1: pt(16.19, 2.90), control2: pt(16.34, 3.10))
        p.addCurve(to: pt(16.50, 3.81), control1: pt(16.48, 3.48), control2: pt(16.54, 3.64))
        p.addCurve(to: pt(16.08, 4.54), control1: pt(16.41, 4.08), control2: pt(16.26, 4.32))
        p.addCurve(to: pt(12.11, 17.85), control1: pt(12.76, 8.10), control2: pt(11.92, 13.16))
        p.addCurve(to: pt(12.29, 19.60), control1: pt(12.11, 18.40), control2: pt(12.29, 18.90))
        p.addLine(to: pt(12.29, 21.82))
        p.addLine(to: pt(11.81, 22.18))
        p.addLine(to: pt(11.81, 19.60))
        p.addCurve(to: pt(11.91, 17.97), control1: pt(11.81, 18.90), control2: pt(11.91, 18.52))
        p.addCurve(to: pt(11.64, 17.00), control1: pt(11.86, 17.64), control2: pt(11.79, 17.30))
        p.addCurve(to: pt(2.86, 10.89), control1: pt(9.78, 13.76), control2: pt(6.24, 12.06))
        p.addCurve(to: pt(2.42, 10.04), control1: pt(2.59, 10.70), control2: pt(2.44, 10.36))
        p.addCurve(to: pt(8.76, 2.47), control1: pt(2.96, 6.53), control2: pt(5.64, 3.71))
        p.addCurve(to: pt(8.93, 2.39), control1: pt(8.82, 2.44), control2: pt(8.87, 2.41))
        p.addCurve(to: pt(12.23, 1.79), control1: pt(9.99, 2.02), control2: pt(11.11, 1.81))
        p.closeSubpath()
        return p
    }
}
