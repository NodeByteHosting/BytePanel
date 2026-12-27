package invoicepdf

import (
	"bytes"
	"os"
	"testing"
)

func sample() Document {
	return Document{
		Title: "Invoice #NB-2041", Number: "#NB-2041", Status: "pending", Company: "NodeByte Hosting",
		BilledTo: Party{Name: "Ada Lovelace", Lines: []string{"Snapshot Co", "1 Analytical Way", "London", "GB"}},
		From:     "NodeByte Hosting Ltd\n71-75 Shelton Street\nLondon WC2H 9JQ",
		Issued:   "31 Oct 2026", Due: "07 Nov 2026", InvoiceNo: "NB-2041", Currency: "GBP",
		Lines: []Line{
			{Description: "Game Lite (Oct 31, 2026 - Nov 30, 2026)", Quantity: 1, Price: "£2.50", Total: "£2.50"},
			{Description: "Extra RAM — 4 GB, a deliberately long description that has to wrap across more than one line in the item column", Quantity: 2, Price: "£3.00", Total: "£6.00"},
		},
		Subtotal: "£7.08", TaxLabel: "VAT (20%)", Tax: "£1.42", Total: "£8.50", AmountDue: "£6.00",
		Payments: []Payment{{Reference: "pi_3Q", Date: "31 Oct 2026", Method: "Stripe", Amount: "£2.50"}, {Date: "31 Oct 2026", Method: "Account credit", Amount: "£0.00"}},
		Site:     "billing.nodebyte.host",
	}
}

func TestRenderProducesPDF(t *testing.T) {
	out, err := Render(sample())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Fatalf("not a pdf: %q", out[:16])
	}
	if path := os.Getenv("INVOICE_PDF_SAMPLE"); path != "" {
		if err := os.WriteFile(path, out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
