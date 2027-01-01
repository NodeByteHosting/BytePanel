package gateways

import (
	"context"
	"net/http"
	"strconv"
)

var stripeWebhookEvents = []string{
	"payment_intent.succeeded",
	"payment_intent.payment_failed",
	"payment_intent.processing",
	"setup_intent.succeeded",
	"subscription_schedule.canceled",
	"invoice.created",
	"invoice.payment_succeeded",
	"charge.updated",
}

func (s *Stripe) EnsureWebhook(ctx context.Context, cfg map[string]any, webhookURL string, storedSecret string) (string, bool, error) {
	list, err := s.send(ctx, cfg, http.MethodGet, "/webhook_endpoints", nil)
	if err != nil {
		return "", false, err
	}
	if data, ok := list["data"].([]any); ok {
		for _, item := range data {
			wh, _ := item.(map[string]any)
			if text(wh["url"]) != webhookURL {
				continue
			}
			if storedSecret != "" {
				return "", false, nil
			}
			if _, err := s.send(ctx, cfg, http.MethodDelete, "/webhook_endpoints/"+text(wh["id"]), nil); err != nil {
				return "", false, err
			}
			break
		}
	}
	fields := []formField{{"url", webhookURL}, {"description", "BytePay Stripe Webhook"}}
	for i, event := range stripeWebhookEvents {
		fields = append(fields, formField{"enabled_events[" + strconv.Itoa(i) + "]", event})
	}
	fields = append(fields, formField{"api_version", stripeAPIVersion})
	created, err := s.send(ctx, cfg, http.MethodPost, "/webhook_endpoints", fields)
	if err != nil {
		return "", false, err
	}
	return text(created["secret"]), true, nil
}
