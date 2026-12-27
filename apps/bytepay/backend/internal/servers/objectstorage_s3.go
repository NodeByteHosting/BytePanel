package servers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type S3Client struct {
	host, accessKey, secretKey, region string
	http                               *http.Client
	retryDelays                        []time.Duration
	now                                func() time.Time
}

func NewS3Client(host, accessKey, secretKey, region string, client *http.Client) *S3Client {
	if client == nil {
		client = &http.Client{Timeout: 300 * time.Second}
	}
	return &S3Client{host: strings.TrimRight(host, "/"), accessKey: accessKey, secretKey: secretKey, region: region, http: client,
		retryDelays: []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second}, now: time.Now}
}

type query [][2]string

func rawurlencode(s string) string {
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

func (q query) encode(sorted bool) string {
	pairs := append(query{}, q...)
	if sorted {
		sort.SliceStable(pairs, func(i, j int) bool { return pairs[i][0] < pairs[j][0] })
	}
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = rawurlencode(p[0]) + "=" + rawurlencode(p[1])
	}
	return strings.Join(parts, "&")
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (c *S3Client) signingKey(date, service string) []byte {
	return hmacSHA256(hmacSHA256(hmacSHA256(hmacSHA256([]byte("AWS4"+c.secretKey), date), c.region), service), "aws4_request")
}

func (c *S3Client) hostHeader() string {
	u, err := url.Parse(c.host)
	if err != nil {
		return ""
	}
	return u.Host
}

func (c *S3Client) ObjectPath(bucket, key string) string {
	segments := strings.Split(key, "/")
	for i, s := range segments {
		segments[i] = rawurlencode(s)
	}
	return "/" + bucket + "/" + strings.Join(segments, "/")
}

func (c *S3Client) Presign(method, encodedPath string, expires int, extra query) string {
	now := c.now().UTC()
	datetime := now.Format("20060102T150405Z")
	date := datetime[:8]
	scope := date + "/" + c.region + "/s3/aws4_request"
	q := query{
		{"X-Amz-Algorithm", "AWS4-HMAC-SHA256"},
		{"X-Amz-Credential", c.accessKey + "/" + scope},
		{"X-Amz-Date", datetime},
		{"X-Amz-Expires", strconv.Itoa(expires)},
		{"X-Amz-SignedHeaders", "host"},
	}
	q = append(q, extra...)
	canonicalQuery := q.encode(true)
	canonical := strings.Join([]string{strings.ToUpper(method), encodedPath, canonicalQuery, "host:" + c.hostHeader() + "\n", "host", "UNSIGNED-PAYLOAD"}, "\n")
	toSign := "AWS4-HMAC-SHA256\n" + datetime + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	signature := hex.EncodeToString(hmacSHA256(c.signingKey(date, "s3"), toSign))
	return c.host + encodedPath + "?" + canonicalQuery + "&X-Amz-Signature=" + signature
}

type s3Error struct {
	Method, Path string
	Status       int
	Body         string
}

func (e *s3Error) Error() string {
	return fmt.Sprintf("Storage S3 [%s %s] HTTP %d: %s", e.Method, e.Path, e.Status, e.Body)
}

func isNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "HTTP 404")
}

type s3Response struct {
	status int
	header http.Header
	body   []byte
}

func (c *S3Client) send(ctx context.Context, method, path string, q query, body []byte, contentType string, headers map[string]string, sink io.Writer) (*s3Response, error) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	target := c.host + path
	if len(q) > 0 {
		target += "?" + q.encode(false)
	}
	attempt := 0
	for {
		res, err := c.once(ctx, method, path, target, q, body, contentType, headers, sink)
		if err == nil || attempt >= len(c.retryDelays) {
			return res, err
		}
		var se *s3Error
		if e, ok := err.(*s3Error); ok {
			se = e
		}
		if se == nil || se.Status != http.StatusServiceUnavailable {
			return res, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.retryDelays[attempt]):
		}
		attempt++
	}
}

