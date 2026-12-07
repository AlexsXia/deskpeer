import SwiftUI
import UIKit

struct N4FieldBox<Content: View>: View {
    @Environment(\.n4Palette) private var n4
    let label: String
    var focused: Bool = false
    var isError: Bool = false
    @ViewBuilder var content: () -> Content

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusMd, style: .continuous)
        VStack(alignment: .leading, spacing: 5) {
            if !label.isEmpty {
                Text(label)
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    .foregroundStyle(isError ? n4.danger : (focused ? n4.focusRing : n4.textMuted))
                    .padding(.leading, 2)
            }
            content()
                .font(.system(size: N4TokensGen.textBase))
                .foregroundStyle(n4.textPrimary)
                .padding(.horizontal, N4TokensGen.spaceS3)
                .padding(.vertical, 11)
                .background(n4.grooveGradient, in: shape)
                .overlay(alignment: .top) {
                    LinearGradient(colors: [n4.grooveInsetShadow, .clear], startPoint: .top, endPoint: .bottom)
                        .frame(height: 5)
                        .clipShape(shape)
                        .allowsHitTesting(false)
                }
                .overlay {
                    if isError {
                        shape.stroke(n4.danger, lineWidth: n4.focusWidth)
                    } else if focused {
                        shape.stroke(n4.chamferGradient(n4.chamferFocus), lineWidth: n4.focusWidth)
                    } else {
                        shape.stroke(n4.chamferGradient(n4.chamferGroove), lineWidth: n4.rimWidth)
                    }
                }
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
        let knobFill = onStage
            ? (isOn ? n4.stageAccentText : (n4.dark ? n4.stageText : n4.thumbStart))
            : (isOn ? n4.textOnPrimary : n4.thumbStart)
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(N4Motion.snappy(reduced: reducedMotion)) {
                isOn.toggle()
            }
        } label: {
            ZStack(alignment: isOn ? .trailing : .leading) {
                Capsule()
                    .fill(isOn ? onFill : offFill)
                    .overlay(Capsule().stroke(isOn ? onBorder : offBorder, lineWidth: 1))
                Circle()
                    .fill(knobFill)
                    .overlay(Circle().stroke((isOn || (onStage && n4.dark)) ? Color.clear : n4.divider, lineWidth: 1))
                    .shadow(color: n4.thumbDrop, radius: 2, x: 0, y: 1)
                    .frame(width: 20, height: 20)
                    .padding(3)
            }
            .frame(width: 46, height: 26)
            .opacity(disabled ? N4MotionTokensGen.disabledOpacity : 1.0)
        }
        .buttonStyle(.plain)
        .disabled(disabled)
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
