//go:build windows

package natmap

import (
	"context"
	"encoding/binary"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapiDLL      = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetBestRoute = iphlpapiDLL.NewProc("GetBestRoute")
)

func detectDefaultGateway(context.Context) net.IP {
	// Query route to 8.8.8.8 using a 64-byte buffer covering MIB_IPFORWARDROW (56 bytes).
	dest := binary.NativeEndian.Uint32([]byte{8, 8, 8, 8})
	var row [64]byte
	ret, _, _ := procGetBestRoute.Call(uintptr(dest), 0, uintptr(unsafe.Pointer(&row[0])))
	if ret == 0 {
		// dwForwardNextHop is at byte offset 12..15 in MIB_IPFORWARDROW.
		ip := net.IPv4(row[12], row[13], row[14], row[15])
		if ip.IsPrivate() && !ip.IsLoopback() && !ip.IsUnspecified() {
			return ip
		}
	}
	return guessGatewayFromLocalIP()
}
