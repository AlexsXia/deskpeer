//go:build !windows

package winlock

func SendSASViaService() (bool, error) { return false, nil }

func LockSessionViaService() (bool, error) { return false, nil }
