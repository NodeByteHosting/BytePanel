package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/payments"
)

var unprintable = regexp.MustCompile(`[^\pL\pM\pN\pP\pS\pZ\n\r\t]`)

func RequestError(status int, body []byte) error {
	message := "HTTP request returned status code " + strconv.Itoa(status)
	if len(body) == 0 {
		return errors.New(message)
	}
	summary := body
	if len(summary) > 120 {
		summary = summary[:120]
	}
	text := string(summary)
	if len(body) > 120 {
		text += " (truncated...)"
	}
	if !utf8.ValidString(text) || unprintable.MatchString(text) {
		return errors.New(message)
	}
	return errors.New(message + ":\n" + text + "\n")
}

func rawURLEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)>>4, 16)+strconv.FormatInt(int64(c)&15, 16)))
	}
	return b.String()
}

func (s *Stripe) Refund(ctx context.Context, cfg map[string]any, t payments.Transaction) (string, error) {
	if t.Reference == "" {
		return "", errors.New("This payment has no Stripe reference.")
	}
	key := "payment_intent"
	if strings.HasPrefix(t.Reference, "ch_") {
		key = "charge"
	}
	amount, _ := strconv.ParseFloat(t.Amount, 64)
	fields := []formField{{key, t.Reference}, {"amount", strconv.FormatInt(int64(roundHalfAway(amount*100)), 10)}, {"reason", "requested_by_customer"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+"/v1/refunds", strings.NewReader(encodeForm(fields)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+text(cfg["stripe_secret_key"]))
	req.Header.Set("Stripe-Version", stripeAPIVersion)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return "", RequestError(resp.StatusCode, raw)
	}
	var out map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&out)
	return text(out["id"]), nil
}

func (p *PayPal) Refund(ctx context.Context, cfg map[string]any, t payments.Transaction) (string, error) {
	if t.Reference == "" {
		return "", errors.New("This payment has no PayPal reference.")
	}
	token, err := p.token(ctx, cfg)
	if err != nil {
		return "", err
	}
	post := func(path string) (int, map[string]any, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.apiURL(cfg)+path, strings.NewReader("{}"))
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("PayPal-Request-Id", "refund-"+strconv.FormatInt(t.ID, 10))
		resp, err := p.http.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		out := map[string]any{}
		dec := json.NewDecoder(io.LimitReader(resp.Body, 4<<20))
		dec.UseNumber()
		_ = dec.Decode(&out)
		return resp.StatusCode, out, nil
	}
	status, out, err := post("/v2/payments/captures/" + rawURLEncode(t.Reference) + "/refund")
	if err == nil && status == http.StatusNotFound {
		status, out, err = post("/v1/payments/sale/" + rawURLEncode(t.Reference) + "/refund")
	}
	if err != nil {
		return "", err
	}
	if status < 200 || status > 299 {
		reason := text(out["message"])
		if out["message"] == nil {
			reason = text(field(index(out["details"], 0), "description"))
			if field(index(out["details"], 0), "description") == nil {
				reason = strconv.Itoa(status)
			}
		}
		return "", errors.New("PayPal refund failed: " + reason)
	}
	return text(out["id"]), nil
}
