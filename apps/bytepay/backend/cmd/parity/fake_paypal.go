package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
)

func paypalOrder(id, invoice, currency, value, fee string) string {
	unit := map[string]any{"amount": map[string]any{"currency_code": currency, "value": value}}
	if invoice != "" {
		unit["invoice_id"] = invoice
	}
	capture := map[string]any{"id": "CAP-" + id, "amount": map[string]any{"currency_code": currency, "value": value}}
	if fee != "" {
		capture["seller_receivable_breakdown"] = map[string]any{"paypal_fee": map[string]any{"currency_code": currency, "value": fee}}
	}
	unit["payments"] = map[string]any{"captures": []any{capture}}
	raw, _ := json.Marshal(map[string]any{"id": id, "status": "COMPLETED", "purchase_units": []any{unit}})
	return string(raw)
}

func startFakePayPal(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	orders := map[string]string{
		"ORDER900":    paypalOrder("ORDER900", "900", "GBP", "12.49", "0.73"),
		"ORDEREUR":    paypalOrder("ORDEREUR", "901", "EUR", "12.50", "0.50"),
		"ORDERNOINV":  paypalOrder("ORDERNOINV", "", "GBP", "1.00", "0.10"),
		"ORDERGHOST":  paypalOrder("ORDERGHOST", "99999", "GBP", "1.00", "0.10"),
		"ORDERNOFEE":  paypalOrder("ORDERNOFEE", "901", "GBP", "12.50", ""),
		"ORDER901":    paypalOrder("ORDER901", "901", "GBP", "12.50", "0.62"),
		"APPRV900GBP": strings.Replace(paypalOrder("APPRV900GBP", "900", "GBP", "10.00", "0.40"), `"COMPLETED"`, `"APPROVED"`, 1),
		"APPRV900SEK": strings.Replace(paypalOrder("APPRV900SEK", "900", "SEK", "10.00", "0.40"), `"COMPLETED"`, `"APPROVED"`, 1),
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/oauth2/token":
			user, pass, _ := r.BasicAuth()
			if user != "paypal-client" || pass != "paypal-secret" {
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"error":"invalid_client"}`))
				return
			}
			w.Write([]byte(`{"access_token":"paypal-token","expires_in":32400}`))
		case r.Header.Get("Authorization") != "Bearer paypal-token":
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"name":"AUTHENTICATION_FAILURE"}`))
		case r.URL.Path == "/v1/notifications/verify-webhook-signature":
			raw, _ := io.ReadAll(r.Body)
			var in map[string]any
			_ = json.Unmarshal(raw, &in)
			if in["transmission_sig"] == "good-sig" && in["webhook_id"] == "WH-PARITY" {
				w.Write([]byte(`{"verification_status":"SUCCESS"}`))
				return
			}
			w.Write([]byte(`{"verification_status":"FAILURE"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v2/checkout/orders":
			raw, _ := io.ReadAll(r.Body)
			var in map[string]any
			_ = json.Unmarshal(raw, &in)
			canonical, _ := json.Marshal(in)
			sum := sha256.Sum256(canonical)
			digest := hex.EncodeToString(sum[:6])
			if strings.Contains(string(raw), `"currency_code":"SEK"`) {
				w.Write([]byte(`{"id":"ORDER` + digest + `","status":"CREATED","links":[{"rel":"self","href":"https://paypal.test/self"}]}`))
				return
			}
			w.Write([]byte(`{"id":"ORDER` + digest + `","status":"CREATED","links":[{"rel":"self","href":"https://paypal.test/self"},{"rel":"approve","href":"https://paypal.test/approve/` + digest + `"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v3/vault/setup-tokens":
			raw, _ := io.ReadAll(r.Body)
			var in map[string]any
			_ = json.Unmarshal(raw, &in)
			canonical, _ := json.Marshal(in)
			sum := sha256.Sum256(canonical)
			digest := hex.EncodeToString(sum[:6])
			w.Write([]byte(`{"id":"SETUP-PARITY","status":"PAYER_ACTION_REQUIRED","links":[{"rel":"approve","href":"https://paypal.test/vault/` + digest + `"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v3/vault/payment-tokens":
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id":"vault_parity","customer":{"id":"cust_1"},"payment_source":{"paypal":{"email_address":"ada@example.com"}}}`))
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v3/vault/payment-tokens/"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/refund"):
			switch r.URL.Path {
			case "/v2/payments/captures/CAP-REF-OK/refund":
				w.WriteHeader(http.StatusCreated)
				w.Write([]byte(`{"id":"REF-OK","status":"COMPLETED"}`))
			case "/v1/payments/sale/CAP-SALE/refund":
				w.WriteHeader(http.StatusCreated)
				w.Write([]byte(`{"id":"SALE-REF","state":"completed"}`))
			case "/v2/payments/captures/CAP-BAD/refund":
				w.WriteHeader(http.StatusUnprocessableEntity)
				w.Write([]byte(`{"name":"UNPROCESSABLE_ENTITY","message":"Refund refused"}`))
			case "/v2/payments/captures/CAP-DETAILS/refund":
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"name":"INVALID_REQUEST","details":[{"description":"Too late to refund"}]}`))
			default:
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"name":"RESOURCE_NOT_FOUND","message":"Not found"}`))
			}
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/capture"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/checkout/orders/"), "/capture")
			if order, ok := orders[id]; ok {
				w.Write([]byte(strings.Replace(order, `"APPROVED"`, `"COMPLETED"`, 1)))
				return
			}
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"name":"RESOURCE_NOT_FOUND"}`))
		case strings.HasPrefix(r.URL.Path, "/v2/checkout/orders/"):
			if order, ok := orders[strings.TrimPrefix(r.URL.Path, "/v2/checkout/orders/")]; ok {
				w.Write([]byte(order))
				return
			}
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"name":"RESOURCE_NOT_FOUND"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"name":"NOT_FOUND"}`))
		}
	})
	go http.Serve(listener, handler)
	return nil
}
