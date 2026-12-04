package uispec

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
)

func writeAndroidDepthTokens(sb *bytes.Buffer, s *StyleSpec) {
	for _, k := range slices.Sorted(maps.Keys(s.Shadows)) {
		id := exportIdent(k)
		for i, l := range s.Shadows[k] {
			n := i + 1
			fmt.Fprintf(sb, "    const val Shadow%s%dInset = %t\n", id, n, l.Inset)
			fmt.Fprintf(sb, "    val Shadow%s%dY = %v.dp\n", id, n, l.Y)
			fmt.Fprintf(sb, "    val Shadow%s%dBlur = %v.dp\n", id, n, l.Blur)
			fmt.Fprintf(sb, "    val Shadow%s%dLight = Color(%s)\n", id, n, hexToComposeLiteral(l.Light))
			fmt.Fprintf(sb, "    val Shadow%s%dDark = Color(%s)\n", id, n, hexToComposeLiteral(l.Dark))
		}
	}
	g := s.BrandGinkgo
	fmt.Fprintf(sb, "    const val BrandGinkgoRightPath = %q\n", g.RightLobePath)
	fmt.Fprintf(sb, "    const val BrandGinkgoLeftPath = %q\n", g.LeftLobePath)
}

func writeSwiftDepthTokens(sb *bytes.Buffer, s *StyleSpec) {
	for _, k := range slices.Sorted(maps.Keys(s.Shadows)) {
		id := exportIdent(k)
		for i, l := range s.Shadows[k] {
			n := i + 1
			fmt.Fprintf(sb, "    static let shadow%s%dInset: Bool = %t\n", id, n, l.Inset)
			fmt.Fprintf(sb, "    static let shadow%s%dY: CGFloat = %v\n", id, n, l.Y)
			fmt.Fprintf(sb, "    static let shadow%s%dBlur: CGFloat = %v\n", id, n, l.Blur)
			writeSwiftColor(sb, fmt.Sprintf("shadow%s%dLight", id, n), l.Light)
			writeSwiftColor(sb, fmt.Sprintf("shadow%s%dDark", id, n), l.Dark)
		}
	}
	g := s.BrandGinkgo
	fmt.Fprintf(sb, "    static let brandGinkgoRightPath = %q\n", g.RightLobePath)
	fmt.Fprintf(sb, "    static let brandGinkgoLeftPath = %q\n", g.LeftLobePath)
}
