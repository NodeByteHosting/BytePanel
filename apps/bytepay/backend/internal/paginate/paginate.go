package paginate

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/lang"
)

const onEachSide = 3

type Page struct {
	Current int
	PerPage int
	Total   int
	Path    string
}

type Link struct {
	URL       *string `json:"url"`
	Label     string  `json:"label"`
	Page      *int    `json:"page"`
	Active    bool    `json:"active"`
	separator bool
}

func (l Link) MarshalJSON() ([]byte, error) {
	if l.separator {
		return json.Marshal(struct {
			URL    *string `json:"url"`
			Label  string  `json:"label"`
			Active bool    `json:"active"`
		}{nil, l.Label, false})
	}
	type plain Link
	return json.Marshal(plain(l))
}

var phpInt = regexp.MustCompile(`^[+-]?(0|[1-9][0-9]*)$`)

func CurrentPage(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if !phpInt.MatchString(trimmed) {
		return 1
	}
	n, err := strconv.Atoi(strings.TrimPrefix(trimmed, "+"))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func (p Page) Offset() int {
	return (p.Current - 1) * p.PerPage
}

func (p Page) LastPage() int {
	return int(math.Max(1, math.Ceil(float64(p.Total)/float64(p.PerPage))))
}

func (p Page) URL(page int) string {
	if page <= 0 {
		page = 1
	}
	return p.Path + "?page=" + strconv.Itoa(page)
}

func (p Page) Resource(ctx context.Context, data any, count int) map[string]any {
	last := p.LastPage()
	var from, to *int
	if count > 0 {
		f := p.Offset() + 1
		t := f + count - 1
		from, to = &f, &t
	}

	var prev, next *string
	if p.Current > 1 {
		u := p.URL(p.Current - 1)
		prev = &u
	}
	if p.Current < last {
		u := p.URL(p.Current + 1)
		next = &u
	}

	return map[string]any{
		"data": data,
		"links": map[string]any{
			"first": p.URL(1),
			"last":  p.URL(last),
			"prev":  prev,
			"next":  next,
		},
		"meta": map[string]any{
			"current_page": p.Current,
			"from":         from,
			"last_page":    last,
			"links":        p.links(ctx, prev, next),
			"path":         p.Path,
			"per_page":     p.PerPage,
			"to":           to,
			"total":        p.Total,
		},
	}
}

func (p Page) links(ctx context.Context, prev, next *string) []Link {
	var prevPage, nextPage *int
	if p.Current > 1 {
		n := p.Current - 1
		prevPage = &n
	}
	if p.Current < p.LastPage() {
		n := p.Current + 1
		nextPage = &n
	}

	links := []Link{{URL: prev, Label: lang.T(ctx, "pagination.previous", nil), Page: prevPage}}
	for _, element := range p.elements() {
		if element == nil {
			links = append(links, Link{Label: "...", separator: true})
			continue
		}
		for _, page := range element {
			u := p.URL(page)
			n := page
			links = append(links, Link{URL: &u, Label: strconv.Itoa(page), Page: &n, Active: page == p.Current})
		}
	}
	return append(links, Link{URL: next, Label: lang.T(ctx, "pagination.next", nil), Page: nextPage})
}

func (p Page) elements() [][]int {
	last := p.LastPage()
	rng := func(start, end int) []int {
		pages := []int{}
		for i := start; i <= end; i++ {
			pages = append(pages, i)
		}
		return pages
	}

	if last < onEachSide*2+8 {
		return [][]int{rng(1, last)}
	}

	window := onEachSide + 4
	switch {
	case p.Current <= window:
		return [][]int{rng(1, window+onEachSide), nil, rng(last-1, last)}
	case p.Current > last-window:
		return [][]int{rng(1, 2), nil, rng(last-(window+(onEachSide-1)), last)}
	default:
		return [][]int{rng(1, 2), nil, rng(p.Current-onEachSide, p.Current+onEachSide), nil, rng(last-1, last)}
	}
}
