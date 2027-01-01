package billing

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/invoicepdf"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/settings"
)

var scheme = regexp.MustCompile(`^https?://`)

func (h *Handlers) WithStorage(path, panelURL string) *Handlers {
	h.storage, h.panelURL = path, panelURL
	return h
}

func (h *Handlers) logo(ctx context.Context) ([]byte, string) {
	if h.storage == "" {
		return nil, ""
	}
	v, _ := h.settings.Get(ctx, "logo")
	name, _ := settings.PHPString(v)
	if name == "" {
		return nil, ""
	}
	full := filepath.Join(h.storage, filepath.FromSlash(strings.TrimPrefix(name, "public/")))
	if rel, err := filepath.Rel(h.storage, full); err != nil || strings.HasPrefix(rel, "..") {
		return nil, ""
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, ""
	}
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(full), "."))
	if ext == "JPEG" {
		ext = "JPG"
	}
	if ext != "PNG" && ext != "JPG" && ext != "GIF" {
		return nil, ""
	}
	return data, ext
}

func lineText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return strings.Trim(string(raw), `"`)
}

func (h *Handlers) InvoiceDocument(ctx context.Context, id, owner int64) (*invoicepdf.Document, string, error) {
	detail, _, err := h.LoadInvoiceDetail(ctx, id, owner)
	if err != nil || detail == nil {
		return nil, "", err
	}
	setting := func(key string) string {
		v, _ := h.settings.Get(ctx, key)
		s, _ := settings.PHPString(v)
		return s
	}
	proformaSetting, _ := h.settings.Get(ctx, "invoice_proforma")
	proforma := detail.Number == nil && settings.Truthy(proformaSetting)
	ref := strconv.FormatInt(detail.ID, 10)
	if detail.Number != nil {
		ref = *detail.Number
	}
	title := lang.T(ctx, "invoices.invoice", map[string]string{"id": ref})
	if proforma {
		title = lang.T(ctx, "invoices.proforma_invoice", map[string]string{"id": strconv.FormatInt(detail.ID, 10)})
	}
	company := setting("company_name")
	if company == "" {
		company = "Paymenter"
	}
	doc := &invoicepdf.Document{
		Proforma: proforma, Title: title, Number: "#" + ref, Status: detail.Status, Company: company,
		BilledTo: invoicepdf.Party{Name: detail.IssuedTo.Name},
		Currency: detail.currencyCode,
		Total:    detail.Totals.Total.Formatted,
		Labels:   map[string]string{},
	}
	for _, key := range []string{"invoice_date", "proforma_invoice_date", "invoice_no", "item", "quantity", "unit_price", "total", "subtotal", "transaction_id", "payment_date", "payment_method", "amount"} {
		doc.Labels[key] = lang.T(ctx, "invoices."+key, nil)
	}
	for _, line := range detail.IssuedTo.Lines {
		doc.BilledTo.Lines = append(doc.BilledTo.Lines, lineText(line))
	}
	if s, ok := detail.BillTo.(string); ok {
		doc.From = s
	} else if detail.BillTo != nil {
		doc.From, _ = settings.PHPString(detail.BillTo)
	}
	if detail.CreatedAt.Valid {
		doc.Issued = detail.CreatedAt.Time.In(h.location).Format("02 Jan 2006")
	}
	if detail.DueAt != nil && len(*detail.DueAt) >= 10 {
		if t, err := time.ParseInLocation("2006-01-02", (*detail.DueAt)[:10], h.location); err == nil {
			doc.Due = t.Format("02 Jan 2006")
		}
	}
	if detail.Number != nil {
		doc.InvoiceNo = *detail.Number
	}
	for _, it := range detail.Items {
		description := ""
		if it.Description != nil {
			description = *it.Description
		}
		doc.Lines = append(doc.Lines, invoicepdf.Line{Description: description, Quantity: it.Quantity, Price: it.Price.Formatted, Total: it.Total.Formatted})
	}
	if tax := detail.Totals.Tax; tax != nil && tax.Amount.Amount != "" && tax.Amount.Amount != "0.00" && tax.Amount.Amount != "0" {
		doc.Subtotal = detail.Totals.Subtotal.Formatted
		name, rate := "", ""
		if tax.Name != nil {
			name = *tax.Name
		}
		if tax.Rate != nil {
			rate = money.FloatString(*tax.Rate)
		}
		doc.TaxLabel = name + " (" + rate + "%)"
		doc.Tax = tax.Amount.Formatted
	}
	succeeded := 0
	for _, t := range detail.Transactions {
		if t.Status != "succeeded" {
			continue
		}
		succeeded++
		p := invoicepdf.Payment{Amount: t.Amount.Formatted, Method: "Account credit"}
		if t.TransactionID != nil {
			p.Reference = *t.TransactionID
		}
		if t.Gateway != nil && !t.PaidWithCredits {
			p.Method = *t.Gateway
		}
		if t.CreatedAt.Valid {
			p.Date = t.CreatedAt.Time.In(h.location).Format("02 Jan 2006")
		}
		doc.Payments = append(doc.Payments, p)
	}
	if detail.Status == "pending" && succeeded > 0 {
		doc.AmountDue = detail.Remaining.Formatted
	}
	site := h.panelURL
	if site == "" {
		site = h.appURL
	}
	doc.Site = scheme.ReplaceAllString(strings.TrimRight(site, "/"), "")
	doc.Logo, doc.LogoType = h.logo(ctx)
	return doc, ref, nil
}

func (h *Handlers) InvoicePDF(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	raw := r.PathValue("invoice")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Invoice`, raw)
		return
	}
	doc, ref, err := h.InvoiceDocument(ctx, id, userID(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	if doc == nil {
		notFound(w, `App\Models\Invoice`, strconv.FormatInt(id, 10))
		return
	}
	out, err := invoicepdf.Render(*doc)
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="invoice-`+ref+`.pdf"`)
	w.WriteHeader(http.StatusOK)
	w.Write(out)
}
