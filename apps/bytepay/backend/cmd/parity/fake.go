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

const fakeNests = `{"object":"list","data":[{"object":"nest","attributes":{"id":1,"name":"Minecraft"}},{"object":"nest","attributes":{"id":5,"name":"Source Engine"}}]}`

const fakeEggs = `{"object":"list","data":[{"object":"egg","attributes":{"id":2,"name":"Paper"}},{"object":"egg","attributes":{"id":3,"name":"Forge"}},{"object":"egg","attributes":{"id":9,"name":"Modpack"}}]}`

const fakeServer = `{"object":"server","attributes":{"id":101,"external_id":"1","identifier":"a1b2c3d4","name":"Ada world","suspended":false,"status":null,
"limits":{"memory":4096,"swap":0,"disk":20480,"io":500,"cpu":200},"feature_limits":{"databases":2,"allocations":1,"backups":3},
"user":7,"node":1,"allocation":11,
"relationships":{"allocations":{"object":"list","data":[{"object":"allocation","attributes":{"id":10,"ip":"10.0.0.5","ip_alias":null,"port":25560}},{"object":"allocation","attributes":{"id":11,"ip":"10.0.0.5","ip_alias":"play.example.test","port":25565}}]},
"egg":{"object":"egg","attributes":{"id":2,"name":"Paper"}}}}}`

const fakeResources = `{"object":"stats","attributes":{"current_state":"running","is_suspended":false,"resources":{"memory_bytes":1073741824,"cpu_absolute":37.456,"disk_bytes":5368709120,"network_rx_bytes":1234,"network_tx_bytes":5678,"uptime":3600000}}}`

const fakeEgg = `{"object":"egg","attributes":{"id":2,"name":"Paper","docker_image":"ghcr.io/parity/paper:21","startup":"java -jar {{SERVER_JARFILE}}","relationships":{"variables":{"object":"list","data":[{"object":"egg_variable","attributes":{"env_variable":"SERVER_JARFILE","default_value":"server.jar"}},{"object":"egg_variable","attributes":{"env_variable":"MINECRAFT_VERSION","default_value":"latest"}},{"object":"egg_variable","attributes":{"env_variable":"QUERY_PORT","default_value":"25565"}}]}}}}`

const fakeDeployable = `{"object":"list","data":[{"object":"node","attributes":{"id":1,"name":"node1","relationships":{"allocations":{"object":"list","data":[{"object":"allocation","attributes":{"id":20,"port":25565,"assigned":true}},{"object":"allocation","attributes":{"id":21,"port":25566,"assigned":false}},{"object":"allocation","attributes":{"id":22,"port":25570,"assigned":false}},{"object":"allocation","attributes":{"id":23,"port":25580,"assigned":false}}]}}}}]}`

func startFakePterodactyl(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}
	notFound := `{"errors":[{"code":"NotFoundHttpException","status":"404","detail":"The requested resource could not be found on the server."}]}`
	mux.HandleFunc("/api/application/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer parity-ptero-key" {
			write(w, http.StatusUnauthorized, `{"errors":[{"code":"AuthenticationException","status":"401","detail":"Unauthenticated."}]}`)
			return
		}
		path := r.URL.Path
		switch {
		case path == "/api/application/nodes":
			write(w, http.StatusOK, `{"object":"list","data":[{"object":"node","attributes":{"id":1,"name":"Node One","location_id":1}},{"object":"node","attributes":{"id":3,"name":"Node Three","location_id":2}}]}`)
		case path == "/api/application/locations":
			write(w, http.StatusOK, `{"object":"list","data":[{"object":"location","attributes":{"id":1,"short":"eu-west","long":"Amsterdam"}},{"object":"location","attributes":{"id":2,"short":"us-east","long":null}}]}`)
		case path == "/api/application/nests":
			write(w, http.StatusOK, fakeNests)
		case strings.HasPrefix(path, "/api/application/nests/") && strings.HasSuffix(path, "/eggs"):
			write(w, http.StatusOK, fakeEggs)
		case path == "/api/application/servers/external/1":
			write(w, http.StatusOK, fakeServer)
		case path == "/api/application/nodes/1":
			write(w, http.StatusOK, `{"object":"node","attributes":{"id":1,"fqdn":"node1.example.test","daemon_sftp":2022}}`)
		case path == "/api/application/users/7":
			write(w, http.StatusOK, `{"object":"user","attributes":{"id":7,"username":"ada"}}`)
		case path == "/api/application/servers/101/reinstall" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case path == "/api/application/nests/1/eggs/2":
			write(w, http.StatusOK, fakeEgg)
		case path == "/api/application/users" && r.Method == http.MethodGet:
			if r.URL.Query().Get("filter[email]") == "grace@example.com" {
				write(w, http.StatusOK, `{"object":"list","data":[{"object":"user","attributes":{"id":7,"email":"grace@example.com"}}]}`)
				return
			}
			write(w, http.StatusOK, `{"object":"list","data":[]}`)
		case path == "/api/application/users" && r.Method == http.MethodPost:
			write(w, http.StatusCreated, `{"object":"user","attributes":{"id":42}}`)
		case path == "/api/application/nodes/deployable":
			write(w, http.StatusOK, fakeDeployable)
		case path == "/api/application/servers" && r.Method == http.MethodPost:
			raw, _ := io.ReadAll(r.Body)
			var in map[string]any
			_ = json.Unmarshal(raw, &in)
			if in["name"] == "Parity digest" {
				canonical, _ := json.Marshal(in)
				sum := sha256.Sum256(canonical)
				write(w, http.StatusUnprocessableEntity, `{"errors":[{"code":"ValidationException","status":"422","detail":"digest `+hex.EncodeToString(sum[:8])+`"}]}`)
				return
			}
			write(w, http.StatusCreated, `{"object":"server","attributes":{"id":501,"identifier":"new501ab"}}`)
		case (path == "/api/application/servers/101/suspend" || path == "/api/application/servers/101/unsuspend") && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case path == "/api/application/servers/101" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			write(w, http.StatusNotFound, notFound)
		}
	})
	mux.HandleFunc("/api/client/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer parity-ptero-client" {
			write(w, http.StatusUnauthorized, `{"errors":[{"code":"AuthenticationException","status":"401","detail":"Unauthenticated."}]}`)
			return
		}
		switch r.URL.Path {
		case "/api/client/servers/a1b2c3d4/resources":
			write(w, http.StatusOK, fakeResources)
		case "/api/client/servers/a1b2c3d4/power":
			w.WriteHeader(http.StatusNoContent)
		case "/api/client/servers/a1b2c3d4/websocket":
			write(w, http.StatusOK, `{"data":{"token":"parity-socket-token","socket":"wss://node1.example.test:8080/api/servers/a1b2c3d4/ws"}}`)
		default:
			write(w, http.StatusNotFound, notFound)
		}
	})
	go http.Serve(listener, mux)
	return nil
}
