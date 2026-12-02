//go:build linux

package netlink

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func readLinuxSysfsSpeed(iface string) int {
	if iface == "" {
		return 0
	}
	data, err := os.ReadFile(filepath.Join("/sys/class/net", iface, "speed"))
	if err != nil {
		return 0
	}
	mbps, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || mbps < MinLinkMbps {
		return 0
	}
	return ClampLinkMbps(mbps)
}

// DetectActiveLink detects the active default interface and link speed on Linux.
func DetectActiveLink(ctx context.Context) LinkInfo {
	routeData, _ := os.ReadFile("/proc/net/route")
	iface := ParseLinuxRouteInterface(string(routeData))
	if iface == "" {
		iface = firstActiveInterfaceName()
	}

	if mbps := readLinuxSysfsSpeed(iface); mbps >= MinLinkMbps {
		return LinkInfo{
			Interface: iface,
			SpeedMbps: mbps,
			Detected:  true,
		}
	}

	if iface != "" {
		if iwOut, err := exec.CommandContext(ctx, "iw", "dev", iface, "link").Output(); err == nil {
			if mbps := ParseLinuxIwBitrate(string(iwOut)); mbps >= MinLinkMbps {
				return LinkInfo{
					Interface: iface,
					SpeedMbps: mbps,
					Detected:  true,
				}
			}
		}
	}

	ifaces, err := net.Interfaces()
	if err == nil {
		for _, item := range ifaces {
			if item.Flags&net.FlagUp == 0 || item.Flags&net.FlagLoopback != 0 {
				continue
			}
			if mbps := readLinuxSysfsSpeed(item.Name); mbps >= MinLinkMbps {
				return LinkInfo{
					Interface: item.Name,
					SpeedMbps: mbps,
					Detected:  true,
				}
			}
		}
	}

	return LinkInfo{
		Interface: iface,
		SpeedMbps: DefaultFallbackLinkMbps,
		Detected:  false,
	}
}
