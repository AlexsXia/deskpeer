package vdd

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"math/big"
	"testing"
	"time"
)

func TestSupportsOSIncludesWin10LTSC2019AndExcludesOlder(t *testing.T) {
	cases := []struct {
		major uint32
		build uint32
		want  bool
	}{
		{6, 3, false},      // Windows 8.1
		{10, 14393, false}, // Win10 1607 (IddCx 1.0)
		{10, 15063, false}, // Win10 1703 (IddCx 1.1)
		{10, 16299, false}, // Win10 1709 (UMDF 2.23 < 2.25)
		{10, 17134, true},  // Win10 1803 (UMDF 2.25 + IddCx 1.2)
		{10, 17763, true},  // Win10 1809 / Enterprise LTSC 2019
		{10, 19041, true},  // Win10 2004
		{10, 22631, true},  // Win11 23H2
		{11, 26100, true},  // Future major
	}
	for _, tc := range cases {
		if got := SupportsOS(tc.major, tc.build); got != tc.want {
			t.Fatalf("SupportsOS(%d, %d) = %v, want %v", tc.major, tc.build, got, tc.want)
		}
	}
	if !SupportsArch("amd64") || SupportsArch("arm64") || SupportsArch("386") {
		t.Fatal("SupportsArch must allow only amd64")
	}
}

func TestIOCTLEncodingMatchesPublicHContract(t *testing.T) {
	if IOCTLPlugIn != 0x0030E004 {
		t.Fatalf("IOCTLPlugIn = 0x%08x, want 0x0030E004", IOCTLPlugIn)
	}
	if IOCTLPlugOut != 0x0030E008 {
		t.Fatalf("IOCTLPlugOut = 0x%08x, want 0x0030E008", IOCTLPlugOut)
	}
	if IOCTLUpdateModes != 0x0030E00C {
		t.Fatalf("IOCTLUpdateModes = 0x%08x, want 0x0030E00C", IOCTLUpdateModes)
	}

	var guid [16]byte
	for i := range guid {
		guid[i] = byte(i + 1)
	}
	in := EncodePlugIn(2, EDIDStandardQHD, guid)
	if len(in) != 24 {
		t.Fatalf("EncodePlugIn len = %d, want 24", len(in))
	}
	if binary.LittleEndian.Uint32(in[0:4]) != 2 || binary.LittleEndian.Uint32(in[4:8]) != EDIDStandardQHD {
		t.Fatalf("unexpected PlugIn header: %x", in[:8])
	}
	for i := 0; i < 16; i++ {
		if in[8+i] != byte(i+1) {
			t.Fatalf("PlugIn container GUID byte %d = %d, want %d", i, in[8+i], i+1)
		}
	}

	out := EncodePlugOut(3)
	if len(out) != 4 || binary.LittleEndian.Uint32(out) != 3 {
		t.Fatalf("unexpected PlugOut payload: %x", out)
	}

	modesPayload, err := EncodeUpdateModes(0, []Mode{
		{Width: 2560, Height: 1440, Sync: 120},
		{Width: 1920, Height: 1080, Sync: 60},
	})
	if err != nil {
		t.Fatalf("EncodeUpdateModes: %v", err)
	}
	if len(modesPayload) != 8+24 {
		t.Fatalf("EncodeUpdateModes len = %d, want 32", len(modesPayload))
	}
	if binary.LittleEndian.Uint32(modesPayload[4:8]) != 2 {
		t.Fatalf("mode count = %d, want 2", binary.LittleEndian.Uint32(modesPayload[4:8]))
	}
	if binary.LittleEndian.Uint32(modesPayload[8:12]) != 2560 ||
		binary.LittleEndian.Uint32(modesPayload[12:16]) != 1440 ||
		binary.LittleEndian.Uint32(modesPayload[16:20]) != 120 {
		t.Fatalf("unexpected first mode encoding: %x", modesPayload[8:20])
	}

	if _, err := EncodeUpdateModes(0, nil); err == nil {
		t.Fatal("expected error for empty mode list")
	}
}

func TestNormalizeDesiredModesClampsAndDeduplicates(t *testing.T) {
	got := NormalizeDesiredModes(Mode{Width: 1921, Height: 1081, Sync: 59})
	if len(got) < 3 {
		t.Fatalf("expected fallback modes, got %v", got)
	}
	if got[0] != (Mode{Width: 1920, Height: 1080, Sync: 60}) {
		t.Fatalf("first mode = %+v, want 1920x1080@60", got[0])
	}
	seen := make(map[Mode]bool)
	for _, m := range got {
		if seen[m] {
			t.Fatalf("duplicate mode in normalized list: %+v", m)
		}
		seen[m] = true
	}
}

