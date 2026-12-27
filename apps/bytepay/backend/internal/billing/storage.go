package billing

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
)

var (
	storageExpiryDays    = []int64{0, 1, 7, 30, 90, 365}
	storageShareExpiries = []int64{3600, 86400, 259200, 604800}
	storageCorsMethods   = []any{"GET", "HEAD", "PUT", "POST", "DELETE"}
	xmlMessage           = regexp.MustCompile(`(?s)<Message>(.*?)</Message>`)
	controlChars         = regexp.MustCompile(`[\x00-\x1F\x7F]`)
	contentTypePattern   = regexp.MustCompile(`^[\w.+-]+/[\w.+-]+$`)
	keyNameStrip         = regexp.MustCompile(`[^A-Za-z0-9_-]`)
)

const (
	storagePartMax   = 64 * 1024 * 1024
	storageZipFiles  = 1000
	storageZipBytes  = 2 * 1024 * 1024 * 1024
	storageMoveFiles = 1000
	storageCopyBytes = 5 * 1024 * 1024 * 1024
)

type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string { return e.message }

func abort(status int, message string) error { return &httpError{status, message} }

func (h *Handlers) WithObjectStorage(l *servers.Lifecycle, rec servers.Recorder) *Handlers {
	h.lifecycle, h.storageRecorder = l, rec
	return h
}

type storageTarget struct {
	call    *servers.StorageCall
	service *servers.Service
	bucket  string
	input   phpstr.OrderedObject
	r       *http.Request
}

func (h *Handlers) storageTarget(w http.ResponseWriter, r *http.Request) (*storageTarget, bool) {
	ctx := r.Context()
	if h.lifecycle == nil {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Service`, raw)
		return nil, false
	}
	s, err := h.lifecycle.Load(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Service`, raw)
		return nil, false
	}
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	if s.UserID != userID(r) {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return nil, false
	}
	if s.Status != "active" {
		laravel.WriteError(w, http.StatusForbidden, "This service is not active.", "")
		return nil, false
	}
	if s.ServerID == 0 || s.Extension != "ObjectStorage" {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return nil, false
	}
	call, err := h.lifecycle.Storage(r, h.storageRecorder, s)
	if errors.Is(err, servers.ErrNotPorted) {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	bucket, provisioned, err := call.Provisioned(ctx)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	if !provisioned {
		laravel.WriteError(w, http.StatusConflict, "Storage is not provisioned yet.", "")
		return nil, false
	}
	return &storageTarget{call: call, service: s, bucket: bucket, r: r}, true
}

func writePHPJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write([]byte(phpstr.JSONEncode(body)))
}

func friendlyStorageError(err error) string {
	message := err.Error()
	if m := xmlMessage.FindStringSubmatch(message); m != nil {
		return phpstr.HTMLEntityDecode(m[1])
	}
	if strings.HasPrefix(message, "Storage ") {
		return "Storage request failed. Please try again."
	}
	return message
}

func (h *Handlers) storageAction(action func(ctx context.Context, t *storageTarget) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t, ok := h.storageTarget(w, r)
		if !ok {
			return
		}
		t.input = laravel.BufferInput(r)
		result, err := action(r.Context(), t)
		var he *httpError
		switch {
		case errors.As(err, &he):
			laravel.WriteError(w, he.status, he.message, "")
		case err != nil:
			h.log.Warn("[ObjectStorage] "+err.Error(), "service", t.service.ID)
			writePHPJSON(w, http.StatusUnprocessableEntity, phpstr.OrderedObject{{Key: "message", Value: friendlyStorageError(err)}})
		default:
			writePHPJSON(w, http.StatusOK, result)
		}
	}
}

func objectKey(v any) (string, error) {
	key := phpText(v)
	if key == "" || len(key) > 1024 || strings.HasPrefix(key, "/") || controlChars.MatchString(key) || slices.ContainsFunc(strings.Split(key, "/"), func(s string) bool { return s == "." || s == ".." }) {
		return "", abort(http.StatusUnprocessableEntity, "Invalid file name.")
	}
	return key, nil
}

func folderPath(v any, allowRoot bool) (string, error) {
	p := strings.Trim(phpText(v), "/")
	if p == "" {
		if allowRoot {
			return "", nil
		}
		return "", abort(http.StatusUnprocessableEntity, "Invalid folder name.")
	}
	return objectKey(p + "/")
}

