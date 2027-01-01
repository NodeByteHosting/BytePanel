package extensions

import (
	_ "embed"
	"encoding/json"
)

type Meta struct {
	Name        *string  `json:"name"`
	Description *string  `json:"description"`
	Version     *string  `json:"version"`
	Author      *string  `json:"author"`
	URL         *string  `json:"url"`
	Icon        *string  `json:"icon"`
	Methods     []string `json:"methods"`
}

//go:embed meta.json
var metaJSON []byte

var catalogue = func() map[string]map[string]Meta {
	out := map[string]map[string]Meta{}
	if err := json.Unmarshal(metaJSON, &out); err != nil {
		panic(err)
	}
	return out
}()

func Lookup(kind, name string) (Meta, bool) {
	meta, ok := catalogue[kind][name]
	return meta, ok
}
