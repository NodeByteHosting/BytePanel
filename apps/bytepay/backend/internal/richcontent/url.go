package richcontent

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var (
	brokenAbsolute = regexp.MustCompile(`(?i)^(?:https?|ftp|wss?):(/[^/]|///)`)
	bidi           = regexp.MustCompile("[‪-‮⁦-⁩]")
	schemePrefix   = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.\-]*:`)
	whitespace     = regexp.MustCompile(`\s`)
	uriParts       = regexp.MustCompile(`^(?:([^:/?#]+):)?(//[^/?#]*)?([^?#]*)(\?[^#]*)?(#.*)?$`)
	validScheme    = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.\-]*$`)
	regName        = regexp.MustCompile(`(?i)^(?:[a-z0-9\-._~!$&'()*+,;=]|%[0-9a-f]{2})*$`)
	userInfo       = regexp.MustCompile(`(?i)^(?:[a-z0-9\-._~!$&'()*+,;=:]|%[0-9a-f]{2})*$`)
	digits         = regexp.MustCompile(`^[0-9]*$`)
	unreserved     = regexp.MustCompile(`%(2[1-9A-Fa-f]|[3-7][0-9A-Fa-f]|61|62|64|65|66|7[AB]|5F)`)
	hostless       = []string{"blob", "chrome", "data", "file", "geo", "mailto", "maps", "tel", "sms", "view-source"}
)

func validHost(host string) bool {
	if host == "" {
		return true
	}
	if strings.HasPrefix(host, "[") {
		if !strings.HasSuffix(host, "]") {
			return false
		}
		inner := host[1 : len(host)-1]
		if i := strings.Index(inner, "%25"); i >= 0 {
			inner = inner[:i]
		}
		u, err := url.Parse("http://[" + inner + "]/")
		return err == nil && u.Hostname() == inner
	}
	if regName.MatchString(host) {
		return true
	}
	for _, r := range host {
		if r < 0x80 && !regName.MatchString(string(r)) {
			return false
		}
	}
	return true
}

func sanitizeURL(input string, schemes []string) (string, bool) {
	if input == "" || strings.Contains(input, `\`) || brokenAbsolute.MatchString(input) {
		return "", false
	}
	if bidi.MatchString(input) {
		return "", false
	}
	if strings.Contains(input, " ") {
		if strings.HasPrefix(input, " ") {
			return "", false
		}
		i := 0
		if p := strings.Index(input, "://"); p >= 0 {
			i = p + 3 + strings.IndexAny(input[p+3:]+"/", "/?#")
		} else if strings.HasPrefix(input, "//") {
			i = 2 + strings.IndexAny(input[2:]+"/", "/?#")
		} else if schemePrefix.MatchString(input) {
			i = len(input)
		}
		input = input[:i] + strings.ReplaceAll(input[i:], " ", "%20")
	}
	if whitespace.MatchString(input) {
		return "", false
	}
	m := uriParts.FindStringSubmatch(input)
	if m == nil {
		return "", false
	}
	scheme, authority, path := m[1], m[2], m[3]
	hasScheme := strings.Contains(input, ":") && m[1] != "" && strings.HasPrefix(input, m[1]+":")
	if hasScheme && !validScheme.MatchString(scheme) {
		return "", false
	}
	if authority != "" || strings.HasPrefix(input[len(scheme)+boolInt(hasScheme):], "//") {
		auth := strings.TrimPrefix(authority, "//")
		host := auth
		if at := strings.LastIndex(auth, "@"); at >= 0 {
			if !userInfo.MatchString(auth[:at]) {
				return "", false
			}
			host = auth[at+1:]
		}
		port := ""
		if strings.HasPrefix(host, "[") {
			if end := strings.Index(host, "]"); end >= 0 {
				if rest := host[end+1:]; strings.HasPrefix(rest, ":") {
					port = rest[1:]
				} else if rest != "" {
					return "", false
				}
				host = host[:end+1]
			}
		} else if c := strings.LastIndex(host, ":"); c >= 0 {
			host, port = host[:c], host[c+1:]
		}
		if !digits.MatchString(port) || !validHost(host) {
			return "", false
		}
		if unreserved.MatchString(host) {
			return "", false
		}
	} else {
		if strings.HasPrefix(path, "//") {
			return "", false
		}
		if !hasScheme {
			first := path
			if i := strings.Index(first, "/"); i >= 0 {
				first = first[:i]
			}
			if strings.Contains(first, ":") {
				return "", false
			}
		}
	}
	if hasScheme && !slices.Contains(schemes, scheme) {
		return "", false
	}
	return input, true
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