func opaqueID(v any) (string, error) {
	id := phpText(v)
	if id == "" || len(id) > 1024 || controlChars.MatchString(id) {
		return "", abort(http.StatusUnprocessableEntity, "Invalid request.")
	}
	return id, nil
}

func phpText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "1"
		}
		return ""
	case json.Number:
		return t.String()
	}
	return fmt.Sprint(v)
}

func phpIntOf(v any) int64 {
	s := strings.TrimSpace(phpText(v))
	if b, ok := v.(bool); ok && b {
		return 1
	}
	end := 0
	if end < len(s) && (s[end] == '-' || s[end] == '+') {
		end++
	}
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, _ := strconv.ParseInt(s[:end], 10, 64)
	if end < len(s) && (s[end] == '.' || s[end] == 'e' || s[end] == 'E') {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int64(f)
		}
	}
	return n
}

func asList(v any) []any {
	switch t := v.(type) {
	case nil:
		return []any{}
	case []any:
		return t
	case phpstr.OrderedObject:
		out := make([]any, len(t))
		for i, kv := range t {
			out[i] = kv.Value
		}
		return out
	}
	return []any{v}
}

func requestBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case json.Number:
		return t.String() == "1"
	case string:
		switch strings.ToLower(t) {
		case "1", "true", "on", "yes":
			return true
		}
	}
	return false
}

func (t *storageTarget) field(key string) (any, bool) { return laravel.Field(t.input, key) }

func (t *storageTarget) query(key string) (string, bool) {
	values, ok := t.r.URL.Query()[key]
	if !ok || len(values) == 0 {
		return "", false
	}
	return strings.TrimSpace(values[len(values)-1]), true
}

func (t *storageTarget) queryValue(key string) any {
	v, ok := t.query(key)
	if !ok || v == "" {
		return nil
	}
	return v
}

func (t *storageTarget) client(ctx context.Context) (*servers.S3Client, error) {
	return t.call.Client(ctx)
}

func maxKeys(s *servers.Service) int64 {
	return phpIntOf(s.Product["max_keys"])
}

func (h *Handlers) StorageOverview(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		used := t.call.UsedBytes(ctx, t.bucket)
		var usedValue any
		if used != nil {
			usedValue = *used
		}
		var quota int64
		if raw := t.service.Properties["quota_gb"]; raw != nil {
			quota = phpIntOf(*raw)
		}
		keys, err := t.call.AccessKeys(ctx)
		if err != nil {
			return nil, err
		}
		keyList := make([]any, len(keys))
		for i, k := range keys {
			keyList[i] = k
		}
		settings, err := t.call.SettingsForCustomer(ctx)
		if err != nil {
			return nil, err
		}
		expiry := make([]any, len(storageExpiryDays))
		for i, d := range storageExpiryDays {
			expiry[i] = d
		}
		shares := make([]any, len(storageShareExpiries))
		for i, d := range storageShareExpiries {
			shares[i] = d
		}
		access := make([]any, len(servers.KeyAccess))
		for i, a := range servers.KeyAccess {
			access[i] = a
		}
		return phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{
			{Key: "provider", Value: t.call.ProviderName()},
			{Key: "capabilities", Value: servers.StorageCapabilities()},
			{Key: "bucket", Value: t.bucket},
			{Key: "endpoint", Value: t.call.Endpoint()},
			{Key: "region", Value: t.call.Region()},
			{Key: "quota_bytes", Value: quota * 1024 * 1024 * 1024},
			{Key: "used_bytes", Value: usedValue},
			{Key: "max_keys", Value: maxKeys(t.service)},
			{Key: "keys", Value: keyList},
			{Key: "settings", Value: settings},
			{Key: "limits", Value: phpstr.OrderedObject{
				{Key: "key_expiry_days", Value: expiry},
				{Key: "key_access", Value: access},
				{Key: "share_expiries", Value: shares},
				{Key: "public_folders", Value: int64(10)},
				{Key: "expire_rules", Value: int64(20)},
				{Key: "cors_origins", Value: int64(20)},
				{Key: "cors_methods", Value: storageCorsMethods},
				{Key: "part_size", Value: int64(5 * 1024 * 1024)},
			}},
		}}}, nil
	})(w, r)
}

