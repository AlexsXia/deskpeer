package capture

import (
	"math"
	"testing"
)

func TestDisplayPanelInfoVirtualDownscaleRatio(t *testing.T) {
	cases := []struct {
		name      string
		info      DisplayPanelInfo
		wantDown  bool
		wantRatio float64
	}{
		{
			name:      "zero info",
			info:      DisplayPanelInfo{},
			wantDown:  false,
			wantRatio: 1.0,
		},
		{
			name:      "native 2560x1440 1x",
			info:      DisplayPanelInfo{LogicalW: 2560, LogicalH: 1440, BackingW: 2560, BackingH: 1440, NativeW: 2560, NativeH: 1440},
			wantDown:  false,
			wantRatio: 1.0,
		},
		{
			name:      "native 2x HiDPI 1280x720 on 2560x1440 panel",
			info:      DisplayPanelInfo{LogicalW: 1280, LogicalH: 720, BackingW: 2560, BackingH: 1440, NativeW: 2560, NativeH: 1440},
			wantDown:  false,
			wantRatio: 1.0,
		},
		{
			name:      "scaled HiDPI 2048x1152 (4096x2304 backing) on 2560x1440 panel",
			info:      DisplayPanelInfo{LogicalW: 2048, LogicalH: 1152, BackingW: 4096, BackingH: 2304, NativeW: 2560, NativeH: 1440},
			wantDown:  true,
			wantRatio: 0.625,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.info.IsVirtuallyDownscaled(); got != tc.wantDown {
				t.Fatalf("IsVirtuallyDownscaled = %v, want %v", got, tc.wantDown)
			}
			if got := tc.info.VirtualDownscaleRatio(); math.Abs(got-tc.wantRatio) > 0.001 {
				t.Fatalf("VirtualDownscaleRatio = %.4f, want %.4f", got, tc.wantRatio)
			}
		})
	}
}
