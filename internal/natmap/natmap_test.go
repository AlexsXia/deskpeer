package natmap

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnwarmedAndNegativeCacheReturnErrNoGatewayImmediately(t *testing.T) {
	m := NewMapper()
	if _, err := m.MapUDPQuick(context.Background(), net.IPv4(192, 168, 1, 10), 50000, time.Minute); err != ErrNoGateway {
		t.Fatalf("unwarmed MapUDPQuick = %v, want ErrNoGateway", err)
	}

	m.gatewayDetector = func(context.Context) (*net.UDPAddr, error) {
		return nil, context.DeadlineExceeded
	}
	m.ssdpDiscover = func(context.Context) ([]string, error) {
		return nil, nil
	}
	m.WarmUp(context.Background())

	start := time.Now()
	if _, err := m.MapUDPQuick(context.Background(), net.IPv4(192, 168, 1, 10), 50000, time.Minute); err != ErrNoGateway {
		t.Fatalf("negative-cached MapUDPQuick = %v, want ErrNoGateway", err)
	}
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Fatalf("negative-cached MapUDPQuick took %v, expected immediate return", elapsed)
	}
}

func TestNATPMPDiscoverMapAndRelease(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var mapped, released atomic.Bool
	go func() {
		buf := make([]byte, 64)
		for {
			n, from, rerr := conn.ReadFromUDP(buf)
			if rerr != nil {
				return
			}
			if n < 2 || buf[0] != 0 {
				continue
			}
			switch buf[1] {
			case 0:
				resp := make([]byte, 12)
				resp[0] = 0
				resp[1] = 128
				copy(resp[8:12], []byte{203, 0, 113, 10})
				_, _ = conn.WriteToUDP(resp, from)
			case 1:
				if n < 12 {
					continue
				}
				intPort := binary.BigEndian.Uint16(buf[4:6])
				extPort := binary.BigEndian.Uint16(buf[6:8])
				lifetime := binary.BigEndian.Uint32(buf[8:12])
				if lifetime > 0 {
					mapped.Store(true)
				} else {
					released.Store(true)
				}
				resp := make([]byte, 16)
				resp[0] = 0
				resp[1] = 129
				binary.BigEndian.PutUint16(resp[8:10], intPort)
				if extPort == 0 {
					binary.BigEndian.PutUint16(resp[10:12], 0)
				} else {
					binary.BigEndian.PutUint16(resp[10:12], extPort)
				}
				binary.BigEndian.PutUint32(resp[12:16], lifetime)
				_, _ = conn.WriteToUDP(resp, from)
			}
		}
	}()

	gwAddr := conn.LocalAddr().(*net.UDPAddr)
	m := NewMapper()
	m.gatewayDetector = func(context.Context) (*net.UDPAddr, error) {
		return gwAddr, nil
	}
	m.ssdpDiscover = func(context.Context) ([]string, error) { return nil, nil }
	m.WarmUp(context.Background())

	mapping, err := m.MapUDPQuick(context.Background(), net.IPv4(127, 0, 0, 1), 43210, 5*time.Minute)
	if err != nil {
		t.Fatalf("MapUDPQuick NAT-PMP: %v", err)
	}
	if mapping.Method != MethodNATPMP || !mapping.ExternalIP.Equal(net.IPv4(203, 0, 113, 10)) || mapping.ExternalPort != 43210 {
		t.Fatalf("unexpected NAT-PMP mapping: %+v", mapping)
	}
	if !mapped.Load() {
		t.Fatal("expected NAT-PMP server to observe map request")
	}
	mapping.Release(context.Background())
	if !released.Load() {
		t.Fatal("expected NAT-PMP Release to send lifetime=0 delete request")
	}
}

func TestPCPDiscoverMapAndRelease(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var mapped, released atomic.Bool
	go func() {
		buf := make([]byte, 128)
		for {
			n, from, rerr := conn.ReadFromUDP(buf)
			if rerr != nil {
				return
			}
			// Ignore NAT-PMP version 0 requests so NAT-PMP fails fast or only PCP succeeds.
			if n < 60 || buf[0] != 2 || buf[1] != 1 {
				continue
			}
			lifetime := binary.BigEndian.Uint32(buf[4:8])
			intPort := int(binary.BigEndian.Uint16(buf[40:42]))
			if intPort != 59001 {
				if lifetime > 0 {
					mapped.Store(true)
				} else {
					released.Store(true)
				}
			}
			resp := make([]byte, 60)
			resp[0] = 2
			resp[1] = 0x81
			resp[3] = 0
			binary.BigEndian.PutUint32(resp[4:8], lifetime)
			copy(resp[24:36], buf[24:36])
			resp[36] = buf[36]
			binary.BigEndian.PutUint16(resp[40:42], uint16(intPort))
			if lifetime > 0 {
				binary.BigEndian.PutUint16(resp[42:44], uint16(intPort))
			}
			putIPv4MappedIPv6(resp[44:60], net.IPv4(198, 51, 100, 77))
			_, _ = conn.WriteToUDP(resp, from)
		}
	}()

	gwAddr := conn.LocalAddr().(*net.UDPAddr)
	m := NewMapper()
	m.gatewayDetector = func(context.Context) (*net.UDPAddr, error) {
		return gwAddr, nil
	}
	m.ssdpDiscover = func(context.Context) ([]string, error) { return nil, nil }
	m.WarmUp(context.Background())

	mapping, err := m.MapUDPQuick(context.Background(), net.IPv4(127, 0, 0, 1), 51234, 5*time.Minute)
	if err != nil {
		t.Fatalf("MapUDPQuick PCP: %v", err)
	}
	if mapping.Method != MethodPCP || !mapping.ExternalIP.Equal(net.IPv4(198, 51, 100, 77)) || mapping.ExternalPort != 51234 {
		t.Fatalf("unexpected PCP mapping: %+v", mapping)
	}
	if !mapped.Load() {
		t.Fatal("expected PCP server to observe MAP request")
	}
	mapping.Release(context.Background())
	if !released.Load() {
		t.Fatal("expected PCP Release to send lifetime=0 delete request")
	}
}

