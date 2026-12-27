package invoicepdf

import (
	"bytes"
	_ "embed"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"
)

//go:embed fonts/DejaVuSans.ttf
var regularFont []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var boldFont []byte

//go:embed fonts/pdf-logo.png
var DefaultLogo []byte

type Party struct {
	Name  string
	Lines []string
}

type Line struct {
	Description string
	Quantity    int64
	Price       string
	Total       string
}

type Payment struct {
	Reference string
	Date      string
	Method    string
	Amount    string
}

type Document struct {
	Proforma  bool
	Title     string
	Number    string
	Status    string
	Company   string
	BilledTo  Party
	From      string
	Issued    string
	Due       string
	InvoiceNo string
	Currency  string
	Lines     []Line
	Subtotal  string
	TaxLabel  string
	Tax       string
	Total     string
	AmountDue string
	Payments  []Payment
	Site      string
	Logo      []byte
	LogoType  string
	Labels    map[string]string
}

const px = 25.4 / 96

func pt(cssPx float64) float64 { return cssPx * 0.75 }

type rgb struct{ r, g, b int }

func hex(s string) rgb {
	s = strings.TrimPrefix(s, "#")
	v, _ := strconv.ParseUint(s, 16, 32)
	return rgb{int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff)}
}

var (
	navy      = hex("#0b3a5b")
	accent    = hex("#12a4c3")
	ink       = hex("#142133")
	muted     = hex("#6b7a8c")
	paleBlue  = hex("#9cc7e0")
	headerInk = hex("#45566b")
	headerBg  = hex("#f2f6fa")
	border    = hex("#e3e8ef")
	rowLine   = hex("#edf1f5")
	grandKey  = hex("#cfe4f2")
	dueInk    = hex("#a15c00")
)

var statusColours = map[string][2]rgb{
	"paid":      {hex("#0f7a4f"), hex("#e3f6ec")},
	"pending":   {hex("#a15c00"), hex("#fff1db")},
	"cancelled": {hex("#5b6472"), hex("#eef0f3")},
}

type pdf struct {
	*fpdf.Fpdf
}

func (p pdf) text(c rgb) { p.SetTextColor(c.r, c.g, c.b) }
func (p pdf) fill(c rgb) { p.SetFillColor(c.r, c.g, c.b) }
func (p pdf) draw(c rgb) { p.SetDrawColor(c.r, c.g, c.b) }
func (p pdf) font(bold bool, size float64) {
	style := ""
	if bold {
		style = "B"
	}
	p.SetFont("DejaVu", style, pt(size))
}

func (d Document) label(key, fallback string) string {
	if v, ok := d.Labels[key]; ok && v != "" {
		return v
	}
	return fallback
}

func spaced(s string) string {
	return strings.ToUpper(s)
}

