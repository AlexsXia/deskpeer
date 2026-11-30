//go:build darwin && cgo

package input

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework ApplicationServices -framework CoreGraphics -framework CoreFoundation
#include <ApplicationServices/ApplicationServices.h>

static void deskpeer_cursor_position(double *x, double *y) {
	CGEventRef event = CGEventCreate(NULL);
	CGPoint point = CGEventGetLocation(event);
	if (event) {
		CFRelease(event);
	}
	*x = point.x;
	*y = point.y;
}
*/
import "C"

func currentCursorPosition() (float64, float64) {
	var x, y C.double
	C.deskpeer_cursor_position(&x, &y)
	return float64(x), float64(y)
}

func CurrentCursorPosition() (float64, float64, bool) {
	x, y := currentCursorPosition()
	return x, y, true
}