func attachmentDisposition(name string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name)
	return `attachment; filename="` + escaped + `"; filename*=UTF-8''` + rawURLEncode(name)
}

func rawURLEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func phpBasename(p string) string {
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func (h *Handlers) StorageDownloadLink(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		key, err := objectKey(t.queryValue("key"))
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		q := [][2]string{}
		if v, ok := t.query("versionId"); ok {
			id, err := opaqueID(v)
			if err != nil {
				return nil, err
			}
			q = append(q, [2]string{"versionId", id})
		}
		q = append(q, [2]string{"response-content-disposition", attachmentDisposition(phpBasename(key))})
		return phpstr.OrderedObject{{Key: "url", Value: client.Presign(http.MethodGet, client.ObjectPath(t.bucket, key), 300, q)}}, nil
	})(w, r)
}

func (h *Handlers) StorageFiles(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		prefix, err := folderPath(t.queryValue("prefix"), true)
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		token, _ := t.query("token")
		slash := "/"
		listing, err := client.ListObjects(ctx, t.bucket, prefix, 500, &slash, token)
		if err != nil {
			return nil, err
		}
		folders := []any{}
		for _, f := range listing.Folders {
			folders = append(folders, phpstr.OrderedObject{{Key: "prefix", Value: f}, {Key: "name", Value: strings.TrimRight(strings.TrimPrefix(f, prefix), "/")}})
		}
		files := []any{}
		for _, o := range listing.Objects {
			if o.Key == prefix {
				continue
			}
			files = append(files, phpstr.OrderedObject{{Key: "key", Value: o.Key}, {Key: "name", Value: o.Key[min(len(prefix), len(o.Key)):]}, {Key: "size", Value: o.Size}, {Key: "lastModified", Value: o.LastModified}})
		}
		var next any
		if listing.NextToken != "" {
			next = listing.NextToken
		}
		return phpstr.OrderedObject{{Key: "folders", Value: folders}, {Key: "files", Value: files}, {Key: "nextToken", Value: next}}, nil
	})(w, r)
}

var okResult = phpstr.OrderedObject{{Key: "ok", Value: true}}

func (h *Handlers) StorageCreateFolder(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		v, _ := t.field("path")
		p, err := folderPath(v, false)
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		return okResult, client.PutObject(ctx, t.bucket, p, nil, "")
	})(w, r)
}

func (h *Handlers) StorageDelete(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		raw, _ := t.field("keys")
		keys := []string{}
		for _, k := range asList(raw) {
			key, err := objectKey(k)
			if err != nil {
				return nil, err
			}
			keys = append(keys, key)
		}
		if err := client.DeleteObjects(ctx, t.bucket, keys); err != nil {
			return nil, err
		}
		folders, _ := t.field("folders")
		for _, f := range asList(folders) {
			p, err := folderPath(f, false)
			if err != nil {
				return nil, err
			}
			if err := client.DeletePrefix(ctx, t.bucket, p); err != nil {
				return nil, err
			}
		}
		return okResult, nil
	})(w, r)
}

