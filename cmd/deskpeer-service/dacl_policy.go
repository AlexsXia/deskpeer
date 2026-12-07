package main

import "syngnat.top/deskpeer/internal/winlock"

func buildPrivateServiceLogSDDL() string {
	return winlock.BuildPrivateServiceLogSDDL()
}

func filterValidUserSIDs(sids ...string) []string {
	return winlock.FilterValidUserSIDs(sids...)
}

func buildSharedServiceDirSDDL(sids ...string) string {
	return winlock.BuildSharedServiceDirSDDL(sids...)
}

func buildSharedServiceFileSDDL(sids ...string) string {
	return winlock.BuildSharedServiceFileSDDL(sids...)
}

func resolveServiceDataOwnerSID(configuredOwnerSID, activeConsoleSID string) string {
	return winlock.ResolveServiceDataOwnerSID(configuredOwnerSID, activeConsoleSID)
}

func isValidSIDString(sid string) bool {
	return winlock.IsValidUserSIDString(sid)
}
