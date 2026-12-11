import SwiftUI
import UIKit

struct N4FieldBox<Content: View>: View {
    @Environment(\.n4Palette) private var n4
    @Environment(\.deskPeerThemeStyle) private var theme
    let label: String
    var focused: Bool = false
    var isError: Bool = false
    @ViewBuilder var content: () -> Content

    private var styleOverride: DeskPeerSurfaceStyle? {
        guard focused || isError else { return nil }
        var style = theme.surface(.groove)
        style.borderGradient = []
        if isError {
            style.border = n4.danger
        } else {
            style.borderGradient = n4.chamferFocus
        }
        style.borderWidth = n4.focusWidth
        return style
    }

    var body: some View {
        DeskPeerFieldChrome(
            label: label,
            focused: focused,
            isError: isError,
            showsState: false,
            styleOverride: styleOverride,
            labelGap: 5
        ) {
            content()
        }
    }
}

/// Custom Desktop-grade N4 spring-animated obsidian/ceramic capsule toggle switch.
struct N4ToggleSwitch: View {
    @Environment(\.n4Palette) private var n4
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    @Binding var isOn: Bool
    var disabled: Bool = false
    var onStage: Bool = false

    var body: some View {
        let onFill = onStage ? n4.stageAccent : n4.primaryStart
        let offFill = onStage ? n4.stageRaised : n4.grooveStart
        let offBorder = onStage ? n4.stageBorder : n4.divider
        let onBorder = onStage ? n4.stageAccent : (n4.chamferPrimary.first ?? n4.divider)
        DeskPeerToggleSwitch(
            isOn: $isOn,
            disabled: disabled,
            onChange: { _ in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
            },
            animation: N4Motion.snappy(reduced: reducedMotion),
            width: 46,
            height: 26,
            knobSize: 20,
            onSurfaceOverride: DeskPeerSurfaceStyle(
                fill: onFill,
                border: onBorder,
                borderWidth: 1,
                content: n4.textOnPrimary
            ),
            offSurfaceOverride: DeskPeerSurfaceStyle(
                fill: offFill,
                border: offBorder,
                borderWidth: 1,
                content: n4.textPrimary
            ),
            knobOnColor: onStage ? n4.stageAccentText : n4.textOnPrimary,
            knobOffColor: onStage ? (n4.dark ? n4.stageText : n4.thumbStart) : n4.thumbStart,
            knobBorderOnColor: .clear,
            knobBorderOffColor: (onStage && n4.dark) ? .clear : n4.divider,
            knobShadow: DeskPeerShadow(color: n4.thumbDrop, radius: 2, x: 0, y: 1)
        )
        .accessibilityAddTraits(.isButton)
        .accessibilityValue(isOn ? L10n.t("开") : L10n.t("关"))
    }
}

struct N4ToggleRow: View {
    @Environment(\.n4Palette) private var n4
    let title: String
    var subtitle: String = ""
    @Binding var isOn: Bool

    var body: some View {
        HStack(spacing: N4TokensGen.spaceS3) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.system(size: N4TokensGen.textBase, weight: .medium))
                    .foregroundStyle(n4.textPrimary)
                if !subtitle.isEmpty {
                    Text(subtitle)
                        .font(.system(size: N4TokensGen.textXs))
                        .foregroundStyle(n4.textMuted)
                }
            }
            Spacer()
            N4ToggleSwitch(isOn: $isOn)
        }
        .padding(.vertical, 4)
    }
}

/// Custom Desktop-grade N4 ceramic slider with carved groove track, midpoint notch, and blue-halo porcelain thumb.
struct N4Slider: View {
    @Environment(\.n4Palette) private var n4
    @Environment(\.accessibilityReduceMotion) private var reducedMotion
    @Binding var value: Double
    var range: ClosedRange<Double> = 0.5...2.5
    var midValue: Double = 1.0
    var step: Double = 0.1
    var onStage: Bool = false
    var onEditingFinished: (() -> Void)? = nil
    @State private var dragging = false

    var body: some View {
        let span = max(range.upperBound - range.lowerBound, 0.001)
        let ratio = min(max((value - range.lowerBound) / span, 0.0), 1.0)
        let midRatio = min(max((midValue - range.lowerBound) / span, 0.0), 1.0)
        let safeStep = max(step, 0.01)
        let thumbD: CGFloat = dragging ? 22 : 18
        let trackBg = onStage ? n4.stageRaised : n4.grooveStart
        let trackBorder = onStage ? n4.stageBorder : n4.divider
        let activeFill = onStage ? n4.stageAccent : n4.primaryStart
        let thumbFill = (onStage && n4.dark) ? n4.stageText : n4.thumbStart
        let haloColor = onStage ? n4.stageAccent : n4.focusRing

        GeometryReader { geo in
            let pad: CGFloat = 12
            let trackW = max(geo.size.width - pad * 2, 1)
            let thumbX = pad + trackW * CGFloat(ratio)
            let midX = pad + trackW * CGFloat(midRatio)

            ZStack(alignment: .leading) {
                Capsule()
                    .fill(trackBg)
                    .overlay(Capsule().stroke(trackBorder, lineWidth: 1))
                    .frame(width: trackW, height: 6)
                    .offset(x: pad)

                Capsule()
                    .fill(activeFill)
                    .frame(width: max(trackW * CGFloat(ratio), 0), height: 6)
                    .offset(x: pad)

                RoundedRectangle(cornerRadius: 1)
                    .fill(onStage ? n4.stageMuted : n4.textMuted)
                    .frame(width: 2, height: 12)
                    .offset(x: midX - 1)

                Circle()
                    .fill(thumbFill)
                    .overlay(Circle().stroke(haloColor, lineWidth: 2))
                    .shadow(color: n4.cardDrop, radius: 4, x: 0, y: 2)
                    .frame(width: thumbD, height: thumbD)
                    .offset(x: thumbX - thumbD / 2)
                    .animation(N4Motion.snappy(reduced: reducedMotion), value: dragging)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .contentShape(Rectangle())
            .gesture(
                DragGesture(minimumDistance: 0)
                    .onChanged { g in
                        dragging = true
                        let frac = min(max((Double(g.location.x - pad)) / Double(trackW), 0.0), 1.0)
                        let raw = range.lowerBound + frac * span
                        let snapped = (raw / safeStep).rounded() * safeStep
                        value = min(max(snapped, range.lowerBound), range.upperBound)
                    }
                    .onEnded { _ in
                        dragging = false
                        onEditingFinished?()
                    }
            )
        }
        .frame(height: 34)
    }
}