func (h *Handlers) StorageZip(w http.ResponseWriter, r *http.Request) {
	t, ok := h.storageTarget(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	t.input = laravel.BufferInput(r)
	fail := func(err error) {
		var he *httpError
		if errors.As(err, &he) {
			laravel.WriteError(w, he.status, he.message, "")
			return
		}
		h.fail(w, err)
	}
	client, err := t.client(ctx)
	if err != nil {
		fail(err)
		return
	}
	baseRaw, _ := t.field("base")
	base, err := folderPath(baseRaw, true)
	if err != nil {
		fail(err)
		return
	}
	type entry struct {
		key  string
		size *int64
	}
	objects := []entry{}
	keys, _ := t.field("keys")
	for _, k := range asList(keys) {
		key, err := objectKey(k)
		if err != nil {
			fail(err)
			return
		}
		objects = append(objects, entry{key: key})
	}
	folders, _ := t.field("folders")
collect:
	for _, f := range asList(folders) {
		prefix, err := folderPath(f, false)
		if err != nil {
			fail(err)
			return
		}
		token := ""
		for {
			listing, err := client.ListObjects(ctx, t.bucket, prefix, 1000, nil, token)
			if err != nil {
				fail(err)
				return
			}
			for _, o := range listing.Objects {
				size := o.Size
				objects = append(objects, entry{key: o.Key, size: &size})
			}
			token = listing.NextToken
			if len(objects) > storageZipFiles {
				break collect
			}
			if token == "" {
				break
			}
		}
	}
	if len(objects) == 0 {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Nothing selected.", "")
		return
	}
	var total int64
	for _, o := range objects {
		if o.size != nil {
			total += *o.size
		}
	}
	if len(objects) > storageZipFiles || total > storageZipBytes {
		laravel.WriteError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Selection too large to download as a zip (max %d files / 2 GB). Use rclone or the AWS CLI instead.", storageZipFiles), "")
		return
	}
	if check, _ := t.field("check"); requestBool(check) {
		writePHPJSON(w, http.StatusOK, phpstr.OrderedObject{{Key: "ok", Value: true}, {Key: "files", Value: int64(len(objects))}})
		return
	}
	archive, err := os.CreateTemp("", "storage-zip-*.zip")
	if err != nil {
		h.fail(w, err)
		return
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	zw := zip.NewWriter(archive)
	build := func() error {
		for _, o := range objects {
			name := o.key
			if strings.HasPrefix(o.key, base) {
				name = o.key[len(base):]
			}
			if strings.HasSuffix(o.key, "/") {
				if _, err := zw.Create(strings.TrimRight(name, "/") + "/"); err != nil {
					return err
				}
				continue
			}
			f, err := zw.Create(name)
			if err != nil {
				return err
			}
			if err := client.Download(ctx, t.bucket, o.key, f); err != nil {
				return err
			}
		}
		return zw.Close()
	}
	if err := build(); err != nil {
		h.log.Warn("[ObjectStorage] zip failed: "+err.Error(), "service", t.service.ID)
		laravel.WriteError(w, http.StatusBadGateway, "Could not build the zip. Please try again.", "")
		return
	}
	name := strings.TrimSpace(phpBasename(strings.TrimRight(base, "/")))
	if name == "" {
		name = t.bucket
	}
	info, err := archive.Stat()
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Content-Disposition", `attachment; filename=`+name+`.zip`)
	w.WriteHeader(http.StatusOK)
	io.Copy(w, archive)
}

func (h *Handlers) StorageStartUpload(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		if !servers.StorageCapable("quota") {
			var quota int64
			if raw := t.service.Properties["quota_gb"]; raw != nil {
				quota = phpIntOf(*raw) * 1024 * 1024 * 1024
			}
			used := t.call.UsedBytes(ctx, t.bucket)
			size, _ := t.field("size")
			if quota > 0 && used != nil && *used+max(0, phpIntOf(size)) > quota {
				return nil, abort(http.StatusUnprocessableEntity, "Your storage is full. Delete some files or upgrade your plan.")
			}
		}
		rawKey, _ := t.field("key")
		key, err := objectKey(rawKey)
		if err != nil {
			return nil, err
		}
		rawType, _ := t.field("contentType")
		contentType := phpText(rawType)
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		if !contentTypePattern.MatchString(contentType) {
			contentType = "application/octet-stream"
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		id, err := client.CreateMultipartUpload(ctx, t.bucket, key, contentType)
		return phpstr.OrderedObject{{Key: "uploadId", Value: id}}, err
	})(w, r)
}

func (h *Handlers) StorageUploadPart(w http.ResponseWriter, r *http.Request) {
	t, ok := h.storageTarget(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	body, err := io.ReadAll(io.LimitReader(r.Body, storagePartMax+1))
	if err != nil {
		h.fail(w, err)
		return
	}
	result, err := func() (any, error) {
		part := phpIntOf(t.queryValue("part"))
		if part < 1 || part > 10000 {
			return nil, abort(http.StatusUnprocessableEntity, "Invalid part number.")
		}
		if len(body) == 0 || len(body) > storagePartMax {
			return nil, abort(http.StatusUnprocessableEntity, "Invalid part size.")
		}
		key, err := objectKey(t.queryValue("key"))
		if err != nil {
			return nil, err
		}
		upload, err := opaqueID(t.queryValue("uploadId"))
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		etag, err := client.UploadPart(ctx, t.bucket, key, upload, int(part), body)
		return phpstr.OrderedObject{{Key: "etag", Value: etag}}, err
	}()
	var he *httpError
	switch {
	case errors.As(err, &he):
		laravel.WriteError(w, he.status, he.message, "")
	case err != nil:
		h.log.Warn("[ObjectStorage] "+err.Error(), "service", t.service.ID)
		writePHPJSON(w, http.StatusUnprocessableEntity, phpstr.OrderedObject{{Key: "message", Value: friendlyStorageError(err)}})
	default:
		writePHPJSON(w, http.StatusOK, result)
	}
}

func (h *Handlers) StorageCompleteUpload(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		raw, _ := t.field("parts")
		parts := map[int]string{}
		switch p := raw.(type) {
		case phpstr.OrderedObject:
			for _, kv := range p {
				parts[int(phpIntOf(kv.Key))] = phpText(kv.Value)
			}
		default:
			for i, v := range asList(raw) {
				parts[i] = phpText(v)
			}
		}
		if len(parts) == 0 {
			return nil, abort(http.StatusUnprocessableEntity, "No parts uploaded.")
		}
		rawKey, _ := t.field("key")
		key, err := objectKey(rawKey)
		if err != nil {
			return nil, err
		}
		rawID, _ := t.field("uploadId")
		upload, err := opaqueID(rawID)
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		return okResult, client.CompleteMultipartUpload(ctx, t.bucket, key, upload, parts)
	})(w, r)
}

