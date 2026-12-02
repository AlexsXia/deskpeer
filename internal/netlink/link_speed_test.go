package netlink

import (
	"context"
	"testing"
	"time"
)

func TestParseDarwinRouteInterface(t *testing.T) {
	sample := `
   route to: default
destination: default
       mask: default
    gateway: 192.168.1.1
  interface: en1
`
	if got := ParseDarwinRouteInterface(sample); got != "en1" {
		t.Fatalf("ParseDarwinRouteInterface = %q, want en1", got)
	}
}

func TestParseDarwinIfconfigSpeed(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   int
	}{
		{
			name:   "wifi mbps",
			output: "\tmedia: autoselect\n\ttype: Wi-Fi\n\tlink rate: 518.40 Mbps\n",
			want:   518,
		},
		{
			name:   "wifi gbps",
			output: "\tlink rate: 1.20 Gbps\n",
			want:   1200,
		},
		{
			name:   "ethernet 1000baseT",
			output: "\tmedia: autoselect (1000baseT <full-duplex>)\n\tstatus: active\n",
			want:   1000,
		},
		{
			name:   "ethernet 2500Base-T",
			output: "\tmedia: autoselect (2500Base-T <full-duplex>)\n\tstatus: active\n",
			want:   2500,
		},
		{
			name:   "ethernet 10Gbase-T",
			output: "\tmedia: autoselect (10Gbase-T <full-duplex>)\n\tstatus: active\n",
			want:   10000,
		},
		{
			name:   "ethernet 100baseTX",
			output: "\tmedia: autoselect (100baseTX <full-duplex>)\n\tstatus: active\n",
			want:   100,
		},
	}
	for _, tc := range cases {
		if got := ParseDarwinIfconfigSpeed(tc.output); got != tc.want {
			t.Fatalf("%s: ParseDarwinIfconfigSpeed = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestParseDarwinAirportTransmitRate(t *testing.T) {
	sample := "          Status: Connected\n              PHY Mode: 802.11ax\n              Transmit Rate: 432\n"
	if got := ParseDarwinAirportTransmitRate(sample); got != 432 {
		t.Fatalf("ParseDarwinAirportTransmitRate = %d, want 432", got)
	}
}

func TestParseLinuxParsers(t *testing.T) {
	route := "Iface\tDestination\tGateway\tFlags\neth0\t00000000\t0101A8C0\t0003\n"
	if got := ParseLinuxRouteInterface(route); got != "eth0" {
		t.Fatalf("ParseLinuxRouteInterface = %q, want eth0", got)
	}
	iw := "Connected to aa:bb:cc:dd:ee:ff\n\ttx bitrate: 866.7 MBit/s VHT-MCS 9\n"
	if got := ParseLinuxIwBitrate(iw); got != 867 {
		t.Fatalf("ParseLinuxIwBitrate = %d, want 867", got)
	}
}

func TestDefaultBitrateForLinkAndFormat(t *testing.T) {
	if got := DefaultBitrateForLink(1000); got != 500 {
		t.Fatalf("DefaultBitrateForLink(1000) = %d, want 500", got)
	}
	if got := DefaultBitrateForLink(2500); got != 1250 {
		t.Fatalf("DefaultBitrateForLink(2500) = %d, want 1250", got)
	}
	if got := FormatSpeed(1000); got != "1 Gbps" {
		t.Fatalf("FormatSpeed(1000) = %q, want 1 Gbps", got)
	}
	if got := FormatSpeed(2500); got != "2.5 Gbps" {
		t.Fatalf("FormatSpeed(2500) = %q, want 2.5 Gbps", got)
	}
	if got := FormatSpeed(518); got != "518 Mbps" {
		t.Fatalf("FormatSpeed(518) = %q, want 518 Mbps", got)
	}
}

func TestClampDetectedLinkMbpsSubHalfMbps(t *testing.T) {
	if got := ClampDetectedLinkMbps(0.1); got != MinLinkMbps {
		t.Fatalf("ClampDetectedLinkMbps(0.1) = %d, want %d", got, MinLinkMbps)
	}
	if got := ClampDetectedLinkMbps(0.49); got != MinLinkMbps {
		t.Fatalf("ClampDetectedLinkMbps(0.49) = %d, want %d", got, MinLinkMbps)
	}
	if got := ClampDetectedLinkMbps(0); got != 0 {
		t.Fatalf("ClampDetectedLinkMbps(0) = %d, want 0", got)
	}
	if got := ParseDarwinIfconfigSpeed("\tlink rate: 0.25 Mbps\n"); got != MinLinkMbps {
		t.Fatalf("ParseDarwinIfconfigSpeed sub-0.5 Mbps = %d, want %d", got, MinLinkMbps)
	}
	if got := ParseLinuxIwBitrate("\ttx bitrate: 0.2 MBit/s\n"); got != MinLinkMbps {
		t.Fatalf("ParseLinuxIwBitrate sub-0.5 Mbps = %d, want %d", got, MinLinkMbps)
	}
}

func TestDetectActiveLinkSanity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	info := DetectActiveLink(ctx)
	if info.SpeedMbps < MinLinkMbps || info.SpeedMbps > MaxLinkMbps {
		t.Fatalf("DetectActiveLink returned out-of-range speed: %+v", info)
	}
}
