//go:build !linux && !darwin && !windows

package natmap

import (
	"context"
	"net"
)

func detectDefaultGateway(context.Context) net.IP {
	return guessGatewayFromLocalIP()
}
