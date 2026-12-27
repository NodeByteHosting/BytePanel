package laravel

import (
	"net"
	"net/http"
	"strings"
)

func TrustsProxy(r *http.Request, trusted []string) bool {
	if len(trusted) == 0 {
		return false
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	ip := net.ParseIP(peer)
	for _, entry := range trusted {
		entry = strings.TrimSpace(entry)
		switch {
		case entry == "*":
			return true
		case strings.Contains(entry, "/"):
			if _, network, err := net.ParseCIDR(entry); err == nil && ip != nil && network.Contains(ip) {
				return true
			}
		case ip != nil && ip.Equal(net.ParseIP(entry)):
			return true
		}
	}
	return false
}

func RequestURL(r *http.Request, trusted []string) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host

	if TrustsProxy(r, trusted) {
		if proto := firstValue(r.Header.Get("X-Forwarded-Proto")); proto != "" {
			scheme = strings.ToLower(proto)
		}
		if forwarded := firstValue(r.Header.Get("X-Forwarded-Host")); forwarded != "" {
			host = forwarded
		}
		if port := firstValue(r.Header.Get("X-Forwarded-Port")); port != "" {
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			if !(scheme == "http" && port == "80") && !(scheme == "https" && port == "443") {
				host = net.JoinHostPort(host, port)
			}
		}
	}

	if h, port, err := net.SplitHostPort(host); err == nil {
		if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
			host = h
		}
	}
	return scheme + "://" + strings.ToLower(host) + r.URL.Path
}

func firstValue(header string) string {
	value, _, _ := strings.Cut(header, ",")
	return strings.TrimSpace(value)
}

func StorageURL(path string) string {
	url := "/storage/" + path
	if strings.Contains(url, "/storage/public/") {
		url = strings.Replace(url, "/public/", "/", 1)
	}
	return url
}

func trustsAddress(addr string, trusted []string) bool {
	ip := net.ParseIP(addr)
	for _, entry := range trusted {
		entry = strings.TrimSpace(entry)
		switch {
		case entry == "*":
			return true
		case strings.Contains(entry, "/"):
			if _, network, err := net.ParseCIDR(entry); err == nil && ip != nil && network.Contains(ip) {
				return true
			}
		case ip != nil && ip.Equal(net.ParseIP(entry)):
			return true
		}
	}
	return false
}

func ClientIP(r *http.Request, trusted []string) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if !TrustsProxy(r, trusted) {
		return peer
	}
	var hops []string
	for _, header := range r.Header.Values("X-Forwarded-For") {
		for _, part := range strings.Split(header, ",") {
			if part = strings.TrimSpace(part); part != "" {
				hops = append(hops, part)
			}
		}
	}
	if len(hops) == 0 {
		return peer
	}
	for i := len(hops) - 1; i >= 0; i-- {
		if net.ParseIP(hops[i]) == nil {
			continue
		}
		if !trustsAddress(hops[i], trusted) {
			return hops[i]
		}
	}
	return hops[0]
}
