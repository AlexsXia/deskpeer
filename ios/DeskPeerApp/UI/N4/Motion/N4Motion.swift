import SwiftUI

enum N4Motion {
    static func snappy(reduced: Bool = false) -> Animation {
        if reduced {
            return .easeOut(duration: N4MotionTokensGen.reducedFadeSeconds)
        }
        return .interpolatingSpring(
            stiffness: N4MotionTokensGen.snappyStiffness,
            damping: N4MotionTokensGen.snappyDamping
        )
    }

    static func soft(reduced: Bool = false) -> Animation {
        if reduced {
            return .easeOut(duration: N4MotionTokensGen.reducedFadeSeconds)
        }
        return .interpolatingSpring(
            stiffness: N4MotionTokensGen.softStiffness,
            damping: N4MotionTokensGen.softDamping
        )
    }

    static func dockSnap(reduced: Bool = false) -> Animation {
        if reduced {
            return .easeOut(duration: N4MotionTokensGen.reducedFadeSeconds)
        }
        return .interpolatingSpring(
            stiffness: N4MotionTokensGen.dockSnapStiffness,
            damping: N4MotionTokensGen.dockSnapDamping
        )
    }

    static func sideSheet(reduced: Bool = false) -> Animation {
        if reduced {
            return .easeOut(duration: N4MotionTokensGen.reducedFadeSeconds)
        }
        return .interpolatingSpring(
            stiffness: N4MotionTokensGen.sideSheetStiffness,
            damping: N4MotionTokensGen.sideSheetDamping
        )
    }

    static func feedback(reduced: Bool = false) -> Animation {
        .easeOut(duration: reduced ? N4MotionTokensGen.reducedFadeSeconds : N4MotionTokensGen.feedbackSeconds)
    }

    static func hudSlide(reduced: Bool = false) -> Animation {
        .easeOut(duration: reduced ? N4MotionTokensGen.reducedFadeSeconds : N4MotionTokensGen.topHudSlideSeconds)
    }
}