func (h *Handlers) StorageAbortUpload(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		rawKey, _ := t.field("key")
		key, err := objectKey(rawKey)
		if err != nil {
			return nil, err
		}
		rawID, _ := t.field("uploadId")
		upload, err := opaqueID(rawID)
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		return okResult, client.AbortMultipartUpload(ctx, t.bucket, key, upload)
	})(w, r)
}

func objectExists(ctx context.Context, client *servers.S3Client, bucket, key string) (bool, error) {
	_, err := client.HeadObject(ctx, bucket, key)
	if err != nil && strings.Contains(err.Error(), "HTTP 404") {
		return false, nil
	}
	return err == nil, err
}

func (h *Handlers) StorageMove(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		fromRaw, _ := t.field("from")
		toRaw, _ := t.field("to")
		if folder, _ := t.field("folder"); !requestBool(folder) {
			from, err := objectKey(fromRaw)
			if err != nil {
				return nil, err
			}
			to, err := objectKey(toRaw)
			if err != nil {
				return nil, err
			}
			if from == to {
				return okResult, nil
			}
			exists, err := objectExists(ctx, client, t.bucket, to)
			if err != nil {
				return nil, err
			}
			if exists {
				return nil, abort(http.StatusUnprocessableEntity, `"`+to+`" already exists.`)
			}
			size, err := client.HeadObject(ctx, t.bucket, from)
			if err != nil {
				return nil, err
			}
			if size > storageCopyBytes {
				return nil, abort(http.StatusUnprocessableEntity, "Files over 5 GB can't be renamed here. Use rclone or the AWS CLI instead.")
			}
			if err := client.CopyObject(ctx, t.bucket, from, to, ""); err != nil {
				return nil, err
			}
			return okResult, client.DeleteObjects(ctx, t.bucket, []string{from})
		}
		from, err := folderPath(fromRaw, false)
		if err != nil {
			return nil, err
		}
		to, err := folderPath(toRaw, false)
		if err != nil {
			return nil, err
		}
		if from == to {
			return okResult, nil
		}
		if strings.HasPrefix(to, from) {
			return nil, abort(http.StatusUnprocessableEntity, "A folder can't be moved inside itself.")
		}
		existing, err := client.ListObjects(ctx, t.bucket, to, 1, nil, "")
		if err != nil {
			return nil, err
		}
		if len(existing.Objects) > 0 {
			return nil, abort(http.StatusUnprocessableEntity, `A folder named "`+strings.TrimRight(to, "/")+`" already exists.`)
		}
		objects := []servers.S3Object{}
		token := ""
		for {
			listing, err := client.ListObjects(ctx, t.bucket, from, 1000, nil, token)
			if err != nil {
				return nil, err
			}
			objects = append(objects, listing.Objects...)
			token = listing.NextToken
			if token == "" || len(objects) > storageMoveFiles {
				break
			}
		}
		if len(objects) > storageMoveFiles {
			return nil, abort(http.StatusUnprocessableEntity, fmt.Sprintf("Folders with more than %d files can't be moved here. Use rclone or the AWS CLI instead.", storageMoveFiles))
		}
		for _, o := range objects {
			if o.Size > storageCopyBytes {
				return nil, abort(http.StatusUnprocessableEntity, "This folder contains files over 5 GB, which can't be moved here. Use rclone or the AWS CLI instead.")
			}
		}
		keys := make([]string, len(objects))
		for i, o := range objects {
			if err := client.CopyObject(ctx, t.bucket, o.Key, to+o.Key[len(from):], ""); err != nil {
				return nil, err
			}
			keys[i] = o.Key
		}
		if err := client.DeleteObjects(ctx, t.bucket, keys); err != nil {
			return nil, err
		}
		return phpstr.OrderedObject{{Key: "ok", Value: true}, {Key: "moved", Value: int64(len(objects))}}, nil
	})(w, r)
}

