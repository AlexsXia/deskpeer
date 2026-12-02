//go:build darwin

package natmap

import (
	"context"
	"net"
	"os/exec"
	"strings"
	"time"
)

func detectDefaultGateway(ctx context.Context) net.IP {
	probeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	out, err := exec.CommandContext(probeCtx, "route", "-n", "get", "default").Output()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "gateway:") {
				continue
			}
			raw := strings.TrimSpace(strings.TrimPrefix(trimmed, "gateway:"))
			if ip := net.ParseIP(raw).To4(); ip != nil && ip.IsPrivate() && !ip.IsLoopback() {
				return ip
			}
		}
	}
	return guessGatewayFromLocalIP()
}
