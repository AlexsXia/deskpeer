package netlink

import (
	"fmt"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
)

const (
	// MinLinkMbps is the floor bitrate DeskPeer allows regardless of slow links.
	MinLinkMbps = 4
	// MaxLinkMbps is the upper ceiling supported by the bandwidth-adaptive slider.
	MaxLinkMbps = 10000
	// DefaultFallbackLinkMbps is used when the OS cannot report a physical link rate.
	DefaultFallbackLinkMbps = 1000
)

// LinkInfo describes the detected local network interface and link bandwidth.
type LinkInfo struct {
	Interface string
	SpeedMbps int
	Detected  bool
}

// ClampLinkMbps normalizes detected link bandwidth into [MinLinkMbps, MaxLinkMbps].
func ClampLinkMbps(mbps int) int {
	if mbps <= 0 {
		return DefaultFallbackLinkMbps
	}
	if mbps < MinLinkMbps {
		return MinLinkMbps
	}
	if mbps > MaxLinkMbps {
		return MaxLinkMbps
	}
	return mbps
}

// ClampDetectedLinkMbps rounds a positive physical link rate in Mbps and clamps it to [MinLinkMbps, MaxLinkMbps].
// Returns 0 when mbps <= 0 so sub-0.5 Mbps positive readings do not fall through to DefaultFallbackLinkMbps.
func ClampDetectedLinkMbps(mbps float64) int {
	if mbps <= 0 {
		return 0
	}
	rounded := int(math.Round(mbps))
	if rounded < MinLinkMbps {
		rounded = MinLinkMbps
	}
	return ClampLinkMbps(rounded)
}

// DefaultBitrateForLink returns the midpoint (50%) bitrate cap for a link speed.
func DefaultBitrateForLink(linkMbps int) int {
	mid := ClampLinkMbps(linkMbps) / 2
	if mid < MinLinkMbps {
		return MinLinkMbps
	}
	return mid
}

// FormatSpeed formats an integer Mbps bandwidth into a concise human-readable string.
func FormatSpeed(mbps int) string {
	mbps = ClampLinkMbps(mbps)
	if mbps >= 1000 {
		if mbps%1000 == 0 {
			return fmt.Sprintf("%d Gbps", mbps/1000)
		}
		if mbps%100 == 0 {
			return fmt.Sprintf("%.1f Gbps", float64(mbps)/1000.0)
		}
		return fmt.Sprintf("%.2f Gbps", float64(mbps)/1000.0)
	}
	return fmt.Sprintf("%d Mbps", mbps)
}

var (
	reDarwinLinkRate  = regexp.MustCompile(`(?i)\blink\s+rate:\s*([0-9]+(?:\.[0-9]+)?)\s*(Gbps|Mbps)\b`)
	reDarwinMediaRate = regexp.MustCompile(`(?i)\(\s*(10G|10000|5000|2500|1000|100|10)\s*base`)
	reDarwinTxRate    = regexp.MustCompile(`(?i)\bTransmit\s+Rate:\s*([0-9]+(?:\.[0-9]+)?)`)
	reLinuxIwBitrate  = regexp.MustCompile(`(?i)\btx\s+bitrate:\s*([0-9]+(?:\.[0-9]+)?)\s*(GBit/s|MBit/s)`)
)

// ParseDarwinRouteInterface extracts the default route interface name from `route -n get default`.
func ParseDarwinRouteInterface(output string) string {
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "interface:") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "interface:"))
		}
	}
	return ""
}

// ParseDarwinIfconfigSpeed extracts link speed in Mbps from `ifconfig -v <iface>` output.
func ParseDarwinIfconfigSpeed(output string) int {
	if m := reDarwinLinkRate.FindStringSubmatch(output); len(m) == 3 {
		v, err := strconv.ParseFloat(m[1], 64)
		if err == nil && v > 0 {
			if strings.EqualFold(m[2], "Gbps") {
				v *= 1000.0
			}
			return ClampDetectedLinkMbps(v)
		}
	}
	if m := reDarwinMediaRate.FindStringSubmatch(output); len(m) == 2 {
		token := strings.ToUpper(m[1])
		switch token {
		case "10G":
			return 10000
		default:
			if v, err := strconv.Atoi(token); err == nil && v > 0 {
				return ClampLinkMbps(v)
			}
		}
	}
	return 0
}

// ParseDarwinAirportTransmitRate parses `Transmit Rate: <Mbps>` from `system_profiler SPAirPortDataType`.
func ParseDarwinAirportTransmitRate(output string) int {
	m := reDarwinTxRate.FindStringSubmatch(output)
	if len(m) != 2 {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v <= 0 {
		return 0
	}
	return ClampDetectedLinkMbps(v)
}

// ParseLinuxRouteInterface extracts the default route interface name from `/proc/net/route`.
func ParseLinuxRouteInterface(procRoute string) string {
	for i, line := range strings.Split(procRoute, "\n") {
		if i == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == "00000000" {
			return fields[0]
		}
	}
	return ""
}

// ParseLinuxIwBitrate parses `tx bitrate: <val> MBit/s` from `iw dev <iface> link`.
func ParseLinuxIwBitrate(output string) int {
	m := reLinuxIwBitrate.FindStringSubmatch(output)
	if len(m) != 3 {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v <= 0 {
		return 0
	}
	if strings.EqualFold(m[2], "GBit/s") {
		v *= 1000.0
	}
	return ClampDetectedLinkMbps(v)
}

func firstActiveInterfaceName() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		return iface.Name
	}
	return ""
}
