package laravel

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const maxForm = 64 << 20

type FormFile struct {
	Field    string
	Key      string
	Filename string
	Data     []byte
}

type Form struct {
	Values   url.Values
	HasFiles bool
	Files    []FormFile
}

func (f *Form) FilesFor(field string) []FormFile {
	var out []FormFile
	for _, file := range f.Files {
		if file.Field == field {
			out = append(out, file)
		}
	}
	return out
}

func splitFieldName(name string) (string, string) {
	base, rest, ok := strings.Cut(name, "[")
	if !ok {
		return name, ""
	}
	return base, strings.TrimSuffix(rest, "]")
}

func ReadForm(r *http.Request) (*Form, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxForm))
	if err != nil {
		return nil, err
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	form := &Form{Values: url.Values{}}

	mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case strings.HasPrefix(mediaType, "multipart/"):
		reader := multipart.NewReader(bytes.NewReader(raw), params["boundary"])
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			if part.FileName() != "" {
				form.HasFiles = true
				data, err := io.ReadAll(io.LimitReader(part, maxForm))
				part.Close()
				if err != nil {
					return nil, err
				}
				field, key := splitFieldName(part.FormName())
				if key == "" {
					key = strconv.Itoa(len(form.FilesFor(field)))
				}
				form.Files = append(form.Files, FormFile{Field: field, Key: key, Filename: part.FileName(), Data: data})
				continue
			}
			value, err := io.ReadAll(io.LimitReader(part, maxForm))
			part.Close()
			if err != nil {
				return nil, err
			}
			form.Values.Add(part.FormName(), string(value))
		}
	case mediaType == "application/x-www-form-urlencoded":
		values, err := url.ParseQuery(string(raw))
		if err != nil {
			return nil, err
		}
		form.Values = values
	case mediaType == "application/json":
		obj := ReadInputFrom(raw)
		for _, kv := range obj {
			if s, ok := kv.Value.(string); ok {
				form.Values.Set(kv.Key, s)
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		return form, nil
	}
	for key, values := range form.Values {
		if neverTrim[key] {
			continue
		}
		for i, v := range values {
			values[i] = trimString(v)
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return form, nil
}
