package main

import (
	"strings"

	"github.com/jung-kurt/gofpdf"
)

// A4 portrait, in millimetres. Adjacent labels share cut positions.
func reportFolderLabels(students []PesertaDidik) *gofpdf.Fpdf {
	const width, height = 85.0, 40.0
	const columns, rows = 2, 7
	const left, top = (210 - columns*width) / 2, (297 - rows*height) / 2
	p := reportPDF()
	p.SetTitle("Label Map Rapor - 85 x 40 mm", true)
	p.SetDrawColor(205, 205, 205)
	p.SetLineWidth(0.1)
	for i, student := range students {
		slot := i % (columns * rows)
		if slot == 0 {
			p.AddPage()
		}
		x := left + float64(slot%columns)*width
		y := top + float64(slot/columns)*height
		// Draw each shared edge once so all cutting guides stay equally light.
		if slot < columns {
			p.Line(x, y, x+width, y)
		}
		if slot%columns == 0 {
			p.Line(x, y, x, y+height)
		}
		p.Line(x+width, y, x+width, y+height)
		p.Line(x, y+height, x+width, y+height)
		center := x + width/2
		name := strings.ToUpper(strings.Join(strings.Fields(student.Nama), " "))
		size := 16.5
		p.SetFont("Times", "B", size)
		lines := p.SplitText(name, 66)
		// Keep long names inside their own label without truncating them.
		for len(lines) > 3 && size > 8 {
			size -= 0.5
			p.SetFont("Times", "B", size)
			lines = p.SplitText(name, 75)
		}
		gap := 6.8 * size / 16.5
		if len(lines) > 1 {
			gap = min(gap, 20/float64(len(lines)-1))
		}
		baseline := y + 17.5 - float64(len(lines)-1)*gap/2
		for _, line := range lines {
			p.Text(center-p.GetStringWidth(line)/2, baseline, line)
			baseline += gap
		}
		ids := "NIS / NISN : " + strings.TrimSpace(student.NIS) + " / " + strings.TrimSpace(student.NISN)
		p.SetFont("Times", "B", 14)
		if w := p.GetStringWidth(ids); w > 77 {
			p.SetFont("Times", "B", 14*77/w)
		}
		p.Text(center-p.GetStringWidth(ids)/2, baseline-gap+9, ids)
	}
	return p
}
