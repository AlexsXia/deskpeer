//go:build linux

package natmap

import (
	"bufio"
	"context"
	"encoding/binary"
	"net"
	"os"
	"strconv"
	"strings"
)

func detectDefaultGateway(context.Context) net.IP {
	f, err := os.Open("/proc/net/route")
	if err == nil {
		defer f.Close()
		scanner := bufio.NewScanner(f)
		// Skip header line.
		if scanner.Scan() {
			for scanner.Scan() {
				fields := strings.Fields(scanner.Text())
				if len(fields) < 4 || fields[1] != "00000000" {
					continue
				}
				flags, err := strconv.ParseUint(fields[3], 16, 32)
				if err != nil || flags&0x2 == 0 {
					continue
				}
				rawGW, err := strconv.ParseUint(fields[2], 16, 32)
				if err != nil || rawGW == 0 {
					continue
				}
				var b [4]byte
				binary.NativeEndian.PutUint32(b[:], uint32(rawGW))
				ip := net.IPv4(b[0], b[1], b[2], b[3])
				if ip.IsPrivate() && !ip.IsLoopback() {
					return ip
				}
			}
		}
	}
	return guessGatewayFromLocalIP()
}
