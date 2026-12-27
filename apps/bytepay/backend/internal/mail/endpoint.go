package mail

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/blade"
)

type notifyRequest struct {
	Key         string                     `json:"key"`
	UserID      int64                      `json:"user_id"`
	Data        map[string]json.RawMessage `json:"data"`
	Attachments []Attachment               `json:"attachments"`
	ShowInApp   *bool                      `json:"show_in_app"`
	ShowAsPush  *bool                      `json:"show_as_push"`
	Root        string                     `json:"root"`
}

func tableFor(morph string) (string, bool) {
	for table, s := range schemas {
		if s.morph == morph {
			return table, true
		}
	}
	return "", false
}

func (l *Loader) decode(raw any) (any, error) {
	switch v := raw.(type) {
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n, nil
		}
		f, err := v.Float64()
		return f, err
	case []any:
		out := make(Collection, 0, len(v))
		for _, item := range v {
			d, err := l.decode(item)
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		return out, nil
	case map[string]any:
		if morph, ok := v["__model"].(string); ok {
			table, known := tableFor(morph)
			if !known {
				return nil, fmt.Errorf("model %s is not supported by the go mailer", morph)
			}
			id, _ := v["id"].(json.Number)
			found := l.Find(table, id.String())
			if found == nil {
				return nil, l.err
			}
			return found, nil
		}
		if price, ok := v["__price"].(map[string]any); ok {
			amount, _ := price["amount"].(json.Number)
			f, _ := amount.Float64()
			p := l.price(f, price["currency"])
			if formatted, ok := price["formatted"].(string); ok {
				p.formatted = formatted
			}
			return p, nil
		}
		if date, ok := v["__date"].(string); ok {
			t, err := time.Parse(time.RFC3339, date)
			if err != nil {
				return nil, err
			}
			return blade.Date{Time: t.In(l.location)}, nil
		}
		out := make(map[string]any, len(v))
		for k, item := range v {
			d, err := l.decode(item)
			if err != nil {
				return nil, err
			}
			out[k] = d
		}
		return out, nil
	}
	return raw, nil
}

func (n *Notifier) Endpoint(w http.ResponseWriter, r *http.Request) {
	given := r.Header.Get("X-Bridge-Key")
	if n.key == "" || subtle.ConstantTimeCompare([]byte(given), []byte(n.key)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var req notifyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&req); err != nil || req.Key == "" || req.UserID == 0 {
		http.Error(w, "invalid notification", http.StatusUnprocessableEntity)
		return
	}
	ctx := r.Context()
	loader := NewLoader(ctx, n.db, n.location)
	data := map[string]any{}
	for k, raw := range req.Data {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		d, err := loader.decode(v)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		data[k] = d
	}
	opts := Options{ShowInApp: true, ShowAsPush: true, Attachments: req.Attachments, Root: strings.TrimRight(req.Root, "/"), Deferred: true}
	if req.ShowInApp != nil {
		opts.ShowInApp = *req.ShowInApp
	}
	if req.ShowAsPush != nil {
		opts.ShowAsPush = *req.ShowAsPush
	}
	created, err := n.Send(ctx, nil, req.Key, req.UserID, data, opts)
	if err == nil {
		err = loader.Err()
	}
	if err != nil {
		n.log.Error("go mailer", "key", req.Key, "user", req.UserID, "error", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ids := make([]string, len(created))
	for i, id := range created {
		ids[i] = strconv.FormatInt(id, 10)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"notifications":[` + strings.Join(ids, ",") + `]}`))
}
