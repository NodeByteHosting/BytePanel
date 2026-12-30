package updates

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const DefaultURL = "https://nodebytehosting.github.io/BytePanel/updates/v1.json"

const (
	keepFor  = time.Hour
	retryFor = 5 * time.Minute
)

type Release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Commit  struct {
		SHA string `json:"sha"`
	} `json:"commit"`
}

type product struct {
	Stable *Release `json:"stable"`
	Beta   *Release `json:"beta"`
}

type Checker struct {
	url  string
	http *http.Client

	mu      sync.Mutex
	found   product
	expires time.Time
}

func New(url string) *Checker {
	return &Checker{url: url, http: &http.Client{Timeout: 5 * time.Second}}
}

func (c *Checker) Latest(ctx context.Context, running string, refresh bool) (*Release, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var err error
	if refresh || time.Now().After(c.expires) {
		var found product
		if found, err = c.fetch(context.WithoutCancel(ctx)); err == nil {
			c.found, c.expires = found, time.Now().Add(keepFor)
		} else {
			c.expires = time.Now().Add(retryFor)
		}
	}
	if v, ok := parse(running); ok && v.pre == "" {
		return c.found.Stable, err
	}
	return c.found.Beta, err
}

func (c *Checker) fetch(ctx context.Context) (product, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return product{}, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return product{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return product{}, fmt.Errorf("update server answered HTTP %d", res.StatusCode)
	}
	var body struct {
		Products struct {
			BytePay *product `json:"bytepay"`
		} `json:"products"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return product{}, err
	}
	if body.Products.BytePay == nil {
		return product{}, fmt.Errorf("update server doesn't list BytePay")
	}
	return *body.Products.BytePay, nil
}

type version struct {
	core [3]int
	pre  string
}

var versionPattern = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$`)

func parse(s string) (version, bool) {
	m := versionPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return version{}, false
	}
	v := version{pre: m[4]}
	for i := range v.core {
		v.core[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

func Newer(a, b string) bool {
	va, okA := parse(a)
	vb, okB := parse(b)
	if !okA || !okB {
		return false
	}
	for i := range va.core {
		if va.core[i] != vb.core[i] {
			return va.core[i] > vb.core[i]
		}
	}
	if va.pre == "" || vb.pre == "" {
		return va.pre == "" && vb.pre != ""
	}
	return comparePre(va.pre, vb.pre) > 0
}

var preParts = regexp.MustCompile(`\d+|\D+`)

func comparePre(a, b string) int {
	pa, pb := preParts.FindAllString(a, -1), preParts.FindAllString(b, -1)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, errX := strconv.Atoi(pa[i])
		y, errY := strconv.Atoi(pb[i])
		if errX == nil && errY == nil {
			if x != y {
				return x - y
			}
		} else if c := strings.Compare(pa[i], pb[i]); c != 0 {
			return c
		}
	}
	return len(pa) - len(pb)
}
