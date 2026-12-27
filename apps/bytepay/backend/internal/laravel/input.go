package laravel

import (
	"net/http"
	"net/mail"
	"regexp"
	"strings"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var neverTrim = map[string]bool{"current_password": true, "password": true, "password_confirmation": true}

func CleanInput(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			query := r.URL.Query()
			for key, values := range query {
				if neverTrim[key] {
					continue
				}
				for i, value := range values {
					values[i] = phpstr.Trim(value)
				}
			}
			clone := *r.URL
			clone.RawQuery = query.Encode()
			r = r.Clone(r.Context())
			r.URL = &clone
		}
		next.ServeHTTP(w, r)
	})
}

func WhereNumber(names ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, name := range names {
				value := r.PathValue(name)
				if value == "" || strings.Trim(value, "0123456789") != "" {
					WriteError(w, http.StatusNotFound, "The route "+strings.TrimPrefix(r.URL.Path, "/")+" could not be found.", "")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func ValidEmail(value string) bool {
	if strings.Count(value, "@") != 1 || strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(value)
	return err == nil && addr.Address == value
}

var ulidPattern = regexp.MustCompile(`^[0-7][0-9a-hjkmnp-tv-zA-HJKMNP-TV-Z]{25}$`)

func WhereUlid(names ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, name := range names {
				if !ulidPattern.MatchString(r.PathValue(name)) {
					WriteError(w, http.StatusNotFound, "The route "+strings.TrimPrefix(r.URL.Path, "/")+" could not be found.", "")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

var uuidPattern = regexp.MustCompile(`^[\da-fA-F]{8}-[\da-fA-F]{4}-[\da-fA-F]{4}-[\da-fA-F]{4}-[\da-fA-F]{12}$`)

func WhereUuid(names ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, name := range names {
				if !uuidPattern.MatchString(r.PathValue(name)) {
					WriteError(w, http.StatusNotFound, "The route "+strings.TrimPrefix(r.URL.Path, "/")+" could not be found.", "")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func WhereMatches(name string, pattern *regexp.Regexp) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !pattern.MatchString(r.PathValue(name)) {
				WriteError(w, http.StatusNotFound, "The route "+strings.TrimPrefix(r.URL.Path, "/")+" could not be found.", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
