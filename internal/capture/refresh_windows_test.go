//go:build windows

package capture

import (
	"testing"

	"github.com/kbinani/screenshot"
)

func TestDisplayRefreshRatesSmoke(t *testing.T) {
	count := screenshot.NumActiveDisplays()
	if count <= 0 {
		t.Skip("no active displays")
	}
	rates := displayRefreshRates(count)
	if len(rates) != count {
		t.Fatalf("rates = %v, displays = %d", rates, count)
	}
	t.Logf("display refresh rates: %v", rates)
}
