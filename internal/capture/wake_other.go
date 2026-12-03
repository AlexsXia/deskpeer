//go:build !darwin

package capture

import "context"

func wakeDisplayPlatform() bool {
	return false
}

func holdDisplayAwakePlatform(context.Context) {}
