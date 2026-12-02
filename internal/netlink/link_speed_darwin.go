//go:build darwin

package netlink

import (
	"context"
	"os/exec"
)

// DetectActiveLink detects the active default interface and its physical/Wi-Fi link rate on macOS.
func DetectActiveLink(ctx context.Context) LinkInfo {
	routeOut, _ := exec.CommandContext(ctx, "route", "-n", "get", "default").Output()
	iface := ParseDarwinRouteInterface(string(routeOut))
	if iface == "" {
		iface = firstActiveInterfaceName()
	}

	if iface != "" {
		ifOut, err := exec.CommandContext(ctx, "ifconfig", "-v", iface).Output()
		if err == nil {
			if mbps := ParseDarwinIfconfigSpeed(string(ifOut)); mbps >= MinLinkMbps {
				return LinkInfo{
					Interface: iface,
					SpeedMbps: mbps,
					Detected:  true,
				}
			}
		}
	}

	spOut, err := exec.CommandContext(ctx, "system_profiler", "SPAirPortDataType").Output()
	if err == nil {
		if mbps := ParseDarwinAirportTransmitRate(string(spOut)); mbps >= MinLinkMbps {
			return LinkInfo{
				Interface: iface,
				SpeedMbps: mbps,
				Detected:  true,
			}
		}
	}

	return LinkInfo{
		Interface: iface,
		SpeedMbps: DefaultFallbackLinkMbps,
		Detected:  false,
	}
}
