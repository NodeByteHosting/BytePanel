package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"

	"nodebytehosting/bytepay-backend/internal/router"
)

type write struct {
	check
	method   string
	body     string
	stripe   string
	paypal   string
	expectDB bool
}

var (
	volatileColumn = regexp.MustCompile(`(?i)(_at|_until)$|^(ulid|uuid|token|token_hash|password|remember_token|tfa_secret|last_activity|user_agent|activated_at|expires_at)$`)
	timestampValue = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})?$`)
	ulidValue      = regexp.MustCompile(`(?i)^[0-9a-hjkmnp-tv-z]{26}$`)
	timeInText     = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\b`)
	signedLink     = regexp.MustCompile(`expires=\d{10}(&amp;|&)signature=[0-9a-f]{64}`)
	resetToken     = regexp.MustCompile(`(reset/|token=)[0-9a-f]{64}`)
	uploadPath     = regexp.MustCompile(`(?i)/[0-9a-hjkmnp-tv-z]{26}\.`)
	ulidInText     = regexp.MustCompile(`(?i)"ulid":"[0-9a-hjkmnp-tv-z]{26}"`)
	uuidValue      = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	randomValue    = regexp.MustCompile(`^[A-Za-z0-9]{64}$`)
	bcryptInText   = regexp.MustCompile(`\$2y\$\d{2}\$(?:[./A-Za-z0-9]|\\/){53,60}`)
	cipherInText   = regexp.MustCompile(`eyJpdiI6[A-Za-z0-9+/=\\]+`)
	jwtValue       = regexp.MustCompile(`^eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)
	longHex        = regexp.MustCompile(`^[0-9a-f]{160,}$`)
	codeInURL      = regexp.MustCompile(`code=[0-9a-f]{160,}`)
	tokenID        = regexp.MustCompile(`^[0-9a-f]{80}$`)
	uuidV7         = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	skippedTables  = map[string]bool{"migrations": true, "cache": true, "cache_locks": true, "jobs": true, "job_batches": true, "sessions": true, "failed_jobs": true}
)

func loadWrites(path string) ([]write, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var out []write
	expect := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.EqualFold(line, "EXPECT DBDIFF") {
			expect = true
			continue
		}
		if strings.EqualFold(line, "CRON") {
			out = append(out, write{method: "CRON", expectDB: expect})
			expect = false
			continue
		}
		head, body, _ := strings.Cut(line, " -- ")
		fields := strings.Fields(head)
		if len(fields) < 3 {
			continue
		}
		if strings.EqualFold(fields[0], "SQL") {
			out = append(out, write{method: "SQL", body: strings.TrimSpace(strings.TrimPrefix(head, fields[0]))})
			continue
		}
		w := write{method: strings.ToUpper(fields[0]), body: strings.TrimSpace(body), expectDB: expect}
		expect = false
		w.token, w.path = fields[1], fields[2]
		if w.token == "-" {
			w.token = ""
		}
		for _, extra := range fields[3:] {
			if value, ok := strings.CutPrefix(extra, "cart="); ok {
				w.cart = value
			} else if value, ok := strings.CutPrefix(extra, "stripe="); ok {
				w.stripe = value
			} else if value, ok := strings.CutPrefix(extra, "paypal="); ok {
				w.paypal = value
			} else {
				w.locale = extra
			}
		}
		out = append(out, w)
	}
	return out, scanner.Err()
}

func send(client *http.Client, base, key string, w write) (int, []byte, error) {
	var body io.Reader
	contentType := ""
	switch {
	case strings.HasPrefix(w.body, "form:"):
		body, contentType = strings.NewReader(strings.TrimPrefix(w.body, "form:")), "application/x-www-form-urlencoded"
	case strings.HasPrefix(w.body, "multipart:"):
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		values, _ := url.ParseQuery(strings.TrimPrefix(w.body, "multipart:"))
		keys := make([]string, 0, len(values))
		for k := range values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, v := range values[k] {
				if field, isFile := strings.CutPrefix(k, "@"); isFile {
					part, _ := mw.CreateFormFile(field, v)
					part.Write(fixtureFile(v))
					continue
				}
				mw.WriteField(k, v)
			}
		}
		mw.Close()
		body, contentType = &buf, mw.FormDataContentType()
	case w.body != "":
		body, contentType = strings.NewReader(w.body), "application/json"
	}
	req, err := http.NewRequest(w.method, base+w.path, body)
	if err != nil {
		return 0, nil, err
	}
	req.Host = "core.nodebyte.test"
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if key != "" {
		req.Header.Set("X-Panel-Key", key)
	}
	if w.token != "" {
		req.Header.Set("Authorization", "Bearer "+w.token)
	}
	if w.paypal != "" {
		req.Header.Set("PAYPAL-AUTH-ALGO", "SHA256withRSA")
		req.Header.Set("PAYPAL-TRANSMISSION-ID", "parity-transmission")
		req.Header.Set("PAYPAL-TRANSMISSION-SIG", w.paypal)
		req.Header.Set("PAYPAL-TRANSMISSION-TIME", "2026-01-01T00:00:00Z")
	}
	if w.stripe != "" {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(w.stripe))
		mac.Write([]byte(timestamp + "." + w.body))
		req.Header.Set("Stripe-Signature", "t="+timestamp+",v1="+hex.EncodeToString(mac.Sum(nil)))
	}
	if w.locale != "" {
		req.Header.Set("X-Panel-Locale", w.locale)
	}
	if w.cart != "" {
		req.Header.Set("X-Panel-Cart", w.cart)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, out, err
}

func normalize(body []byte) []byte {
	var v any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return body
	}
	out, err := json.Marshal(scrub(v))
	if err != nil {
		return body
	}
	return out
}

func scrub(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, item := range x {
			if str, ok := item.(string); ok && k == "secret" && str != "" {
				x[k] = "<secret>"
				continue
			}
			x[k] = scrub(item)
		}
	case []any:
		for i, item := range x {
			x[i] = scrub(item)
		}
	case string:
		switch {
		case timestampValue.MatchString(x):
			return "<timestamp>"
		case ulidValue.MatchString(x):
			return "<ulid>"
		case uuidValue.MatchString(x):
			return "<uuid>"
		case randomValue.MatchString(x):
			return "<random>"
		case jwtValue.MatchString(x):
			return "<jwt>"
		case longHex.MatchString(x):
			return "<encrypted>"
		case codeInURL.MatchString(x):
			return codeInURL.ReplaceAllString(x, "code=<code>")
		case uploadPath.MatchString(x):
			return uploadPath.ReplaceAllString(x, "/<ulid>.")
		}
	}
	return v
}

func snapshot(db *sql.DB) (map[string][]string, error) {
	rows, err := db.Query(`SHOW TABLES`)
	if err != nil {
		return nil, err
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		if !skippedTables[name] {
			tables = append(tables, name)
		}
	}
	rows.Close()

	out := map[string][]string{}
	for _, table := range tables {
		rows, err := db.Query("SELECT * FROM `" + table + "` ORDER BY 1")
		if err != nil {
			return nil, err
		}
		columns, _ := rows.Columns()
		values := make([]sql.RawBytes, len(columns))
		scan := make([]any, len(columns))
		for i := range values {
			scan[i] = &values[i]
		}
		var lines []string
		for rows.Next() {
			if err := rows.Scan(scan...); err != nil {
				rows.Close()
				return nil, err
			}
			parts := make([]string, 0, len(columns))
			for i, col := range columns {
				value := "NULL"
				if values[i] != nil {
					value = cipherInText.ReplaceAllString(bcryptInText.ReplaceAllString(string(values[i]), "<bcrypt>"), "<encrypted>")
					value = uploadPath.ReplaceAllString(value, "/<ulid>.")
					value = ulidInText.ReplaceAllString(value, `"ulid":"<ulid>"`)
					value = signedLink.ReplaceAllString(value, "expires=<ts>${1}signature=<sig>")
					value = resetToken.ReplaceAllString(value, "${1}<token>")
					if len(value) > 19 || table == "settings" && col == "value" {
						value = timeInText.ReplaceAllString(value, "<time>")
					}
				}
				if strings.HasPrefix(table, "oauth_") && values[i] != nil && (tokenID.MatchString(value) || uuidV7.MatchString(value)) {
					value = "<random>"
				}
				if volatileColumn.MatchString(col) && values[i] != nil {
					value = "<volatile>"
				}
				parts = append(parts, col+"="+value)
			}
			lines = append(lines, strings.Join(parts, " | "))
		}
		rows.Close()
		out[table] = lines
	}
	return out, nil
}

func rowKey(line string) string {
	key, _, _ := strings.Cut(line, " | ")
	return key
}

func diffSnapshots(a, b map[string][]string) []string {
	var tables []string
	for t := range a {
		tables = append(tables, t)
	}
	for t := range b {
		if _, ok := a[t]; !ok {
			tables = append(tables, t)
		}
	}
	sort.Strings(tables)
	var out []string
	for _, t := range tables {
		ra, rb := map[string]string{}, map[string]string{}
		var keys []string
		for _, line := range a[t] {
			k := rowKey(line)
			ra[k] = line
			keys = append(keys, k)
		}
		for _, line := range b[t] {
			k := rowKey(line)
			if _, ok := ra[k]; !ok {
				keys = append(keys, k)
			}
			rb[k] = line
		}
		for _, k := range keys {
			la, okA := ra[k]
			lb, okB := rb[k]
			if okA && okB && la == lb {
				continue
			}
			if !okA {
				la = "<missing>"
			}
			if !okB {
				lb = "<missing>"
			}
			out = append(out, fmt.Sprintf("table %s %s:\n    laravel: %s\n    go:      %s", t, k, la, lb))
		}
	}
	return out
}

func runWrites(client *http.Client, laravelURL, goURL, key, file, dsnLaravel, dsnGo string, cache *redis.Client) int {
	writes, err := loadWrites(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	dbA, err := sql.Open("mysql", dsnLaravel)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer dbA.Close()
	dbB, err := sql.Open("mysql", dsnGo)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer dbB.Close()

	failed := 0
	known := map[string]bool{}
	for _, w := range writes {
		if w.method == "SQL" {
			for _, db := range []*sql.DB{dbA, dbB} {
				if _, err := db.Exec(w.body); err != nil {
					fmt.Printf("ERROR  SQL %s: %v\n", w.body, err)
					failed++
				}
			}
			if cache != nil {
				if err := cache.FlushAll(context.Background()).Err(); err != nil {
					fmt.Printf("ERROR  flushing the cache after SQL: %v\n", err)
					failed++
				}
			}
			continue
		}
		var ls, gs int
		var lb, gb []byte
		var err error
		if w.method == "CRON" {
			if err := runCron(); err != nil {
				fmt.Printf("ERROR  CRON: %v\n", err)
				failed++
				continue
			}
			if cache != nil {
				_ = cache.FlushAll(context.Background()).Err()
			}
			w.path, w.token = "app:cron-job", ""
		} else {
			ls, lb, err = send(client, laravelURL, key, w)
		}
		if err != nil {
			fmt.Printf("ERROR  %s %s (laravel): %v\n", w.method, w.path, err)
			failed++
			continue
		}
		if w.method != "CRON" {
			gs, gb, err = send(client, goURL, key, w)
		}
		if err != nil {
			fmt.Printf("ERROR  %s %s (go): %v\n", w.method, w.path, err)
			failed++
			continue
		}
		if diff := router.Compare(ls, normalize(lb), gs, normalize(gb)); diff != "" {
			fmt.Printf("DIFF   %s %s [%s]: %s\n", w.method, w.path, label(w.check), diff)
			fmt.Printf("    laravel: %s\n    go:      %s\n", clip(lb), clip(gb))
			failed++
			continue
		}
		sa, err := snapshot(dbA)
		if err != nil {
			fmt.Printf("ERROR  snapshot laravel: %v\n", err)
			failed++
			continue
		}
		sb, err := snapshot(dbB)
		if err != nil {
			fmt.Printf("ERROR  snapshot go: %v\n", err)
			failed++
			continue
		}
		diffs := diffSnapshots(sa, sb)
		for attempt := 0; attempt < 4 && len(diffs) > len(known); attempt++ {
			time.Sleep(250 * time.Millisecond)
			if sa, err = snapshot(dbA); err != nil {
				break
			}
			if sb, err = snapshot(dbB); err != nil {
				break
			}
			diffs = diffSnapshots(sa, sb)
		}
		current := map[string]bool{}
		var fresh []string
		for _, d := range diffs {
			current[d] = true
			if !known[d] {
				fresh = append(fresh, d)
			}
		}
		known = current
		if len(fresh) > 0 {
			tag := "DBDIFF"
			if w.expectDB {
				tag = "KNOWN "
			} else {
				failed++
			}
			for i, d := range fresh {
				if i == 5 {
					fmt.Printf("%s %s %s [%s]: … %d more\n", tag, w.method, w.path, label(w.check), len(fresh)-5)
					break
				}
				fmt.Printf("%s %s %s [%s]: %s\n", tag, w.method, w.path, label(w.check), d)
			}
			continue
		}
		fmt.Printf("MATCH  %s %s [%s] %d\n", w.method, w.path, label(w.check), ls)
	}
	fmt.Printf("\n%d writes, %d failed\n", len(writes), failed)
	return failed
}

func clip(body []byte) string {
	s := strings.Join(strings.Fields(string(body)), " ")
	if len(s) > 400 {
		s = s[:400] + "…"
	}
	return s
}

func fixtureFile(name string) []byte {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		data, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
		return data
	case ".gif":
		data, _ := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAP///wAAACH5BAEAAAAALAAAAAABAAEAAAICRAEAOw==")
		return data
	case ".jpg":
		return append([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0x01, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00}, 0xFF, 0xD9)
	}
	return []byte("parity attachment " + name)
}
