//go:build !darwin && !linux && !windows

package netlink

import "context"

// DetectActiveLink falls back to the active interface name and default 1 Gbps speed on other platforms.
func DetectActiveLink(_ context.Context) LinkInfo {
	return LinkInfo{
		Interface: firstActiveInterfaceName(),
		SpeedMbps: DefaultFallbackLinkMbps,
		Detected:  false,
	}
}
