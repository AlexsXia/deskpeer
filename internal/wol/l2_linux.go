//go:build linux

package wol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"syscall"
)

var errL2Unsupported = errors.New("layer-2 raw ethernet WoL is unsupported")

const etherTypeWoL uint16 = 0x0842

func htons(v uint16) uint16 {
	var b [2]byte
	binary.BigEndian.PutUint16(b[:], v)
	return binary.NativeEndian.Uint16(b[:])
}

func sendL2MagicPacket(iface net.Interface, magicPacket []byte) error {
	frame, err := BuildEthernetMagicFrame(iface.HardwareAddr, magicPacket)
	if err != nil {
		return err
	}
	proto := htons(etherTypeWoL)
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW, int(proto))
	if err != nil {
		if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			return errL2Unsupported
		}
		return fmt.Errorf("open AF_PACKET socket on %s: %w", iface.Name, err)
	}
	defer syscall.Close(fd)

	sa := &syscall.SockaddrLinklayer{
		Protocol: proto,
		Ifindex:  iface.Index,
		Halen:    6,
		Addr:     [8]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF},
	}
	if err := syscall.Sendto(fd, frame, 0, sa); err != nil {
		return fmt.Errorf("send L2 WoL on %s: %w", iface.Name, err)
	}
	// Send a second frame back-to-back for reliability on sleepy switches.
	_ = syscall.Sendto(fd, frame, 0, sa)
	return nil
}
