package server

import (
	_ "embed"
	"strings"
)

//go:embed disposable_email_domains.txt
var disposableEmailDomainData string

var disposableEmailDomains = parseDisposableEmailDomains(disposableEmailDomainData)

func parseDisposableEmailDomains(data string) map[string]struct{} {
	domains := make(map[string]struct{})
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		domain := strings.TrimSuffix(strings.ToLower(line), ".")
		if domain != "" {
			domains[domain] = struct{}{}
		}
	}
	return domains
}

func isDisposableEmail(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndexByte(email, '@')
	if at < 0 || at == len(email)-1 {
		return false
	}

	domain := strings.TrimSuffix(email[at+1:], ".")
	for domain != "" {
		if _, blocked := disposableEmailDomains[domain]; blocked {
			return true
		}
		next := strings.IndexByte(domain, '.')
		if next < 0 {
			break
		}
		domain = domain[next+1:]
	}
	return false
}
