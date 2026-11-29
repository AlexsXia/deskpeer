//go:build windows

package capture

import (
	"fmt"
	"syscall"

	"github.com/lxn/win"
)

func displayRefreshRates(count int) []int {
	rates := make([]int, count)
	driver, _ := syscall.UTF16PtrFromString("DISPLAY")
	for index := 0; index < count; index++ {
		device, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`\\.\DISPLAY%d`, index+1))
		hdc := win.CreateDC(driver, device, nil, nil)
		if hdc == 0 {
			continue
		}
		rate := int(win.GetDeviceCaps(hdc, int32(win.VREFRESH)))
		win.DeleteDC(hdc)
		if rate > 0 {
			rates[index] = rate
		}
	}
	return rates
}
