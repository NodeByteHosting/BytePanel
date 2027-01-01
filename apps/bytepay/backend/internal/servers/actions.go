package servers

import (
	"strconv"
	"strings"
)

type Action struct {
	Type     string
	Label    string
	URL      any
	Function any
	Text     string
}

type ServiceContext struct {
	ID         int64
	AppURL     string
	Properties map[string]*string
	Merged     map[string]*string
	Server     map[string]any
}

func set(props map[string]*string, keys ...string) bool {
	for _, k := range keys {
		if v, ok := props[k]; !ok || v == nil {
			return false
		}
	}
	return true
}

func intValue(props map[string]*string, key string) int64 {
	v, ok := props[key]
	if !ok || v == nil {
		return 0
	}
	f, _ := strconv.ParseFloat(strings.TrimSpace(*v), 64)
	return int64(f)
}

func button(label, function string) Action {
	return Action{Type: "button", Label: label, Function: function}
}

func link(label, url string) Action {
	return Action{Type: "button", Label: label, URL: url}
}

func Actions(extension string, s ServiceContext) ([]Action, bool) {
	id := strconv.FormatInt(s.ID, 10)
	switch extension {
	case "", "Plesk", "Pterodactyl", "Virtfusion":
		return nil, true
	case bytePanel:
		if !set(s.Merged, "server_id") {
			return nil, true
		}
		return []Action{button("Open in BytePanel", "ssoLink")}, true
	case "CPanel":
		if !set(s.Merged, "cpanel_username") {
			return nil, true
		}
		return []Action{button("Access cPanel", "getLoginUrl")}, true
	case "Convoy":
		return []Action{button("Go to Server", "ssoLink")}, true
	case "DirectAdmin":
		if !set(s.Merged, "directadmin_username", "directadmin_password") {
			return nil, true
		}
		return []Action{button("Access DirectAdmin", "ssoLink")}, true
	case "Enhance":
		if _, ok := s.Properties["subscription_id"]; !ok {
			return nil, true
		}
		return []Action{button("Login Control Panel", "ssoLink")}, true
	case "Hetzner":
		if intValue(s.Properties, "server_id") == 0 {
			return nil, true
		}
		return []Action{link("Manage Server", s.AppURL+"/extensions/hetzner/vps/"+id)}, true
	case "HetznerRobot":
		_, transaction := s.Properties["transaction_id"]
		_, server := s.Properties["server_number"]
		if !transaction && !server {
			return nil, true
		}
		return []Action{link("Manage Server", s.AppURL+"/extensions/ds-robot/server/"+id)}, true
	case "Linode":
		if intValue(s.Properties, "server_id") == 0 {
			return nil, true
		}
		return []Action{link("Manage Server", s.AppURL+"/extensions/linode/vps/"+id)}, true
	case "ObjectStorage":
		bucket := s.Merged["bucket_name"]
		if bucket == nil || *bucket == "" || *bucket == "0" {
			return nil, true
		}
		return []Action{
			{Type: "text", Label: "Endpoint", Text: strings.TrimRight(text(s.Server["host"]), "/")},
			{Type: "text", Label: "Bucket", Text: *bucket},
		}, true
	case "Virtualizor":
		if !set(s.Merged, "server_id") {
			return nil, true
		}
		return []Action{button("Go to Server", "ssoLink")}, true
	}
	return nil, false
}
