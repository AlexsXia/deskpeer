import DeskPeerCore
import SwiftUI
import UIKit

/// N4 landscape side-edge capsule (in the left letterbox bar by default) providing
/// press-and-hold Left and Right mouse buttons for two-handed dragging.
struct N4EdgeMouseHoldOverlay: View {
    @Environment(\.n4Palette) private var n4

    let isLandscape: Bool
    let canControlMouse: Bool
    let keyboardOpen: Bool
    let showEdgeMouseButtons: Bool
    let portraitSplitDeckVisible: Bool
    let isVirtualMouse: Bool
    let dockOnRight: Bool
    let leftHeld: Bool
    let rightHeld: Bool
    let hapticEnabled: Bool
    let onLeftPressChanged: (Bool) -> Void
    let onRightPressChanged: (Bool) -> Void

    var body: some View {
        GeometryReader { geo in
            if FloatingDockMath.shouldShowEdgeMouseHoldBar(
                isLandscape: isLandscape,
                canControlMouse: canControlMouse,
                keyboardOpen: keyboardOpen,
                showEdgeMouseButtons: showEdgeMouseButtons,
                portraitSplitDeckVisible: portraitSplitDeckVisible,
                stageWidth: Double(geo.size.width),
                stageHeight: Double(geo.size.height),
                isVirtualMouse: isVirtualMouse
            ) {
                let onLeft = FloatingDockMath.edgeMouseHoldOnLeftEdge(dockOnRight: dockOnRight)
                let anyHeld = leftHeld || rightHeld
                VStack(spacing: 5) {
                    holdKey(title: L10n.t("左键"), held: leftHeld, label: L10n.t("按住鼠标左键"), style: .light, onChange: onLeftPressChanged)
                    Rectangle().fill(n4.stageBorder).frame(width: 24, height: 1)
                    holdKey(title: L10n.t("右键"), held: rightHeld, label: L10n.t("按住鼠标右键"), style: .medium, onChange: onRightPressChanged)
                }
                .padding(.horizontal, 5)
                .padding(.vertical, 6)
                .background(n4.stageSurface.opacity(0.94), in: Capsule())
                .overlay(Capsule().stroke(anyHeld ? n4.stageAccent : n4.stageBorder, lineWidth: 1))
                .padding(onLeft ? .leading : .trailing, 10)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: onLeft ? .leading : .trailing)
                .onDisappear {
                    if leftHeld { onLeftPressChanged(false) }
                    if rightHeld { onRightPressChanged(false) }
                }
            }
        }
    }

    private func holdKey(
        title: String,
        held: Bool,
        label: String,
        style: UIImpactFeedbackGenerator.FeedbackStyle,
        onChange: @escaping (Bool) -> Void
    ) -> some View {
        let shape = RoundedRectangle(cornerRadius: N4TokensGen.radiusLg, style: .continuous)
        return ZStack {
            VStack(spacing: 1) {
                Circle()
                    .fill(held ? n4.stageAccentText : n4.stageAccent.opacity(0.72))
                    .frame(width: 5, height: 5)
                Text(L10n.t("按住"))
                    .font(.system(size: N4TokensGen.textXs, weight: .medium))
                    .foregroundStyle(held ? n4.stageAccentText.opacity(0.88) : n4.stageMuted)
                    .lineLimit(1)
                Text(title)
                    .font(.system(size: N4TokensGen.textXs, weight: .semibold))
                    .foregroundStyle(held ? n4.stageAccentText : n4.stageText)
                    .lineLimit(1)
            }
            .frame(width: 40, height: 52)
            .background(held ? n4.stageAccent : n4.stageRaised, in: shape)
            .overlay(shape.stroke(held ? n4.stageAccent : n4.stageBorder, lineWidth: 1))

            EdgeMouseHoldTouchSurface { pressed in
                if pressed && hapticEnabled {
                    UIImpactFeedbackGenerator(style: style).impactOccurred()
                }
                onChange(pressed)
            }
            .frame(width: 40, height: 52)
        }
        .accessibilityLabel(label)
        .accessibilityValue(held ? L10n.t("已按下") : L10n.t("未按下"))
    }
}