func (h *Handlers) StorageShare(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		rawKey, _ := t.field("key")
		key, err := objectKey(rawKey)
		if err != nil {
			return nil, err
		}
		rawExpires, _ := t.field("expires")
		seconds := phpIntOf(rawExpires)
		if !slices.Contains(storageShareExpiries, seconds) {
			return nil, abort(http.StatusUnprocessableEntity, "Invalid expiry.")
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		exists, err := objectExists(ctx, client, t.bucket, key)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, abort(http.StatusNotFound, "File not found.")
		}
		link, err := t.call.ShareLink(ctx, t.bucket, key, int(seconds))
		if err != nil {
			return nil, err
		}
		return phpstr.OrderedObject{{Key: "url", Value: link}, {Key: "expiresAt", Value: time.Now().In(h.location).Add(time.Duration(seconds) * time.Second).Format("2006-01-02T15:04:05-07:00")}}, nil
	})(w, r)
}

func versionsOf(ctx context.Context, client *servers.S3Client, bucket, key string) ([]servers.S3Version, error) {
	all, _, err := client.ListObjectVersions(ctx, bucket, key, 1000)
	if err != nil {
		return nil, err
	}
	out := []servers.S3Version{}
	for _, v := range all {
		if v.Key == key {
			out = append(out, v)
		}
	}
	return out, nil
}

func versionList(list []servers.S3Version) []any {
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = phpstr.OrderedObject{{Key: "key", Value: v.Key}, {Key: "versionId", Value: v.VersionID}, {Key: "isLatest", Value: v.IsLatest},
			{Key: "deleteMarker", Value: v.DeleteMarker}, {Key: "size", Value: v.Size}, {Key: "lastModified", Value: v.LastModified}}
	}
	return out
}

func (h *Handlers) StorageVersions(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		key, err := objectKey(t.queryValue("key"))
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		list, err := versionsOf(ctx, client, t.bucket, key)
		if err != nil {
			return nil, err
		}
		return phpstr.OrderedObject{{Key: "versions", Value: versionList(list)}}, nil
	})(w, r)
}

func (h *Handlers) StorageRestoreVersion(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		rawKey, _ := t.field("key")
		key, err := objectKey(rawKey)
		if err != nil {
			return nil, err
		}
		rawID, _ := t.field("versionId")
		version, err := opaqueID(rawID)
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		return okResult, client.CopyObject(ctx, t.bucket, key, key, version)
	})(w, r)
}

func (h *Handlers) StorageDeleteVersion(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		rawKey, _ := t.field("key")
		key, err := objectKey(rawKey)
		if err != nil {
			return nil, err
		}
		rawID, _ := t.field("versionId")
		version, err := opaqueID(rawID)
		if err != nil {
			return nil, err
		}
		return okResult, client.DeleteObjectVersion(ctx, t.bucket, key, version)
	})(w, r)
}

