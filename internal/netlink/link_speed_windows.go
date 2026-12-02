//go:build windows

package netlink

import (
	"context"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DetectActiveLink queries active non-loopback Windows network adapters via GetAdaptersAddresses.
func DetectActiveLink(_ context.Context) LinkInfo {
	size := uint32(16384)
	var buf []byte
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if size == 0 {
			break
		}
		buf = make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err = windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, first, &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return LinkInfo{
				Interface: firstActiveInterfaceName(),
				SpeedMbps: DefaultFallbackLinkMbps,
				Detected:  false,
			}
		}
	}
	if err != nil || len(buf) == 0 {
		return LinkInfo{
			Interface: firstActiveInterfaceName(),
			SpeedMbps: DefaultFallbackLinkMbps,
			Detected:  false,
		}
	}

	var bestGateway LinkInfo
	var bestUp LinkInfo

	cur := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
	for cur != nil {
		if cur.OperStatus == windows.IfOperStatusUp &&
			cur.IfType != windows.IF_TYPE_SOFTWARE_LOOPBACK &&
			cur.TransmitLinkSpeed > 0 &&
			cur.TransmitLinkSpeed != ^uint64(0) {
			mbps := ClampDetectedLinkMbps(float64(cur.TransmitLinkSpeed) / 1_000_000.0)
			name := windows.UTF16PtrToString(cur.FriendlyName)
			candidate := LinkInfo{
				Interface: name,
				SpeedMbps: mbps,
				Detected:  true,
			}
			if cur.FirstGatewayAddress != nil {
				if !bestGateway.Detected || candidate.SpeedMbps > bestGateway.SpeedMbps {
					bestGateway = candidate
				}
			} else if !bestUp.Detected || candidate.SpeedMbps > bestUp.SpeedMbps {
				bestUp = candidate
			}
		}
		cur = cur.Next
	}

	if bestGateway.Detected {
		return bestGateway
	}
	if bestUp.Detected {
		return bestUp
	}
	return LinkInfo{
		Interface: firstActiveInterfaceName(),
		SpeedMbps: DefaultFallbackLinkMbps,
		Detected:  false,
	}
}