func TestUPnPDiscoverMapReleaseAndRejectDoubleNAT(t *testing.T) {
	var added, deleted atomic.Bool
	var extIPToServe atomic.Value
	extIPToServe.Store("203.0.113.88")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rootDesc.xml":
			w.Header().Set("Content-Type", "text/xml")
			_, _ = fmt.Fprint(w, `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <device>
    <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
    <deviceList>
      <device>
        <deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType>
        <deviceList>
          <device>
            <deviceType>urn:schemas-upnp-org:device:WANConnectionDevice:1</deviceType>
            <serviceList>
              <service>
                <serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType>
                <controlURL>/ctl/IPConn</controlURL>
              </service>
            </serviceList>
          </device>
        </deviceList>
      </device>
    </deviceList>
  </device>
</root>`)
		case "/ctl/IPConn":
			action := r.Header.Get("SOAPACTION")
			w.Header().Set("Content-Type", "text/xml")
			switch {
			case strings.Contains(action, "GetExternalIPAddress"):
				_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetExternalIPAddressResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"><NewExternalIPAddress>%s</NewExternalIPAddress></u:GetExternalIPAddressResponse></s:Body></s:Envelope>`, extIPToServe.Load().(string))
			case strings.Contains(action, "AddPortMapping"):
				added.Store(true)
				_, _ = fmt.Fprint(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:AddPortMappingResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"></u:AddPortMappingResponse></s:Body></s:Envelope>`)
			case strings.Contains(action, "DeletePortMapping"):
				deleted.Store(true)
				_, _ = fmt.Fprint(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:DeletePortMappingResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"></u:DeletePortMappingResponse></s:Body></s:Envelope>`)
			default:
				http.Error(w, "unknown action", http.StatusBadRequest)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Strict SSRF check in production mode rejects loopback, link-local, and public hosts.
	prod := NewMapper()
	for _, raw := range []string{"http://127.0.0.1:1900/root.xml", "http://169.254.169.254/latest", "http://8.8.8.8/root.xml"} {
		u, _ := url.Parse(raw)
		if prod.allowHTTPTarget(u) {
			t.Fatalf("allowHTTPTarget(%s) = true, want false", raw)
		}
	}
	lanURL, _ := url.Parse("http://192.168.1.1:1900/root.xml")
	if !prod.allowHTTPTarget(lanURL) {
		t.Fatal("allowHTTPTarget rejected valid RFC1918 LAN router URL")
	}

	m := NewMapper()
	m.allowTestLoopback = true
	m.gatewayDetector = func(context.Context) (*net.UDPAddr, error) {
		return nil, context.DeadlineExceeded
	}
	m.ssdpDiscover = func(context.Context) ([]string, error) {
		return []string{srv.URL + "/rootDesc.xml"}, nil
	}
	m.WarmUp(context.Background())

	mapping, err := m.MapUDPQuick(context.Background(), net.IPv4(127, 0, 0, 1), 44111, 10*time.Minute)
	if err != nil {
		t.Fatalf("MapUDPQuick UPnP: %v", err)
	}
	if mapping.Method != MethodUPnP || !mapping.ExternalIP.Equal(net.IPv4(203, 0, 113, 88)) || mapping.ExternalPort != 44111 {
		t.Fatalf("unexpected UPnP mapping: %+v", mapping)
	}
	if !added.Load() {
		t.Fatal("expected UPnP AddPortMapping SOAP call")
	}
	mapping.Release(context.Background())
	if !deleted.Load() {
		t.Fatal("expected UPnP DeletePortMapping SOAP call")
	}

	// Double-NAT private external IP must be rejected.
	extIPToServe.Store("192.168.1.5")
	m2 := NewMapper()
	m2.allowTestLoopback = true
	m2.gatewayDetector = func(context.Context) (*net.UDPAddr, error) {
		return nil, context.DeadlineExceeded
	}
	m2.ssdpDiscover = func(context.Context) ([]string, error) {
		return []string{srv.URL + "/rootDesc.xml"}, nil
	}
	m2.WarmUp(context.Background())
	if _, err := m2.MapUDPQuick(context.Background(), net.IPv4(127, 0, 0, 1), 44111, 10*time.Minute); err != ErrNoGateway {
		t.Fatalf("double-NAT UPnP MapUDPQuick = %v, want ErrNoGateway", err)
	}
}
