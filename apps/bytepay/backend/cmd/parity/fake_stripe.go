package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func requestDigest(r *http.Request) string {
	raw, _ := io.ReadAll(r.Body)
	values, _ := url.ParseQuery(string(raw))
	sum := sha256.Sum256([]byte(values.Encode()))
	return hex.EncodeToString(sum[:6])
}

func startFakeStripe(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer sk_parity" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"message":"Invalid API Key provided"}}`))
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/customers":
			w.Write([]byte(`{"id":"cus_` + requestDigest(r) + `","object":"customer"}`))
		case r.URL.Path == "/v1/customers/cus_deleted":
			w.Write([]byte(`{"id":"cus_deleted","object":"customer","deleted":true}`))
		case strings.HasPrefix(r.URL.Path, "/v1/customers/cus_"):
			w.Write([]byte(`{"id":"` + strings.TrimPrefix(r.URL.Path, "/v1/customers/") + `","object":"customer"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/payment_intents":
			raw, _ := io.ReadAll(r.Body)
			values, _ := url.ParseQuery(string(raw))
			sum := sha256.Sum256([]byte(values.Encode()))
			digest := hex.EncodeToString(sum[:6])
			switch values.Get("payment_method") {
			case "pm_currency":
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":{"type":"invalid_request_error","message":"The currency provided (sek) is not supported."}}`))
				return
			case "pm_decline":
				w.WriteHeader(http.StatusPaymentRequired)
				w.Write([]byte(`{"error":{"type":"card_error","message":"Your card was declined."}}`))
				return
			}
			if values.Get("confirm") == "true" {
				w.Write([]byte(`{"id":"pi_` + digest + `","object":"payment_intent","status":"succeeded"}`))
				return
			}
			w.Write([]byte(`{"id":"pi_` + digest + `","object":"payment_intent","client_secret":"pi_` + digest + `_secret"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/refunds":
			raw, _ := io.ReadAll(r.Body)
			values, _ := url.ParseQuery(string(raw))
			if values.Get("payment_intent") == "pi_refund_fail" {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":{"type":"invalid_request_error","code":"charge_already_refunded","message":"Charge ch_1 has already been refunded. Refunds cannot exceed the original charge amount."}}`))
				return
			}
			sum := sha256.Sum256([]byte(values.Encode()))
			w.Write([]byte(`{"id":"re_` + hex.EncodeToString(sum[:6]) + `","object":"refund"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/setup_intents":
			digest := requestDigest(r)
			w.Write([]byte(`{"id":"seti_` + digest + `000000000000","object":"setup_intent","client_secret":"seti_` + digest + `_secret"}`))
		case strings.HasPrefix(r.URL.Path, "/v1/setup_intents/"):
			switch strings.TrimPrefix(r.URL.Path, "/v1/setup_intents/") {
			case "seti_PARITYCARD00000000000000000":
				w.Write([]byte(`{"id":"seti_PARITYCARD00000000000000000","status":"succeeded","metadata":{"user_id":"1","is_billing_agreement":"1"},"payment_method":"pm_card","latest_attempt":null}`))
			case "seti_PARITYIDEAL0000000000000000":
				w.Write([]byte(`{"id":"seti_PARITYIDEAL0000000000000000","status":"succeeded","metadata":{"user_id":"1","is_billing_agreement":"1"},"payment_method":"pm_ideal","latest_attempt":{"payment_method_details":{"type":"ideal","ideal":{"generated_sepa_debit":"pm_sepa"}}}}`))
			case "seti_PARITYWAIT00000000000000000":
				w.Write([]byte(`{"id":"seti_PARITYWAIT00000000000000000","status":"requires_payment_method","metadata":{"user_id":"1","is_billing_agreement":"1"}}`))
			case "seti_PARITYOTHER0000000000000000":
				w.Write([]byte(`{"id":"seti_PARITYOTHER0000000000000000","status":"succeeded","metadata":{"user_id":"2","is_billing_agreement":"1"},"payment_method":"pm_card"}`))
			default:
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"error":{"type":"invalid_request_error","message":"No such setupintent"}}`))
			}
		case r.URL.Path == "/v1/payment_methods/pm_card":
			w.Write([]byte(`{"id":"pm_card","type":"card","card":{"brand":"visa","last4":"4242","exp_month":2,"exp_year":2028}}`))
		case r.URL.Path == "/v1/payment_methods/pm_sepa":
			w.Write([]byte(`{"id":"pm_sepa","type":"sepa_debit","sepa_debit":{"last4":"3000"}}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/detach"):
			w.Write([]byte(`{"id":"detached"}`))
		case r.URL.Path == "/v1/payment_intents/pi_ok900":
			w.Write([]byte(`{"id":"pi_ok900","status":"succeeded","amount":1000,"metadata":{"invoice_id":"900"}}`))
		case r.URL.Path == "/v1/payment_intents/pi_wait900":
			w.Write([]byte(`{"id":"pi_wait900","status":"processing","amount":1000,"metadata":{"invoice_id":"900"}}`))
		case r.URL.Path == "/v1/payment_intents/pi_other":
			w.Write([]byte(`{"id":"pi_other","status":"succeeded","amount":1000,"metadata":{"invoice_id":"901"}}`))
		case r.URL.Path == "/v1/balance_transactions/txn_parity":
			w.Write([]byte(`{"id":"txn_parity","object":"balance_transaction","fee":59}`))
		case r.URL.Path == "/v1/balance_transactions/txn_round":
			w.Write([]byte(`{"id":"txn_round","object":"balance_transaction","fee":200}`))
		case strings.HasPrefix(r.URL.Path, "/v1/balance_transactions/"):
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"message":"No such balance transaction"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"message":"Unrecognized request URL"}}`))
		}
	})
	go http.Serve(listener, handler)
	return nil
}
