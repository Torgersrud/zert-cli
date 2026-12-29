package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// defaultHost is the server the binary itself carries — the last link
// of host resolution (the --host flag, then $ZERT_HOST, then stored
// credentials, then here), so a fresh laptop with nothing stored and
// nothing set reaches the real server and no surface ever asks for an
// address. `demo` is the interim name; the rename is recorded in
// docs/FOLLOWUPS.md. A var rather than a const for the same reason
// httpClient is one: the login suite points it at its stub server.
var defaultHost = "https://demo.zert.no"

// checkHost validates a server URL and returns it normalized as
// scheme://host[:port] (no path, query, fragment, or trailing slash).
// https is always allowed; plain http only for loopback hosts.
func checkHost(raw string) (string, error) {
	return checkHostAllowInsecure(raw, false)
}

// checkHostAllowInsecure is checkHost but also accepts plain http
// hosts when insecure is set (--insecure).
func checkHostAllowInsecure(raw string, insecure bool) (string, error) {
	if raw == "" {
		return "", errors.New("empty host")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme == "" {
		u, err = url.Parse("https://" + raw)
		if err != nil {
			return "", err
		}
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !insecure && !isLoopbackHost(u.Hostname()) {
			return "", fmt.Errorf("refusing plain http host %q: use https", raw)
		}
	default:
		return "", fmt.Errorf("unsupported scheme %q in %q: use https", u.Scheme, raw)
	}
	if u.Host == "" {
		return "", fmt.Errorf("missing host in %q", raw)
	}
	if u.User != nil {
		return "", fmt.Errorf("userinfo not allowed in host %q", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