func TestAdapterAndDriverPackageMatching(t *testing.T) {
	if !IsDriverPackageKey("deskpeeridddriver.inf_amd64_1234567890abcdef") {
		t.Fatal("expected DeskPeer driver package key to match")
	}
	if IsDriverPackageKey("rustdeskidddriver.inf_amd64_abcdef") {
		t.Fatal("must not match third-party driver package key")
	}
	if !IsVirtualAdapterDevicePath(`\\?\SWD#DeskPeerIdd#DeskPeerIddDriver#{1ca05180-a699-450a-9a0c-de4fbe3ddd89}`) {
		t.Fatal("expected DeskPeer SWD adapter path to match")
	}
	if IsVirtualAdapterDevicePath(`\\?\PCI#VEN_1002&DEV_1638#...`) {
		t.Fatal("physical AMD GPU path must not match virtual adapter")
	}
}

func TestParseOEMInfNamesFromPnpUtilSupportsEnglishAndChinese(t *testing.T) {
	en := `Microsoft PnP Utility

Published Name:     oem12.inf
Original Name:      other.inf
Provider Name:      Other

Published Name:     oem47.inf
Original Name:      DeskPeerIddDriver.inf
Provider Name:      DeskPeer
`
	if got := ParseOEMInfNamesFromPnpUtil(en); len(got) != 1 || got[0] != "oem47.inf" {
		t.Fatalf("English parse got %v, want [oem47.inf]", got)
	}

	zh := `Microsoft PnP 工具

发布名称:     oem88.inf
原始名称:     deskpeeridddriver.inf
提供程序名称: DeskPeer
`
	if got := ParseOEMInfNamesFromPnpUtil(zh); len(got) != 1 || got[0] != "oem88.inf" {
		t.Fatalf("Chinese parse got %v, want [oem88.inf]", got)
	}

	// CP936/GBK full-width colon (0xA3 0xBA) as emitted when pnputil runs on zh-CN Windows.
	gbk := "Microsoft PnP\r\n\r\n\xb7\xa2\xb2\xbc\xa3\xba oem91.inf\r\n\xd4\xad\xca\xbc\xa3\xba DeskPeerIddDriver.inf\r\n"
	if got := ParseOEMInfNamesFromPnpUtil(gbk); len(got) != 1 || got[0] != "oem91.inf" {
		t.Fatalf("GBK parse got %v, want [oem91.inf]", got)
	}
}

func makeTestCertDER(t *testing.T, cn string, notAfter time.Time, ekus []x509.ExtKeyUsage) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     notAfter,
		ExtKeyUsage:  ekus,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestValidateDriverCertificateEnforcesCodeSigningScope(t *testing.T) {
	now := time.Now()
	valid := makeTestCertDER(t, CertSubjectMatch, now.Add(24*time.Hour), []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning})
	if err := ValidateDriverCertificate(valid, now); err != nil {
		t.Fatalf("valid driver cert rejected: %v", err)
	}

	wrongCN := makeTestCertDER(t, "Evil Root CA", now.Add(24*time.Hour), []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning})
	if err := ValidateDriverCertificate(wrongCN, now); err == nil {
		t.Fatal("certificate with wrong CN must be rejected")
	}

	tlsMITM := makeTestCertDER(t, CertSubjectMatch, now.Add(24*time.Hour), []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning, x509.ExtKeyUsageServerAuth})
	if err := ValidateDriverCertificate(tlsMITM, now); err == nil {
		t.Fatal("certificate carrying ServerAuth EKU must be rejected to prevent TLS root abuse")
	}

	noCodeSign := makeTestCertDER(t, CertSubjectMatch, now.Add(24*time.Hour), nil)
	if err := ValidateDriverCertificate(noCodeSign, now); err == nil {
		t.Fatal("certificate without CodeSigning EKU must be rejected")
	}

	expired := makeTestCertDER(t, CertSubjectMatch, now.Add(-time.Minute), []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning})
	if err := ValidateDriverCertificate(expired, now); err == nil {
		t.Fatal("expired driver certificate must be rejected")
	}
}

func TestPnpUtilExitCodesAndINFValidation(t *testing.T) {
	for _, okCode := range []int{0, 259, 3010} {
		if !IsAcceptablePnpUtilInstallExitCode(okCode) {
			t.Fatalf("exit code %d should be accepted", okCode)
		}
	}
	for _, badCode := range []int{1, 2, 5, 1603} {
		if IsAcceptablePnpUtilInstallExitCode(badCode) {
			t.Fatalf("exit code %d must be rejected", badCode)
		}
	}
	validINF := []byte("[Standard.NTamd64]\n%DeviceName%=DeskPeerDevice_Install, DeskPeerIddDriver\nServiceBinary=%12%\\UMDF\\DeskPeerIddDriver.dll\nUmdfExtensions = IddCx0102\n")
	if err := ValidateDriverINFContent(validINF); err != nil {
		t.Fatalf("valid INF rejected: %v", err)
	}
	if err := ValidateDriverINFContent([]byte("unrelated inf")); err == nil {
		t.Fatal("unrelated INF must be rejected")
	}
}
