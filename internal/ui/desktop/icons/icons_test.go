package icons

import "testing"

func TestAllRegisteredIconsParseCleanly(t *testing.T) {
	names := AllNames()
	if len(names) == 0 {
		t.Fatal("expected registered icons")
	}
	for _, n := range names {
		svg, ok := registry[n]
		if !ok || svg == nil {
			t.Fatalf("icon %d missing from registry", n)
		}
		if unsupported := svg.Unsupported(); len(unsupported) > 0 {
			t.Fatalf("icon %d contains unsupported SVG features: %v", n, unsupported)
		}
	}

	for _, dark := range []bool{false, true} {
		g := BrandGinkgoSVG(dark)
		if g == nil {
			t.Fatalf("BrandGinkgoSVG(dark=%v) returned nil", dark)
		}
		if unsupported := g.Unsupported(); len(unsupported) > 0 {
			t.Fatalf("BrandGinkgoSVG(dark=%v) unsupported features: %v", dark, unsupported)
		}
	}
}
