// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package billing

import (
	"bytes"
	"fmt"
	"strings"
)

const (
	pageWidth  = 595.0
	pageHeight = 842.0
	margin     = 50.0
)

type rgb struct{ R, G, B float64 }

var (
	inkColor    = rgb{0.09, 0.08, 0.08}
	mutedColor  = rgb{0.42, 0.40, 0.39}
	accentColor = rgb{1.0, 0.478, 0.0}
	lineColor   = rgb{0.88, 0.86, 0.85}
	softColor   = rgb{0.965, 0.957, 0.95}
)

type pdfCanvas struct {
	ops bytes.Buffer
}

func (c *pdfCanvas) fill(col rgb) {
	fmt.Fprintf(&c.ops, "%.3f %.3f %.3f rg\n", col.R, col.G, col.B)
}

func (c *pdfCanvas) stroke(col rgb) {
	fmt.Fprintf(&c.ops, "%.3f %.3f %.3f RG\n", col.R, col.G, col.B)
}

func (c *pdfCanvas) text(x, y float64, size float64, bold bool, col rgb, s string) {
	font := "F1"
	if bold {
		font = "F2"
	}
	c.fill(col)
	fmt.Fprintf(&c.ops, "BT /%s %.1f Tf 1 0 0 1 %.2f %.2f Tm (%s) Tj ET\n", font, size, x, pageHeight-y, pdfEscape(s))
}

func (c *pdfCanvas) textRight(xRight, y, size float64, bold bool, col rgb, s string) {
	c.text(xRight-textWidth(s, size, bold), y, size, bold, col, s)
}

func (c *pdfCanvas) rect(x, y, w, h float64, col rgb) {
	c.fill(col)
	fmt.Fprintf(&c.ops, "%.2f %.2f %.2f %.2f re f\n", x, pageHeight-y-h, w, h)
}

func (c *pdfCanvas) hline(x1, x2, y float64, col rgb) {
	c.stroke(col)
	fmt.Fprintf(&c.ops, "0.75 w %.2f %.2f m %.2f %.2f l S\n", x1, pageHeight-y, x2, pageHeight-y)
}

func pdfEscape(s string) string {
	s = asciiOnly(s)
	r := strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`)
	return r.Replace(s)
}

func asciiOnly(s string) string {
	s = strings.NewReplacer("₹", "INR ", "·", "-", "–", "-", "—", "-", "’", "'", "‘", "'", "“", `"`, "”", `"`, "×", "x").Replace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r < 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func textWidth(s string, size float64, bold bool) float64 {
	total := 0.0
	for _, r := range asciiOnly(s) {
		w := 556.0
		switch {
		case r == ' ' || r == '.' || r == ',' || r == ':' || r == ';' || r == '\'' || r == '|':
			w = 278
		case r == 'i' || r == 'l' || r == 'j' || r == 'I':
			w = 222
			if bold {
				w = 278
			}
		case r == 'f' || r == 't' || r == 'r' || r == '(' || r == ')' || r == '-' || r == '/':
			w = 333
		case r == 'm' || r == 'w':
			w = 833
		case r == 'M' || r == 'W':
			w = 889
		case r >= 'A' && r <= 'Z':
			w = 667
		case r >= '0' && r <= '9':
			w = 556
		}
		if bold && r >= 'a' && r <= 'z' && w == 556 {
			w = 611
		}
		total += w
	}
	return total * size / 1000
}

type invoiceLine struct {
	Description string
	Detail      string
	Amount      string
}

type invoiceDoc struct {
	Title     string
	Number    string
	Date      string
	Status    string
	From      []string
	BillTo    []string
	Lines     []invoiceLine
	Subtotal  string
	TaxLabel  string
	Tax       string
	Total     string
	PaymentID string
	Footer    string
}

func renderInvoicePDF(d invoiceDoc) []byte {
	var c pdfCanvas
	right := pageWidth - margin

	c.text(margin, 70, 22, true, inkColor, "forke")
	c.text(margin+textWidth("forke", 22, true)+1, 70, 22, true, accentColor, "*")
	c.text(margin+textWidth("forke*", 22, true)+6, 70, 22, false, mutedColor, "mail")
	c.textRight(right, 64, 18, true, inkColor, d.Title)
	c.textRight(right, 82, 9, false, mutedColor, d.Number)

	y := 120.0
	meta := [][2]string{{"Invoice number", d.Number}, {"Date", d.Date}, {"Status", d.Status}}
	for _, m := range meta {
		c.text(right-200, y, 9, false, mutedColor, m[0])
		c.textRight(right, y, 9, true, inkColor, m[1])
		y += 15
	}

	y = 190
	c.text(margin, y, 8, true, mutedColor, "FROM")
	c.text(320, y, 8, true, mutedColor, "BILL TO")
	for i, l := range d.From {
		c.text(margin, y+16+float64(i)*13, 9.5, i == 0, inkColor, l)
	}
	for i, l := range d.BillTo {
		c.text(320, y+16+float64(i)*13, 9.5, i == 0, inkColor, l)
	}

	rows := max(len(d.From), len(d.BillTo))
	y = y + 16 + float64(rows)*13 + 30
	c.rect(margin, y, right-margin, 24, softColor)
	c.text(margin+10, y+16, 8, true, mutedColor, "DESCRIPTION")
	c.textRight(right-10, y+16, 8, true, mutedColor, "AMOUNT")
	y += 24
	for _, l := range d.Lines {
		c.text(margin+10, y+18, 10, true, inkColor, l.Description)
		if l.Detail != "" {
			c.text(margin+10, y+32, 8.5, false, mutedColor, l.Detail)
		}
		c.textRight(right-10, y+18, 10, false, inkColor, l.Amount)
		y += 44
		c.hline(margin, right, y, lineColor)
	}

	y += 22
	totals := [][2]string{{"Subtotal", d.Subtotal}}
	if d.TaxLabel != "" {
		totals = append(totals, [2]string{d.TaxLabel, d.Tax})
	}
	for _, t := range totals {
		c.text(right-220, y, 9.5, false, mutedColor, t[0])
		c.textRight(right-10, y, 9.5, false, inkColor, t[1])
		y += 18
	}
	c.hline(right-230, right, y-6, lineColor)
	y += 10
	c.text(right-220, y, 11, true, inkColor, "Total")
	c.textRight(right-10, y, 11, true, inkColor, d.Total)

	if d.PaymentID != "" {
		y += 40
		c.text(margin, y, 8, true, mutedColor, "PAYMENT")
		c.text(margin, y+15, 9.5, false, inkColor, "Paid through Razorpay - payment ID "+d.PaymentID)
	}

	c.hline(margin, right, pageHeight-70, lineColor)
	c.text(margin, pageHeight-52, 8, false, mutedColor, d.Footer)

	return assemblePDF(c.ops.Bytes())
}

func assemblePDF(content []byte) []byte {
	var out bytes.Buffer
	offsets := []int{}
	obj := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> /Contents 6 0 R >>", pageWidth, pageHeight))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes()
}
