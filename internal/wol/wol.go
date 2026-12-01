package wol

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// BuildMagicPacket constructs a standard 102-byte Wake-on-LAN magic packet.
func BuildMagicPacket(macAddr string) ([]byte, error) {
	cleaned := strings.TrimSpace(macAddr)
	if cleaned == "" {
		return nil, errors.New("MAC address is required")
	}
	hw, err := net.ParseMAC(cleaned)
	if err != nil {
		return nil, fmt.Errorf("invalid MAC address %q: %w", macAddr, err)
	}
	if len(hw) != 6 {
		return nil, fmt.Errorf("unsupported MAC length %d for Wake-on-LAN", len(hw))
	}
	pkt := make([]byte, 102)
	for i := 0; i < 6; i++ {
		pkt[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(pkt[6+i*6:], hw)
	}
	return pkt, nil
}

// Wake broadcasts a Wake-on-LAN magic packet to broadcastAddr (defaults to 255.255.255.255:9).
func Wake(macAddr, broadcastAddr string) error {
	pkt, err := BuildMagicPacket(macAddr)
	if err != nil {
		return err
	}
	addr := strings.TrimSpace(broadcastAddr)
	if addr == "" {
		addr = "255.255.255.255:9"
	}
	if !strings.Contains(addr, ":") {
		addr += ":9"
	}
	udpAddr, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return fmt.Errorf("resolve broadcast address: %w", err)
	}
	conn, err := net.DialUDP("udp4", nil, udpAddr)
	if err != nil {
		return fmt.Errorf("dial WoL socket: %w", err)
	}
	defer conn.Close()
	if _, err := conn.Write(pkt); err != nil {
		return fmt.Errorf("send WoL packet: %w", err)
	}
	return nil
}