func (c *S3Client) once(ctx context.Context, method, path, target string, q query, body []byte, contentType string, headers map[string]string, sink io.Writer) (*s3Response, error) {
	now := c.now().UTC()
	datetime := now.Format("20060102T150405Z")
	date := datetime[:8]
	payloadHash := sha256Hex(body)
	signed := map[string]string{"host": c.hostHeader(), "x-amz-content-sha256": payloadHash, "x-amz-date": datetime}
	for k, v := range headers {
		signed[strings.ToLower(k)] = v
	}
	names := make([]string, 0, len(signed))
	for k := range signed {
		names = append(names, k)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, k := range names {
		canonicalHeaders.WriteString(k + ":" + signed[k] + "\n")
	}
	signedList := strings.Join(names, ";")
	canonical := strings.Join([]string{method, path, q.encode(true), canonicalHeaders.String(), signedList, payloadHash}, "\n")
	scope := date + "/" + c.region + "/s3/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + datetime + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	signature := hex.EncodeToString(hmacSHA256(c.signingKey(date, "s3"), toSign))

	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("X-Amz-Date", datetime)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", c.accessKey, scope, signedList, signature))
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out := &s3Response{status: resp.StatusCode, header: resp.Header}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 && sink != nil {
		if _, err := io.Copy(sink, resp.Body); err != nil {
			return nil, err
		}
		return out, nil
	}
	if out.body, err = io.ReadAll(resp.Body); err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, &s3Error{Method: method, Path: path, Status: resp.StatusCode, Body: string(out.body)}
	}
	return out, nil
}

func (c *S3Client) call(ctx context.Context, method, path string, q query, body []byte, contentType string) ([]byte, error) {
	res, err := c.send(ctx, method, path, q, body, contentType, nil, nil)
	if err != nil {
		return nil, err
	}
	return res.body, nil
}

func (c *S3Client) callOrNull(ctx context.Context, method, path string, q query) ([]byte, error) {
	body, err := c.call(ctx, method, path, q, nil, "")
	if isNotFound(err) {
		return nil, nil
	}
	return body, err
}

var firstXMLNS = regexp.MustCompile(` xmlns="[^"]*"`)

func parseXML(body []byte, v any) {
	trimmed := strings.TrimSpace(firstXMLNS.ReplaceAllString(string(body), ""))
	if trimmed == "" {
		return
	}
	_ = xml.Unmarshal([]byte(trimmed), v)
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return strings.NewReplacer("&#34;", "&quot;", "&#39;", "&apos;", "&#x9;", "\t", "&#xA;", "\n", "&#xD;", "\r").Replace(b.String())
}

func (c *S3Client) SetBucketLifecycle(ctx context.Context, bucket, xmlBody string) error {
	_, err := c.call(ctx, http.MethodPut, "/"+bucket, query{{"lifecycle", ""}}, []byte(xmlBody), "application/xml")
	return err
}

func (c *S3Client) PutBucketPolicy(ctx context.Context, bucket string, policy []byte) error {
	_, err := c.call(ctx, http.MethodPut, "/"+bucket, query{{"policy", ""}}, policy, "application/json")
	return err
}

func (c *S3Client) DeleteBucketPolicy(ctx context.Context, bucket string) error {
	_, err := c.callOrNull(ctx, http.MethodDelete, "/"+bucket, query{{"policy", ""}})
	return err
}

func (c *S3Client) GetBucketVersioning(ctx context.Context, bucket string) (string, error) {
	body, err := c.call(ctx, http.MethodGet, "/"+bucket, query{{"versioning", ""}}, nil, "")
	if err != nil {
		return "", err
	}
	var parsed struct {
		Status string `xml:"Status"`
	}
	parseXML(body, &parsed)
	return parsed.Status, nil
}

func (c *S3Client) SetBucketVersioning(ctx context.Context, bucket string, enabled bool) error {
	status := "Suspended"
	if enabled {
		status = "Enabled"
	}
	_, err := c.call(ctx, http.MethodPut, "/"+bucket, query{{"versioning", ""}}, []byte("<VersioningConfiguration><Status>"+status+"</Status></VersioningConfiguration>"), "application/xml")
	return err
}

type S3Object struct {
	Key          string `json:"key"`
	Size         int64  `json:"size"`
	LastModified string `json:"lastModified"`
}

type S3Listing struct {
	Objects   []S3Object
	Folders   []string
	Truncated bool
	NextToken string
}

