package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
)

const fakeVFServer = `{"data":{"id":77,"name":"Ada VPS","hostname":"vps.example.test","suspended":false,"state":"complete","built":"2026-01-02T03:04:05+00:00",
"settings":{"resources":{"memory":2048,"storage":20,"traffic":1500,"cpuCores":2}},
"network":{"interfaces":[{"type":"private","ipv4":[{"address":"10.1.0.2"}]},{"type":"public","ipv4":[{"address":"203.0.113.10"}],"ipv6":[{"subnet":"2001:db8::","cidr":64,"addresses":[]}]}]},
"remoteState":{"state":"running","cpu":{"percent":12},"memory":{"total":"2097152","usable":1048576},"disk":{"vda":{"allocation":5368709120,"capacity":21474836480},"vdb":{"allocation":1073741824,"capacity":0}},"flags":[]}}}`

const fakeVFVnc = `{"data":{"vnc":{"enabled":true,"hostname":"vnc.example.test","ip":"203.0.113.11","port":5901,"password":"vnc-secret","wss":{"url":"/vnc/77?token=abc"}}}}`

const fakeVFTemplates = `{"data":[{"name":"Debian","templates":[{"id":11,"name":"Debian","version":"12","variant":""},{"id":12,"name":"Debian","version":"13","variant":"minimal"}]},{"name":"Ubuntu","templates":[{"id":21,"name":"Ubuntu","version":"24.04"}]}]}`

func startFakeVirtfusion(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	write := func(w http.ResponseWriter, status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer parity-vf-key" {
			write(w, http.StatusUnauthorized, `{"message":"Unauthenticated."}`)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		post := r.Method == http.MethodPost
		switch {
		case path == "/packages" && !post:
			write(w, http.StatusOK, `{"data":[{"id":3,"name":"VPS Small","enabled":true},{"id":4,"name":"VPS Large","enabled":true}]}`)
		case path == "/compute/hypervisors/groups" && !post:
			write(w, http.StatusOK, `{"data":[{"id":2,"name":"EU Group","hypervisors":[{"id":1},{"id":2}]},{"id":6,"name":"US Group","hypervisors":[]}]}`)
		case path == "/servers/77" && !post:
			write(w, http.StatusOK, fakeVFServer)
		case path == "/servers/77/traffic":
			write(w, http.StatusOK, `{"data":{"monthly":[{"total":123456789.9}]}}`)
		case path == "/servers/77/vnc":
			write(w, http.StatusOK, fakeVFVnc)
		case path == "/servers/77/templates":
			write(w, http.StatusOK, fakeVFTemplates)
		case post && strings.HasPrefix(path, "/servers/77/power/"):
			write(w, http.StatusOK, `{"data":{}}`)
		case post && path == "/servers/77/resetPassword":
			write(w, http.StatusOK, `{"data":{"expectedPassword":"Root-Pass-1"}}`)
		case post && path == "/servers/77/build":
			write(w, http.StatusOK, `{"data":{"id":77}}`)
		case post && path == "/servers":
			raw, _ := io.ReadAll(r.Body)
			var in map[string]any
			_ = json.Unmarshal(raw, &in)
			canonical, _ := json.Marshal(in)
			sum := sha256.Sum256(canonical)
			write(w, http.StatusOK, `{"data":{"id":88,"name":"vps-`+hex.EncodeToString(sum[:6])+`","uuid":"parity"}}`)
		case post && (path == "/servers/88/suspend" || path == "/servers/88/unsuspend"):
			write(w, http.StatusOK, `{"data":{}}`)
		case r.Method == http.MethodDelete && path == "/servers/88":
			write(w, http.StatusOK, `{"data":{}}`)
		case strings.HasPrefix(path, "/users/") && strings.HasSuffix(path, "/byExtRelation"):
			write(w, http.StatusOK, `{"data":{"id":5,"admin":false}}`)
		case post && strings.HasPrefix(path, "/users/") && strings.HasSuffix(path, "/authenticationTokens"):
			write(w, http.StatusOK, `{"data":{"authentication":{"endpoint_complete":"/authenticate/token/abc"}}}`)
		case post && strings.HasPrefix(path, "/users/") && strings.HasSuffix(path, "/serverAuthenticationTokens/77"):
			write(w, http.StatusOK, `{"data":{"authentication":{"endpoint_complete":"/authenticate/token/xyz"}}}`)
		default:
			write(w, http.StatusNotFound, `{"message":"Not found."}`)
		}
	})
	go http.Serve(listener, handler)
	return nil
}
