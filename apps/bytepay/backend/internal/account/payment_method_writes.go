package account

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/extensions"
	"nodebytehosting/bytepay-backend/internal/gateways"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/links"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type savedMethods struct {
	stripe *gateways.Stripe
	paypal *gateways.PayPal
	saved  *gateways.Saved
}

func (h *Handlers) WithGateways(stripe *gateways.Stripe, paypal *gateways.PayPal, saved *gateways.Saved) *Handlers {
	h.gateways = &savedMethods{stripe: stripe, paypal: paypal, saved: saved}
	return h
}

var filterInt = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(0|[1-9][0-9]*)[ \t\n\r\v\f]*$`)

func requiredInteger(errs *validate.Errors, key string, value any) (int64, bool) {
	switch v := value.(type) {
	case nil:
		errs.Add(key, "required", nil)
	case bool:
		if v {
			return 1, true
		}
		errs.Add(key, "integer", nil)
	case json.Number:
		if n, err := strconv.ParseInt(v.String(), 10, 64); err == nil {
			return n, true
		}
		errs.Add(key, "integer", nil)
	case string:
		if filterInt.MatchString(v) {
			n, _ := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(v), "+"), 10, 64)
			return n, true
		}
		errs.Add(key, "integer", nil)
	default:
		errs.Add(key, "integer", nil)
	}
	return 0, false
}

func (h *Handlers) agreementGateway(r *http.Request, id int64) (*extensions.Gateway, error) {
	list, err := extensions.AgreementGateways(r.Context(), h.db, h.settings)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, nil
}

func (h *Handlers) gatewayUnreachable(w http.ResponseWriter, r *http.Request, err error) {
	h.log.Error("payment method gateway error", "error", err)
	laravel.WriteError(w, http.StatusBadGateway, lang.T(r.Context(), "The payment provider could not be reached. Please try again.", nil), "gateway_error")
}

func (h *Handlers) savedGateway(w http.ResponseWriter, r *http.Request, id int64) (*extensions.Gateway, map[string]any, bool) {
	ctx := r.Context()
	gateway, err := h.agreementGateway(r, id)
	if err != nil {
		h.fail(w, err)
		return nil, nil, false
	}
	if gateway == nil {
		laravel.WriteError(w, http.StatusUnprocessableEntity, lang.T(ctx, "account.invalid_payment_gateway", nil), "invalid_gateway")
		return nil, nil, false
	}
	if gateway.Extension != "Stripe" && gateway.Extension != "PayPal" {
		reqctx.ToLaravel(w, r)
		return nil, nil, false
	}
	cfg, err := h.settings.For(ctx, gatewayMorph, gateway.ID)
	if err != nil {
		h.fail(w, err)
		return nil, nil, false
	}
	return gateway, cfg, true
}

func (h *Handlers) SetupPaymentMethod(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.gateways == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	value, _ := laravel.Field(input, "gateway_id")
	id, _ := requiredInteger(errs, "gateway_id", value)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	gateway, cfg, ok := h.savedGateway(w, r, id)
	if !ok {
		return
	}
	returnURL := h.links.To(r, "/account/payment-methods", []links.Pair{{Key: "setup", Value: "return"}, {Key: "gateway", Value: strconv.FormatInt(gateway.ID, 10)}})
	if returnURL == "" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, lang.T(ctx, "Saved payment methods are not available right now.", nil), "panel_url_missing")
		return
	}
	user, _ := reqctx.UserID(ctx)
	var action map[string]any
	var err error
	if gateway.Extension == "Stripe" {
		action, err = h.gateways.stripe.SetupHeadless(ctx, r, cfg, user, returnURL)
	} else {
		action, err = h.gateways.paypal.SetupHeadless(ctx, cfg, h.cache, user, returnURL)
	}
	if err != nil {
		h.gatewayUnreachable(w, r, err)
		return
	}
	if action == nil {
		laravel.WriteError(w, http.StatusUnprocessableEntity, lang.T(ctx, "This payment method is not available here yet.", nil), "unsupported")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"action": action}})
}

func (h *Handlers) ConfirmPaymentMethod(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.gateways == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	value, _ := laravel.Field(input, "gateway_id")
	id, _ := requiredInteger(errs, "gateway_id", value)
	referenceValue, _ := laravel.Field(input, "reference")
	reference, isString := referenceValue.(string)
	switch {
	case referenceValue == nil:
		errs.Add("reference", "required", nil)
	case !isString:
		errs.Add("reference", "string", nil)
	case utf8.RuneCountInString(reference) > 255:
		errs.Add("reference", "max.string", map[string]string{"max": "255"})
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	gateway, cfg, ok := h.savedGateway(w, r, id)
	if !ok {
		return
	}
	user, _ := reqctx.UserID(ctx)
	var added bool
	var err error
	if gateway.Extension == "Stripe" {
		added, err = h.gateways.stripe.ConfirmAgreement(ctx, r, cfg, h.gateways.saved, user, reference)
	} else {
		added, err = h.gateways.paypal.ConfirmAgreement(ctx, r, cfg, h.cache, h.gateways.saved, user, reference)
	}
	if err != nil {
		h.gatewayUnreachable(w, r, err)
		return
	}
	if !added {
		laravel.WriteError(w, http.StatusUnprocessableEntity, lang.T(ctx, "Could not add payment method, setup not completed successfully.", nil), "setup_incomplete")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"added": true}})
}

func (h *Handlers) RemovePaymentMethod(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.gateways == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	user, _ := reqctx.UserID(ctx)
	var id int64
	var reference string
	var gatewayID sql.NullInt64
	var extension sql.NullString
	err := h.db.QueryRowContext(ctx, `SELECT b.id, b.external_reference, e.id, e.extension FROM billing_agreements b
		LEFT JOIN extensions e ON e.id = b.gateway_id AND e.type = 'gateway' AND e.deleted_at IS NULL
		WHERE b.user_id = ? AND b.ulid = ? AND b.deleted_at IS NULL ORDER BY b.id LIMIT 1`, user, r.PathValue("method")).Scan(&id, &reference, &gatewayID, &extension)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\BillingAgreement].`, "")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	failed := func() {
		laravel.WriteError(w, http.StatusBadGateway, lang.T(ctx, "Failed to remove payment method", nil), "gateway_error")
	}
	if !gatewayID.Valid {
		failed()
		return
	}
	if extension.String != "Stripe" && extension.String != "PayPal" {
		reqctx.ToLaravel(w, r)
		return
	}
	cfg, err := h.settings.For(ctx, gatewayMorph, gatewayID.Int64)
	if err != nil {
		h.fail(w, err)
		return
	}
	if extension.String == "Stripe" {
		err = h.gateways.stripe.CancelAgreement(ctx, cfg, reference)
	} else {
		err = h.gateways.paypal.CancelAgreement(ctx, cfg, reference)
	}
	if err != nil {
		h.log.Error("remove payment method failed", "agreement", id, "error", err)
		failed()
		return
	}
	if err := h.gateways.saved.Remove(ctx, r, id, user); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
