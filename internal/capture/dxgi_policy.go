package capture

import "fmt"

const (
	dxgiHResultAccessDenied           uint32 = 0x80070005
	dxgiHResultNotCurrentlyAvailable  uint32 = 0x887A0022
	dxgiHResultAccessLost             uint32 = 0x887A0026
	dxgiHResultSessionDisconnected    uint32 = 0x887A0028
)

// isTransientDXGIHRESULT reports whether a DXGI HRESULT indicates a
// recoverable desktop switch, UAC/lock-screen secure desktop transition, or
// session disconnect rather than permanent DXGI unavailability.
func isTransientDXGIHRESULT(hr uint32) bool {
	switch hr {
	case dxgiHResultAccessLost,
		dxgiHResultAccessDenied,
		dxgiHResultSessionDisconnected,
		dxgiHResultNotCurrentlyAvailable:
		return true
	default:
		return false
	}
}

func classifyDXGIHRESULT(op string, hr uint32) error {
	if isTransientDXGIHRESULT(hr) {
		return fmt.Errorf("%w: %s failed: 0x%08x", ErrDXGIAccessLost, op, hr)
	}
	return fmt.Errorf("%s failed: 0x%08x", op, hr)
}
