package permission

import "runtime"

func platformName() string {
	return runtime.GOOS
}

func archName() string {
	return runtime.GOARCH
}
