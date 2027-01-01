package adminapi

import (
	"fmt"
	"strings"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

type document struct {
	l        *loader
	includes []string
	fields   map[string][]string
}

func requestedAt(includes []string, prefix string) []string {
	var out []string
	seen := map[string]bool{}
	for _, inc := range includes {
		if prefix != "" && !strings.HasPrefix(inc, prefix) {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(inc, prefix), ".")
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func (d *document) requested(r *row, prefix string) []relation {
	names := requestedAt(d.includes, prefix)
	var out []relation
	for _, rel := range r.res.relations {
		if contains(names, rel.name) && r.res.renders(rel.name) && r.loaded[rel.name] {
			out = append(out, rel)
		}
	}
	return out
}

func identifier(r *row) phpstr.OrderedObject {
	return phpstr.OrderedObject{{Key: "type", Value: r.res.jsonType}, {Key: "id", Value: r.id()}}
}

func (d *document) object(r *row, prefix string) phpstr.OrderedObject {
	out := phpstr.OrderedObject{{Key: "id", Value: r.id()}, {Key: "type", Value: r.res.jsonType}}
	only, sparse := d.fields[r.res.jsonType]
	attributes := phpstr.OrderedObject{}
	for _, a := range r.res.attrs {
		if sparse && !contains(only, a.name) {
			continue
		}
		attributes = append(attributes, phpstr.KeyValue{Key: a.name, Value: d.l.value(a, r.values[a.name])})
	}
	if len(attributes) > 0 {
		out = append(out, phpstr.KeyValue{Key: "attributes", Value: attributes})
	}
	relationships := phpstr.OrderedObject{}
	for _, rel := range d.requested(r, prefix) {
		related := r.relations[rel.name]
		if rel.kind == belongsTo {
			var data any
			if len(related) > 0 {
				data = identifier(related[0])
			}
			relationships = append(relationships, phpstr.KeyValue{Key: rel.name, Value: phpstr.OrderedObject{{Key: "data", Value: data}}})
			continue
		}
		data := []any{}
		seen := map[string]bool{}
		for _, child := range related {
			key := child.res.jsonType + ":" + child.id()
			if seen[key] {
				continue
			}
			seen[key] = true
			data = append(data, identifier(child))
		}
		relationships = append(relationships, phpstr.KeyValue{Key: rel.name, Value: phpstr.OrderedObject{{Key: "data", Value: data}}})
	}
	if len(relationships) > 0 {
		out = append(out, phpstr.KeyValue{Key: "relationships", Value: relationships})
	}
	if r.res.userMeta && r.loaded["properties"] {
		props := phpstr.OrderedObject{}
		for _, p := range r.relations["properties"] {
			props = setKey(props, fmt.Sprint(p.values["key"]), p.values["value"])
		}
		var value any = props
		if len(props) == 0 {
			value = []any{}
		}
		out = append(out, phpstr.KeyValue{Key: "meta", Value: phpstr.OrderedObject{{Key: "properties", Value: value}}})
	}
	return out
}

func setKey(obj phpstr.OrderedObject, key string, value any) phpstr.OrderedObject {
	for i := range obj {
		if obj[i].Key == key {
			obj[i].Value = value
			return obj
		}
	}
	return append(obj, phpstr.KeyValue{Key: key, Value: value})
}

func join(prefix, name string) string {
	return prefix + name + "."
}

func (d *document) includedFor(roots []*row) []any {
	type entry struct {
		row    *row
		prefix string
	}
	var walk func(r *row, prefix string) []entry
	walk = func(r *row, prefix string) []entry {
		var direct, nested []entry
		rels := d.requested(r, prefix)
		for _, rel := range rels {
			for _, child := range r.relations[rel.name] {
				direct = append(direct, entry{child, join(prefix, rel.name)})
			}
		}
		for _, rel := range rels {
			for _, child := range r.relations[rel.name] {
				nested = append(nested, walk(child, join(prefix, rel.name))...)
			}
		}
		return append(direct, nested...)
	}
	var all []entry
	for _, root := range roots {
		all = append(all, walk(root, "")...)
	}
	out := []any{}
	seen := map[string]bool{}
	for _, e := range all {
		key := e.row.res.jsonType + ":" + e.row.id()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d.object(e.row, e.prefix))
	}
	return out
}
