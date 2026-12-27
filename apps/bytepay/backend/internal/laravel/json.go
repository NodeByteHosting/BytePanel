package laravel

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

const timestampLayout = "2006-01-02T15:04:05.000000Z"

type Timestamp struct {
	sql.NullTime
}

func (t Timestamp) MarshalJSON() ([]byte, error) {
	if !t.Valid {
		return []byte("null"), nil
	}
	return []byte(`"` + t.Time.UTC().Format(timestampLayout) + `"`), nil
}

func TimestampOf(value time.Time) Timestamp {
	return Timestamp{sql.NullTime{Time: value, Valid: true}}
}

type Pair struct {
	Key   string
	Value any
}

type OrderedMap []Pair

func (m OrderedMap) MarshalJSON() ([]byte, error) {
	if len(m) == 0 {
		return []byte("[]"), nil
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, pair := range m {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, err := json.Marshal(pair.Key)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(pair.Value)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func WriteJSON(w http.ResponseWriter, status int, body any) {
	encoded, err := json.Marshal(body)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"message":"Server Error"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(encoded)
}

func WriteError(w http.ResponseWriter, status int, message, code string) {
	body := map[string]string{"message": message}
	if code != "" {
		body["code"] = code
	}
	WriteJSON(w, status, body)
}

func WriteValidation(w http.ResponseWriter, field, message string) {
	WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"message": message,
		"errors":  map[string][]string{field: {message}},
	})
}

type Object []Pair

func (o Object) MarshalJSON() ([]byte, error) {
	if len(o) == 0 {
		return []byte("{}"), nil
	}
	return OrderedMap(o).MarshalJSON()
}

type statusOverride struct {
	http.ResponseWriter
	from, to int
}

func (s *statusOverride) WriteHeader(code int) {
	if code == s.from {
		code = s.to
	}
	s.ResponseWriter.WriteHeader(code)
}

func WithStatus(w http.ResponseWriter, from, to int) http.ResponseWriter {
	return &statusOverride{ResponseWriter: w, from: from, to: to}
}