func (c *S3Client) ListObjects(ctx context.Context, bucket, prefix string, maxKeys int, delimiter *string, token string) (*S3Listing, error) {
	q := query{{"list-type", "2"}, {"max-keys", strconv.Itoa(maxKeys)}}
	if prefix != "" {
		q = append(q, [2]string{"prefix", prefix})
	}
	if delimiter != nil {
		q = append(q, [2]string{"delimiter", *delimiter})
	}
	if token != "" {
		q = append(q, [2]string{"continuation-token", token})
	}
	body, err := c.call(ctx, http.MethodGet, "/"+bucket, q, nil, "")
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Contents []struct {
			Key          string `xml:"Key"`
			Size         string `xml:"Size"`
			LastModified string `xml:"LastModified"`
		} `xml:"Contents"`
		CommonPrefixes []struct {
			Prefix string `xml:"Prefix"`
		} `xml:"CommonPrefixes"`
		IsTruncated           string `xml:"IsTruncated"`
		NextContinuationToken string `xml:"NextContinuationToken"`
	}
	parseXML(body, &parsed)
	out := &S3Listing{Objects: []S3Object{}, Folders: []string{}, Truncated: strings.EqualFold(parsed.IsTruncated, "true"), NextToken: parsed.NextContinuationToken}
	for _, o := range parsed.Contents {
		size, _ := strconv.ParseInt(leadingDigits(o.Size), 10, 64)
		out.Objects = append(out.Objects, S3Object{Key: o.Key, Size: size, LastModified: o.LastModified})
	}
	for _, p := range parsed.CommonPrefixes {
		out.Folders = append(out.Folders, p.Prefix)
	}
	return out, nil
}

func leadingDigits(s string) string {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || end == 0 && s[end] == '-') {
		end++
	}
	if end == 0 {
		return "0"
	}
	return s[:end]
}

type S3Version struct {
	Key          string `json:"key"`
	VersionID    string `json:"versionId"`
	IsLatest     bool   `json:"isLatest"`
	DeleteMarker bool   `json:"deleteMarker"`
	Size         int64  `json:"size"`
	LastModified string `json:"lastModified"`
}

func (c *S3Client) ListObjectVersions(ctx context.Context, bucket, prefix string, maxKeys int) ([]S3Version, bool, error) {
	q := query{{"versions", ""}, {"max-keys", strconv.Itoa(maxKeys)}}
	if prefix != "" {
		q = append(q, [2]string{"prefix", prefix})
	}
	body, err := c.call(ctx, http.MethodGet, "/"+bucket, q, nil, "")
	if err != nil {
		return nil, false, err
	}
	type entry struct {
		Key          string `xml:"Key"`
		VersionID    string `xml:"VersionId"`
		IsLatest     string `xml:"IsLatest"`
		Size         string `xml:"Size"`
		LastModified string `xml:"LastModified"`
	}
	var parsed struct {
		Version      []entry `xml:"Version"`
		DeleteMarker []entry `xml:"DeleteMarker"`
		IsTruncated  string  `xml:"IsTruncated"`
	}
	parseXML(body, &parsed)
	versions := []S3Version{}
	for _, group := range []struct {
		list   []entry
		marker bool
	}{{parsed.Version, false}, {parsed.DeleteMarker, true}} {
		for _, v := range group.list {
			size, _ := strconv.ParseInt(leadingDigits(v.Size), 10, 64)
			versions = append(versions, S3Version{Key: v.Key, VersionID: v.VersionID, IsLatest: v.IsLatest == "true", DeleteMarker: group.marker, Size: size, LastModified: v.LastModified})
		}
	}
	sort.SliceStable(versions, func(i, j int) bool { return versions[i].LastModified > versions[j].LastModified })
	return versions, strings.EqualFold(parsed.IsTruncated, "true"), nil
}

func (c *S3Client) DeleteObjects(ctx context.Context, bucket string, keys []string) error {
	for start := 0; start < len(keys); start += 1000 {
		end := min(start+1000, len(keys))
		var body strings.Builder
		body.WriteString("<Delete><Quiet>true</Quiet>")
		for _, k := range keys[start:end] {
			body.WriteString("<Object><Key>" + xmlEscape(k) + "</Key></Object>")
		}
		body.WriteString("</Delete>")
		if _, err := c.call(ctx, http.MethodPost, "/"+bucket, query{{"delete", ""}}, []byte(body.String()), "application/xml"); err != nil {
			return err
		}
	}
	return nil
}