func Render(d Document) ([]byte, error) {
	f := fpdf.New("P", "mm", "A4", "")
	f.SetMargins(0, 0, 0)
	f.SetAutoPageBreak(true, 22)
	f.AddUTF8FontFromBytes("DejaVu", "", regularFont)
	f.AddUTF8FontFromBytes("DejaVu", "B", boldFont)
	p := pdf{f}
	pageW, pageH := f.GetPageSize()
	side := 48 * px
	inner := pageW - 2*side

	f.SetFooterFunc(func() {
		y := pageH - (16+22+14)*px
		p.draw(border)
		f.SetLineWidth(px)
		f.Line(side, y, pageW-side, y)
		p.font(false, 9)
		p.text(muted)
		f.SetXY(side, y+16*px)
		f.CellFormat(inner/2, 5, "Thank you for choosing "+d.Company+".", "", 0, "L", false, 0, "")
		f.CellFormat(inner/2, 5, d.Site, "", 0, "R", false, 0, "")
	})
	f.AddPage()

	bandH := (34 + 38 + 30) * px
	p.fill(navy)
	f.Rect(0, 0, pageW, bandH, "F")
	logo := d.Logo
	logoType := d.LogoType
	if len(logo) == 0 {
		logo, logoType = DefaultLogo, "PNG"
	}
	x := side
	if len(logo) > 0 {
		opts := fpdf.ImageOptions{ImageType: strings.ToUpper(logoType), ReadDpi: false}
		info := f.RegisterImageOptionsReader("logo", opts, bytes.NewReader(logo))
		if info != nil && f.Err() == false {
			h := 38 * px
			w := h * info.Width() / info.Height()
			f.ImageOptions("logo", x, 34*px, w, h, false, opts, 0, "")
			x += w + 12*px
		}
	}
	p.text(rgb{255, 255, 255})
	p.font(true, 17)
	f.SetXY(x, 34*px+2)
	f.CellFormat(pageW*0.6-x, 7, d.Company, "", 2, "L", false, 0, "")
	p.text(paleBlue)
	p.font(false, 9)
	f.SetX(x)
	f.CellFormat(pageW*0.6-x, 4, spaced("Billing"), "", 0, "L", false, 0, "")
	title := "INVOICE"
	if d.Proforma {
		title = "PROFORMA"
	}
	p.text(rgb{255, 255, 255})
	p.font(true, 24)
	f.SetXY(pageW*0.6, 34*px)
	f.CellFormat(pageW*0.4-side, 9, title, "", 2, "R", false, 0, "")
	p.text(paleBlue)
	p.font(false, 11)
	f.SetX(pageW * 0.6)
	f.CellFormat(pageW*0.4-side, 5, d.Number, "", 0, "R", false, 0, "")
	p.fill(accent)
	f.Rect(0, bandH, pageW, 4*px, "F")

	y := bandH + 4*px + 30*px
	colours, ok := statusColours[d.Status]
	if !ok {
		colours = statusColours["cancelled"]
	}
	p.font(true, 9)
	status := spaced(strings.ToUpper(d.Status[:1]) + d.Status[1:])
	pillW := f.GetStringWidth(status) + 24*px
	p.fill(colours[1])
	f.RoundedRect(side, y, pillW, 18*px, 9*px, "1234", "F")
	p.text(colours[0])
	f.SetXY(side, y)
	f.CellFormat(pillW, 18*px, status, "", 0, "C", false, 0, "")
	p.text(muted)
	p.font(false, 10.5)
	f.SetXY(pageW/2, y)
	f.CellFormat(pageW/2-side, 18*px, d.Title, "", 0, "R", false, 0, "")
	y += 18*px + 22*px

	cardTop := y
	widths := []float64{inner * 0.34, inner * 0.30, inner * 0.30}
	gap := inner * 0.03
	cardH := 0.0
	measure := func(lines int) float64 { return 14*px*2 + 4 + float64(lines)*4.2 }
	billedLines := append([]string{d.BilledTo.Name}, d.BilledTo.Lines...)
	fromLines := strings.Split(strings.ReplaceAll(d.From, "\r\n", "\n"), "\n")
	metaRows := [][2]string{{d.label("invoice_date", "Invoice Date"), d.Issued}}
	if d.Proforma {
		metaRows[0][0] = d.label("proforma_invoice_date", "Proforma Invoice Date")
	}
	if d.Due != "" {
		metaRows = append(metaRows, [2]string{"Due", d.Due})
	}
	if d.InvoiceNo != "" {
		metaRows = append(metaRows, [2]string{d.label("invoice_no", "Invoice No"), d.InvoiceNo})
	}
	metaRows = append(metaRows, [2]string{"Currency", d.Currency})
	for _, n := range []int{len(billedLines), len(fromLines), len(metaRows) - 1} {
		if h := measure(n); h > cardH {
			cardH = h
		}
	}
	p.draw(border)
	f.SetLineWidth(px)
	cx := side
	for i, w := range widths {
		f.RoundedRect(cx, cardTop, w, cardH, 6*px, "1234", "D")
		innerX, innerW := cx+16*px, w-32*px
		f.SetXY(innerX, cardTop+14*px)
		switch i {
		case 0, 1:
			heading := "BILLED TO"
			lines := fromLines
			if i == 0 {
				lines = d.BilledTo.Lines
			} else {
				heading = "FROM"
			}
			p.text(muted)
			p.font(false, 8.5)
			f.CellFormat(innerW, 4, heading, "", 2, "L", false, 0, "")
			f.SetX(innerX)
			p.text(ink)
			if i == 0 {
				p.font(true, 10.5)
				f.MultiCell(innerW, 4.2, d.BilledTo.Name, "", "L", false)
			}
			p.font(false, 10.5)
			for _, line := range lines {
				f.SetX(innerX)
				f.MultiCell(innerW, 4.2, line, "", "L", false)
			}
		case 2:
			for _, row := range metaRows {
				f.SetX(innerX)
				p.text(muted)
				p.font(false, 10.5)
				f.CellFormat(innerW*0.55, 5.2, row[0], "", 0, "L", false, 0, "")
				p.text(ink)
				p.font(true, 10.5)
				f.CellFormat(innerW*0.45, 5.2, row[1], "", 2, "R", false, 0, "")
			}
		}
		cx += w + gap
	}
	y = cardTop + cardH + 26*px

	table := func(top float64, headers []string, cols []float64, align []string, rows [][]string) float64 {
		f.SetY(top)
		p.fill(headerBg)
		p.text(headerInk)
		p.font(false, 8.5)
		headH := 9*px*2 + 3
		f.Rect(side, top, inner, headH, "F")
		hx := side
		for i, h := range headers {
			f.SetXY(hx+10*px, top)
			f.CellFormat(cols[i]-20*px, headH, strings.ToUpper(h), "", 0, align[i], false, 0, "")
			hx += cols[i]
		}
		f.SetY(top + headH)
		lineY := f.GetY()
		p.draw(accent)
		f.SetLineWidth(2 * px)
		f.Line(side, lineY, side+inner, lineY)
		p.text(ink)
		p.font(false, 10.5)
		f.SetLineWidth(px)
		p.draw(rowLine)
		for _, row := range rows {
			startY := f.GetY()
			lines := f.SplitText(row[0], cols[0]-20*px)
			h := float64(len(lines))*4.4 + 20*px
			if startY+h > pageH-24 {
				f.AddPage()
				startY = 20
			}
			f.SetXY(side, startY)
			x := side
			for i, cell := range row {
				f.SetXY(x+10*px, startY+10*px)
				if i == 0 {
					f.MultiCell(cols[i]-20*px, 4.4, cell, "", "L", false)
				} else {
					f.CellFormat(cols[i]-20*px, 4.4, cell, "", 0, align[i], false, 0, "")
				}
				x += cols[i]
			}
			f.Line(side, startY+h, side+inner, startY+h)
			f.SetY(startY + h)
		}
		return f.GetY()
	}

	itemCols := []float64{inner - (60+110+110)*px, 60 * px, 110 * px, 110 * px}
	rows := make([][]string, len(d.Lines))
	for i, l := range d.Lines {
		rows[i] = []string{l.Description, strconv.FormatInt(l.Quantity, 10), l.Price, l.Total}
	}
	y = table(y, []string{d.label("item", "Item"), d.label("quantity", "Quantity"), d.label("unit_price", "Unit Price"), d.label("total", "Total")},
		itemCols, []string{"L", "R", "R", "R"}, rows)

	y += 18 * px
	totalsX := side + inner*0.54
	totalsW := inner * 0.46
	row := func(key, value string, keyColour, valueColour rgb, size float64, fillColour *rgb, bold bool) {
		h := 6*px*2 + 4
		if fillColour != nil {
			p.fill(*fillColour)
			f.Rect(totalsX, y, totalsW, h+2, "F")
		}
		f.SetXY(totalsX+10*px, y)
		p.text(keyColour)
		p.font(bold, size)
		f.CellFormat(totalsW/2-10*px, h, key, "", 0, "L", false, 0, "")
		p.text(valueColour)
		p.font(true, size)
		f.CellFormat(totalsW/2-10*px, h, value, "", 0, "R", false, 0, "")
		y += h
		if fillColour != nil {
			y += 2
		}
	}
	if d.Tax != "" {
		row(d.label("subtotal", "Subtotal"), d.Subtotal, muted, ink, 10.5, nil, false)
		row(d.TaxLabel, d.Tax, muted, ink, 10.5, nil, false)
	}
	white := rgb{255, 255, 255}
	row(d.label("total", "Total"), d.Total, grandKey, white, 13, &navy, false)
	if d.AmountDue != "" {
		row("Amount due", d.AmountDue, dueInk, dueInk, 10.5, nil, true)
	}

	if len(d.Payments) > 0 {
		y += 34 * px
		p.text(navy)
		p.font(true, 11)
		f.SetXY(side, y)
		f.CellFormat(inner, 5, "Payments", "", 2, "L", false, 0, "")
		payCols := []float64{inner * 0.32, inner * 0.2, inner * 0.28, inner * 0.2}
		payRows := make([][]string, len(d.Payments))
		for i, pm := range d.Payments {
			ref := pm.Reference
			if ref == "" {
				ref = "—"
			}
			payRows[i] = []string{ref, pm.Date, pm.Method, pm.Amount}
		}
		table(f.GetY()+8*px, []string{d.label("transaction_id", "Transaction ID"), d.label("payment_date", "Payment Date"), d.label("payment_method", "Payment Method"), d.label("amount", "Amount")},
			payCols, []string{"L", "L", "L", "R"}, payRows)
	}

	var out bytes.Buffer
	if err := f.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