func (h *Handlers) StorageDeleted(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		prefix, err := folderPath(t.queryValue("prefix"), true)
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		versions, truncated, err := client.ListObjectVersions(ctx, t.bucket, prefix, 1000)
		if err != nil {
			return nil, err
		}
		order := []string{}
		byKey := map[string][]servers.S3Version{}
		for _, v := range versions {
			if _, seen := byKey[v.Key]; !seen {
				order = append(order, v.Key)
			}
			byKey[v.Key] = append(byKey[v.Key], v)
		}
		items := []any{}
		for _, key := range order {
			var latest, data *servers.S3Version
			for i := range byKey[key] {
				v := &byKey[key][i]
				if latest == nil && v.IsLatest {
					latest = v
				}
				if data == nil && !v.DeleteMarker {
					data = v
				}
			}
			if latest == nil || !latest.DeleteMarker || data == nil || strings.HasSuffix(key, "/") {
				continue
			}
			items = append(items, phpstr.OrderedObject{{Key: "key", Value: key}, {Key: "name", Value: key[min(len(prefix), len(key)):]},
				{Key: "deletedAt", Value: latest.LastModified}, {Key: "markerId", Value: latest.VersionID}, {Key: "size", Value: data.Size}})
		}
		return phpstr.OrderedObject{{Key: "files", Value: items}, {Key: "truncated", Value: truncated}}, nil
	})(w, r)
}

func (h *Handlers) StorageUndelete(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		rawKey, _ := t.field("key")
		key, err := objectKey(rawKey)
		if err != nil {
			return nil, err
		}
		rawID, _ := t.field("markerId")
		marker, err := opaqueID(rawID)
		if err != nil {
			return nil, err
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		list, err := versionsOf(ctx, client, t.bucket, key)
		if err != nil {
			return nil, err
		}
		found := false
		for _, v := range list {
			if v.VersionID == marker {
				found = v.DeleteMarker
				break
			}
		}
		if !found {
			return nil, abort(http.StatusUnprocessableEntity, "Nothing to restore.")
		}
		return okResult, client.DeleteObjectVersion(ctx, t.bucket, key, marker)
	})(w, r)
}

func storageKeyName(v any) string {
	name := keyNameStrip.ReplaceAllString(strings.NewReplacer(" ", "-", ".", "-").Replace(strings.TrimSpace(phpText(v))), "")
	if name != "" && !(name[0] >= 'A' && name[0] <= 'Z' || name[0] >= 'a' && name[0] <= 'z') {
		name = "key-" + name
	}
	if len(name) > 32 {
		name = name[:32]
	}
	return name
}

func (h *Handlers) StorageCreateKey(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		access := "full"
		if v, ok := t.field("access"); ok {
			access = phpText(v)
		}
		var days int64
		if v, ok := t.field("expiresDays"); ok {
			days = phpIntOf(v)
		}
		if !slices.Contains(servers.KeyAccess, access) {
			return nil, abort(http.StatusUnprocessableEntity, "Invalid access level.")
		}
		if !slices.Contains(storageExpiryDays, days) {
			return nil, abort(http.StatusUnprocessableEntity, "Invalid expiry.")
		}
		name, _ := t.field("name")
		var prefixRaw any = ""
		if v, ok := t.field("prefix"); ok {
			prefixRaw = v
		}
		prefix, err := folderPath(prefixRaw, true)
		if err != nil {
			return nil, err
		}
		key, err := t.call.CreateAccessKey(ctx, maxKeys(t.service), storageKeyName(name), access, prefix, days)
		if err != nil {
			return nil, err
		}
		var value any
		if key != nil {
			value = key
		}
		return phpstr.OrderedObject{{Key: "key", Value: value}}, nil
	})(w, r)
}

func (h *Handlers) StorageUpdateKey(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		var enabled *bool
		if v, ok := t.field("enabled"); ok {
			b := requestBool(v)
			enabled = &b
		}
		var name *string
		if v, ok := t.field("name"); ok {
			n := storageKeyName(v)
			name = &n
		}
		return okResult, t.call.UpdateAccessKey(ctx, r.PathValue("accessKey"), enabled, name)
	})(w, r)
}

func (h *Handlers) StorageDeleteKey(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		return okResult, t.call.DeleteAccessKey(ctx, r.PathValue("accessKey"))
	})(w, r)
}

func (h *Handlers) StorageSettings(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		return t.call.SettingsForCustomer(ctx)
	})(w, r)
}

