import SwiftUI

/// Signature N4 monochrome obsidian-keycap Ginkgo brand badge matching Desktop N4 & deskpeer.pen.
struct N4BrandMark: View {
    @Environment(\.n4Palette) private var n4
    var size: CGFloat = 36

    var body: some View {
        let r = max(size * 0.28, N4TokensGen.radiusSm)
        let shape = RoundedRectangle(cornerRadius: r, style: .continuous)
        ZStack {
            shape.fill(n4.primaryGradient)
            shape.stroke(n4.chamferGradient(n4.chamferPrimary), lineWidth: n4.rimWidth)
            N4GinkgoCanvas(rightColor: n4.ginkgoRight, leftColor: n4.ginkgoLeft, stemColor: n4.ginkgoStem)
                .frame(width: size * 0.76, height: size * 0.76)
        }
        .frame(width: size, height: size)
        .shadow(color: n4.cardDrop, radius: 6, x: 0, y: 3)
    }
}

private struct N4GinkgoCanvas: View {
    let rightColor: Color
    let leftColor: Color
    let stemColor: Color

    var body: some View {
        ZStack {
            N4StemShape().fill(stemColor)
            N4RightLobeShape().fill(rightColor)
            N4LeftLobeShape().fill(leftColor)
        }
    }
}

private struct N4StemShape: Shape {
    func path(in rect: CGRect) -> Path {
        let s = min(rect.width, rect.height) / 100.0
        let box = CGRect(x: rect.minX + 47 * s, y: rect.minY + 62 * s, width: 6 * s, height: 18 * s)
        return Path(roundedRect: box, cornerRadius: 3 * s)
    }
}

private struct N4RightLobeShape: Shape {
    func path(in rect: CGRect) -> Path {
        let s = min(rect.width, rect.height) / 100.0
        func pt(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: rect.minX + x * s, y: rect.minY + y * s) }
        var p = Path()
        p.move(to: pt(60.2, 26.0))
        p.addCurve(to: pt(81.4, 45.8), control1: pt(71.2, 31.8), control2: pt(79.4, 39.2))
        p.addCurve(to: pt(77.2, 51.6), control1: pt(82.2, 48.6), control2: pt(80.4, 50.6))
        p.addCurve(to: pt(48.2, 73.2), control1: pt(65.2, 55.0), control2: pt(54.4, 62.2))
        p.addCurve(to: pt(46.9, 71.2), control1: pt(47.4, 73.6), control2: pt(46.8, 72.8))
        p.addCurve(to: pt(60.2, 26.0), control1: pt(47.4, 52.8), control2: pt(51.8, 37.2))
        p.closeSubpath()
        return p
    }
}

private struct N4LeftLobeShape: Shape {
    func path(in rect: CGRect) -> Path {
        let s = min(rect.width, rect.height) / 100.0
        func pt(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: rect.minX + x * s, y: rect.minY + y * s) }
        var p = Path()
        p.move(to: pt(60.6, 25.6))
        p.addCurve(to: pt(55.2, 18.8), control1: pt(62.4, 23.0), control2: pt(60.2, 19.6))
        p.addCurve(to: pt(16.2, 44.2), control1: pt(37.6, 16.0), control2: pt(21.8, 27.6))
        p.addCurve(to: pt(19.8, 51.0), control1: pt(15.2, 47.2), control2: pt(16.8, 49.8))
        p.addCurve(to: pt(46.8, 73.2), control1: pt(32.6, 56.0), control2: pt(42.4, 62.6))
        p.addCurve(to: pt(47.9, 72.4), control1: pt(47.2, 74.0), control2: pt(47.9, 73.6))
        p.addCurve(to: pt(60.6, 25.6), control1: pt(48.0, 52.2), control2: pt(52.2, 36.4))
        p.closeSubpath()
        return p
    }
}
