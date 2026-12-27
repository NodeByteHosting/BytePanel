package main

import (
	"github.com/redis/go-redis/v9"

	"bufio"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/router"
)

type check struct {
	token  string
	path   string
	locale string
	cart   string
}

func main() {
	laravelURL := flag.String("laravel", "http://127.0.0.1:18001", "Laravel base URL")
	goURL := flag.String("go", "http://127.0.0.1:18080", "Go base URL (routes in go mode)")
	panelKey := flag.String("key", os.Getenv("PANEL_API_KEY"), "panel API key")
	file := flag.String("checks", "", "file of checks, one per line: <token or -> <path> [locale]")
	dump := flag.String("dump", "", "directory to write each Laravel response body into")
	writes := flag.String("writes", "", "file of write checks: <METHOD> <token or -> <path> [extras] [-- json body]")
	dsnLaravel := flag.String("dsn-laravel", "", "MySQL DSN of the database Laravel writes to")
	dsnGo := flag.String("dsn-go", "", "MySQL DSN of the database Go writes to")
	fake := flag.String("fake-pterodactyl", "127.0.0.1:8095", "address for the fake Pterodactyl API (empty to disable)")
	fakeVirtfusion := flag.String("fake-virtfusion", "127.0.0.1:8096", "address for the fake VirtFusion API (empty to disable)")
	redisAddr := flag.String("redis", "", "Redis address both apps cache in; flushed after every SQL directive")
	flag.StringVar(&cronLaravelDir, "cron-laravel", "", "Laravel directory to run app:cron-job in for CRON directives")
	flag.StringVar(&cronGoBinary, "cron-go", "", "Go billing binary to run with -cron for CRON directives")
	cronEnv := flag.String("cron-laravel-env", "", "comma-separated KEY=VALUE overrides for the Laravel cron")
	fakeStripe := flag.String("fake-stripe", "127.0.0.1:8097", "address for the fake Stripe API (empty to disable)")
	fakePayPal := flag.String("fake-paypal", "127.0.0.1:8098", "address for the fake PayPal API (empty to disable)")
	flag.Parse()
	if *cronEnv != "" {
		cronLaravelEnv = strings.Split(*cronEnv, ",")
	}
	if *fake != "" {
		if err := startFakePterodactyl(*fake); err != nil {
			fmt.Fprintln(os.Stderr, "fake pterodactyl:", err)
			os.Exit(1)
		}
	}
	if *fakePayPal != "" {
		if err := startFakePayPal(*fakePayPal); err != nil {
			fmt.Fprintln(os.Stderr, "fake paypal:", err)
			os.Exit(1)
		}
	}
	if *fakeStripe != "" {
		if err := startFakeStripe(*fakeStripe); err != nil {
			fmt.Fprintln(os.Stderr, "fake stripe:", err)
			os.Exit(1)
		}
	}
	if *fakeVirtfusion != "" {
		if err := startFakeVirtfusion(*fakeVirtfusion); err != nil {
			fmt.Fprintln(os.Stderr, "fake virtfusion:", err)
			os.Exit(1)
		}
	}

	checks, err := load(*file)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	client := &http.Client{Timeout: 30 * time.Second}
	reads := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	failed := 0
	for _, c := range checks {
		ls, lb, err := fetch(reads, *laravelURL+c.path, *panelKey, c)
		if err != nil {
			fmt.Printf("ERROR  %s (laravel): %v\n", c.path, err)
			failed++
			continue
		}
		gs, gb, err := fetch(reads, *goURL+c.path, *panelKey, c)
		if err != nil {
			fmt.Printf("ERROR  %s (go): %v\n", c.path, err)
			failed++
			continue
		}
		if *dump != "" {
			name := strings.NewReplacer("/", "_", "?", "_", "&", "_", "=", "-").Replace(strings.TrimPrefix(c.path, "/api/v1/client/")) + "." + strings.Trim(c.token+"."+c.locale+"."+c.cart, ".")
			os.MkdirAll(*dump, 0o755)
			os.WriteFile(filepath.Join(*dump, strings.NewReplacer(" ", "_", "…", "").Replace(name)+".json"), lb, 0o644)
		}
		if diff := router.Compare(ls, lb, gs, alignTimestamps(lb, gb)); diff != "" {
			fmt.Printf("DIFF   %s [%s]: %s\n", c.path, label(c), diff)
			failed++
			continue
		}
		fmt.Printf("MATCH  %s [%s] %d\n", c.path, label(c), ls)
	}

	fmt.Printf("\n%d checks, %d failed\n", len(checks), failed)
	if *writes != "" {
		failed += runWrites(client, *laravelURL, *goURL, *panelKey, *writes, *dsnLaravel, *dsnGo, redisClient(*redisAddr))
	}
	if failed > 0 {
		os.Exit(1)
	}
}

func fetch(client *http.Client, url, key string, c check) (int, []byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Host = "core.nodebyte.test"
	req.Header.Set("Accept", "application/json")
	if key != "" {
		req.Header.Set("X-Panel-Key", key)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.locale != "" {
		req.Header.Set("X-Panel-Locale", c.locale)
	}
	if c.cart != "" {
		req.Header.Set("X-Panel-Cart", c.cart)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if location := resp.Header.Get("Location"); location != "" {
		body = append([]byte("Location: "+location+"\n"), body...)
	}
	return resp.StatusCode, body, err
}

func load(path string) ([]check, error) {
	if path == "" {
		return nil, fmt.Errorf("parity: -checks is required")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var checks []check
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		c := check{token: fields[0], path: fields[1]}
		if c.token == "-" {
			c.token = ""
		}
		for _, extra := range fields[2:] {
			if value, ok := strings.CutPrefix(extra, "cart="); ok {
				c.cart = value
			} else {
				c.locale = extra
			}
		}
		checks = append(checks, c)
	}
	return checks, scanner.Err()
}

func label(c check) string {
	who := "guest"
	if c.token != "" {
		who = c.token
		if len(who) > 6 {
			who = who[:6] + "…"
		}
	}
	if c.locale != "" {
		return who + " " + c.locale
	}
	return who
}

func redisClient(addr string) *redis.Client {
	if addr == "" {
		return nil
	}
	return redis.NewClient(&redis.Options{Addr: addr})
}