func storageDays(v any) (int64, error) {
	var n int64
	valid := false
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			n, valid = i, true
		}
	case string:
		if i, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64); err == nil {
			n, valid = i, true
		}
	case bool:
		if t {
			n, valid = 1, true
		}
	}
	if !valid || n < 1 || n > 3650 {
		return 0, abort(http.StatusUnprocessableEntity, "Days must be between 1 and 3650.")
	}
	return n, nil
}

func (h *Handlers) StorageVersioning(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		if !servers.StorageCapable("versioning") {
			return nil, abort(http.StatusUnprocessableEntity, "File history is not available on this storage plan.")
		}
		client, err := t.client(ctx)
		if err != nil {
			return nil, err
		}
		enabled, _ := t.field("enabled")
		if err := client.SetBucketVersioning(ctx, t.bucket, requestBool(enabled)); err != nil {
			return nil, err
		}
		days, _ := t.field("noncurrentDays")
		bs, err := t.call.BucketSettings(ctx)
		if err != nil {
			return nil, err
		}
		if days == nil || phpText(days) == "" || phpIntOf(days) == 0 {
			bs.NoncurrentDays = nil
		} else {
			n, err := storageDays(days)
			if err != nil {
				return nil, err
			}
			bs.NoncurrentDays = n
		}
		if err := t.call.SaveBucketSettings(ctx, bs); err != nil {
			return nil, err
		}
		return t.call.SettingsForCustomer(ctx)
	})(w, r)
}

func (h *Handlers) StoragePublic(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		raw, _ := t.field("prefixes")
		prefixes := []any{}
		seen := map[string]bool{}
		for _, p := range asList(raw) {
			folder, err := folderPath(p, true)
			if err != nil {
				return nil, err
			}
			if !seen[folder] {
				seen[folder] = true
				prefixes = append(prefixes, folder)
			}
		}
		if len(prefixes) > 0 && !t.call.PublicAllowed() {
			return nil, abort(http.StatusForbidden, "Public folders are not available on your plan.")
		}
		if len(prefixes) > 10 {
			return nil, abort(http.StatusUnprocessableEntity, "You can have at most 10 public folders.")
		}
		bs, err := t.call.BucketSettings(ctx)
		if err != nil {
			return nil, err
		}
		bs.PublicPrefixes = prefixes
		if err := t.call.SaveBucketSettings(ctx, bs); err != nil {
			return nil, err
		}
		return t.call.SettingsForCustomer(ctx)
	})(w, r)
}

func (h *Handlers) StorageLifecycle(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		if !servers.StorageCapable("lifecycle") {
			return nil, abort(http.StatusUnprocessableEntity, "Auto-delete rules are not available on this storage plan.")
		}
		raw, _ := t.field("rules")
		rules := []any{}
		for _, item := range asList(raw) {
			rule, _ := item.(phpstr.OrderedObject)
			prefixRaw, ok := laravel.Field(rule, "prefix")
			if !ok || prefixRaw == nil {
				prefixRaw = ""
			}
			prefix, err := folderPath(prefixRaw, true)
			if err != nil {
				return nil, err
			}
			daysRaw, _ := laravel.Field(rule, "days")
			days, err := storageDays(daysRaw)
			if err != nil {
				return nil, err
			}
			rules = append(rules, phpstr.OrderedObject{{Key: "prefix", Value: prefix}, {Key: "days", Value: days}})
		}
		if len(rules) > 20 {
			return nil, abort(http.StatusUnprocessableEntity, "You can have at most 20 auto-delete rules.")
		}
		bs, err := t.call.BucketSettings(ctx)
		if err != nil {
			return nil, err
		}
		bs.ExpireRules = rules
		if err := t.call.SaveBucketSettings(ctx, bs); err != nil {
			return nil, err
		}
		return t.call.SettingsForCustomer(ctx)
	})(w, r)
}

func (h *Handlers) StorageCors(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		return nil, abort(http.StatusUnprocessableEntity, "CORS rules are not available on this storage plan.")
	})(w, r)
}

func (h *Handlers) StorageRevokeShares(w http.ResponseWriter, r *http.Request) {
	h.storageAction(func(ctx context.Context, t *storageTarget) (any, error) {
		return okResult, t.call.RevokeShareLinks(ctx)
	})(w, r)
}