func (c *S3Client) DeletePrefix(ctx context.Context, bucket, prefix string) error {
	for {
		listing, err := c.ListObjects(ctx, bucket, prefix, 1000, nil, "")
		if err != nil {
			return err
		}
		keys := make([]string, len(listing.Objects))
		for i, o := range listing.Objects {
			keys[i] = o.Key
		}
		if err := c.DeleteObjects(ctx, bucket, keys); err != nil {
			return err
		}
		if !listing.Truncated || len(listing.Objects) == 0 {
			return nil
		}
	}
}

func (c *S3Client) PutObject(ctx context.Context, bucket, key string, body []byte, contentType string) error {
	_, err := c.call(ctx, http.MethodPut, c.ObjectPath(bucket, key), nil, body, contentType)
	return err
}

func (c *S3Client) CopyObject(ctx context.Context, bucket, source, dest, versionID string) error {
	from := c.ObjectPath(bucket, source)
	if versionID != "" {
		from += "?versionId=" + rawurlencode(versionID)
	}
	res, err := c.send(ctx, http.MethodPut, c.ObjectPath(bucket, dest), nil, nil, "", map[string]string{"x-amz-copy-source": from}, nil)
	if err != nil {
		return err
	}
	if strings.Contains(string(res.body), "<Error>") {
		return fmt.Errorf("Storage copy failed: %s", res.body)
	}
	return nil
}

func (c *S3Client) HeadObject(ctx context.Context, bucket, key string) (int64, error) {
	res, err := c.send(ctx, http.MethodHead, c.ObjectPath(bucket, key), nil, nil, "", nil, nil)
	if err != nil {
		return 0, err
	}
	size, _ := strconv.ParseInt(res.header.Get("Content-Length"), 10, 64)
	return size, nil
}

func (c *S3Client) DeleteObjectVersion(ctx context.Context, bucket, key, versionID string) error {
	_, err := c.call(ctx, http.MethodDelete, c.ObjectPath(bucket, key), query{{"versionId", versionID}}, nil, "")
	return err
}

func (c *S3Client) Download(ctx context.Context, bucket, key string, sink io.Writer) error {
	_, err := c.send(ctx, http.MethodGet, c.ObjectPath(bucket, key), nil, nil, "", nil, sink)
	return err
}

func (c *S3Client) CreateMultipartUpload(ctx context.Context, bucket, key, contentType string) (string, error) {
	body, err := c.call(ctx, http.MethodPost, c.ObjectPath(bucket, key), query{{"uploads", ""}}, nil, contentType)
	if err != nil {
		return "", err
	}
	var parsed struct {
		UploadID string `xml:"UploadId"`
	}
	parseXML(body, &parsed)
	return parsed.UploadID, nil
}

func (c *S3Client) UploadPart(ctx context.Context, bucket, key, uploadID string, part int, body []byte) (string, error) {
	res, err := c.send(ctx, http.MethodPut, c.ObjectPath(bucket, key), query{{"partNumber", strconv.Itoa(part)}, {"uploadId", uploadID}}, body, "", nil, nil)
	if err != nil {
		return "", err
	}
	return res.header.Get("ETag"), nil
}

func (c *S3Client) CompleteMultipartUpload(ctx context.Context, bucket, key, uploadID string, parts map[int]string) error {
	numbers := make([]int, 0, len(parts))
	for n := range parts {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)
	var body strings.Builder
	body.WriteString("<CompleteMultipartUpload>")
	for _, n := range numbers {
		body.WriteString("<Part><PartNumber>" + strconv.Itoa(n) + "</PartNumber><ETag>" + xmlEscape(parts[n]) + "</ETag></Part>")
	}
	body.WriteString("</CompleteMultipartUpload>")
	res, err := c.call(ctx, http.MethodPost, c.ObjectPath(bucket, key), query{{"uploadId", uploadID}}, []byte(body.String()), "application/xml")
	if err != nil {
		return err
	}
	if strings.Contains(string(res), "<Error>") {
		return fmt.Errorf("Storage multipart completion failed: %s", res)
	}
	return nil
}

func (c *S3Client) AbortMultipartUpload(ctx context.Context, bucket, key, uploadID string) error {
	_, err := c.call(ctx, http.MethodDelete, c.ObjectPath(bucket, key), query{{"uploadId", uploadID}}, nil, "")
	return err
}
