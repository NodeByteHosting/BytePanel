package servers

import (
	"context"
	"net/http"
	"strconv"
)

type Discovered struct {
	Key        string
	Source     string
	Name       string
	Services   []string
	NodesCount int64
}

func numberKey(v any) string {
	switch t := v.(type) {
	case float64:
		return strconv.FormatInt(int64(t), 10)
	case string:
		return t
	case nil:
		return ""
	}
	return text(v)
}

func (l *Lifecycle) DiscoverLocations(ctx context.Context, serverID int64, extension string) ([]Discovered, error) {
	settings, err := l.checkout.settings.For(ctx, serverMorph, serverID)
	if err != nil {
		return nil, err
	}
	prefix := strconv.FormatInt(serverID, 10)
	if extension == "Pterodactyl" {
		client := l.checkout.pterodactylClient(settings)
		nodes, err := client.request(ctx, http.MethodGet, "/api/application/nodes", map[string]any{"per_page": 500})
		if err != nil {
			return nil, err
		}
		counts := map[string]int64{}
		if list, ok := nodes["data"].([]any); ok {
			for _, node := range list {
				attrs, _ := node.(map[string]any)["attributes"].(map[string]any)
				counts[numberKey(attrs["location_id"])]++
			}
		}
		locations, err := client.request(ctx, http.MethodGet, "/api/application/locations", map[string]any{"per_page": 500})
		if err != nil {
			return nil, err
		}
		var out []Discovered
		list, _ := locations["data"].([]any)
		for _, item := range list {
			attrs, _ := item.(map[string]any)["attributes"].(map[string]any)
			id := numberKey(attrs["id"])
			name := text(attrs["long"])
			if name == "" || name == "0" {
				name = text(attrs["short"])
			}
			out = append(out, Discovered{Key: "pterodactyl:" + prefix + ":" + id, Source: "pterodactyl", Name: name, Services: []string{"game"}, NodesCount: counts[id]})
		}
		return dedupe(out), nil
	}
	client := l.checkout.virtfusionClient(settings)
	raw, err := client.request(ctx, http.MethodGet, "/compute/hypervisors/groups", nil)
	if err != nil {
		return nil, err
	}
	var out []Discovered
	for _, entry := range ventries(vget(raw, "data")) {
		group := entry.Value
		count := int64(len(ventries(vget(group, "hypervisors"))))
		out = append(out, Discovered{Key: "virtfusion:" + prefix + ":" + phpArrayKey(vget(group, "id")), Source: "virtfusion", Name: text(vget(group, "name")), Services: []string{"vps"}, NodesCount: count})
	}
	return dedupe(out), nil
}

func dedupe(list []Discovered) []Discovered {
	index := map[string]int{}
	var out []Discovered
	for _, d := range list {
		if i, ok := index[d.Key]; ok {
			out[i] = d
			continue
		}
		index[d.Key] = len(out)
		out = append(out, d)
	}
	return out
}

func (l *Lifecycle) TestConfig(ctx context.Context, extension string, settings map[string]any) (string, bool, bool) {
	var err error
	switch extension {
	case "Pterodactyl":
		_, err = l.checkout.pterodactylClient(settings).request(ctx, http.MethodGet, "/api/application/servers", nil)
	case "Virtfusion":
		_, err = l.checkout.virtfusionClient(settings).request(ctx, http.MethodGet, "/connect", nil)
	case bytePanel:
		_, err = l.checkout.bytepanelClient(settings).request(ctx, http.MethodGet, "/catalog", nil)
	case "ObjectStorage":
		storage, ok := l.alarikFor(settings)
		if !ok {
			return "", false, false
		}
		err = storage.Test(ctx)
	default:
		return "", false, false
	}
	if err != nil {
		return err.Error(), false, true
	}
	return "", true, true
}
