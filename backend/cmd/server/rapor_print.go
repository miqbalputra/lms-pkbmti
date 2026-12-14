package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gofiber/fiber/v2"
	"github.com/jung-kurt/gofpdf"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
)

//go:embed rapor_assets/layout.json
var reportLayout []byte

//go:embed rapor_assets/fonts/*.ttf
var reportFonts embed.FS

var reportSubjectRows = [...]int{19, 21, 23, 26, 28, 30, 32, 34, 38, 40}

type reportTemplateCell struct {
	Address string
	Text    string
	Style   *excelize.Style
	Runs    []excelize.RichTextRun
	role    string
}
type reportTemplatePicture struct {
	Cell                string
	Data                []byte
	Extension           string
	Format              *excelize.GraphicOptions
	X, Y, Width, Height float64
}
type reportTemplate struct {
	Name         string
	Columns      []float64
	Rows         []float64
	Cells        []reportTemplateCell
	Merges       []string
	Pictures     []reportTemplatePicture
	ColumnPoints []float64
	values       map[string]string
	continuation bool
	extraRows    []int
	styled       bool
	signatureRow int
}

func reportPDF() *gofpdf.Fpdf {
	p := gofpdf.New("P", "mm", "A4", "")
	p.SetMargins(10, 16, 10)
	p.SetCellMargin(0)
	p.SetAutoPageBreak(false, 10)
	p.AddUTF8FontFromBytes("Report", "", goregular.TTF)
	p.AddUTF8FontFromBytes("Report", "B", gobold.TTF)
	p.AddUTF8FontFromBytes("Report", "I", goitalic.TTF)
	p.AddUTF8FontFromBytes("Report", "BI", gobolditalic.TTF)
	for _, font := range []struct{ family, file string }{{"Narrow", "ArialNarrow"}, {"Times", "Times"}, {"Arial", "Arial"}} {
		for _, weight := range []struct{ style, suffix string }{{"", ""}, {"B", "-Bold"}, {"I", "-Italic"}, {"BI", "-BoldItalic"}} {
			data, err := reportFonts.ReadFile("rapor_assets/fonts/" + font.file + weight.suffix + ".ttf")
			if err == nil {
				p.AddUTF8FontFromBytes(font.family, weight.style, data)
			}
		}
	}
	p.SetFont("Report", "", 11)
	return p
}

var reportMeasureOnce sync.Once
var reportMeasureMutex sync.Mutex
var reportMeasure *gofpdf.Fpdf

func reportTextFits(text string) bool {
	return reportAreaFits(text, 94, 4)
}
func reportAreaFits(text string, width float64, maxLines int) bool {
	if text == "" {
		return true
	}
	if len([]rune(text)) > 600 {
		return false
	}
	reportMeasureOnce.Do(func() {
		reportMeasure = gofpdf.New("P", "mm", "A4", "")
		reportMeasure.SetCellMargin(0)
		font, _ := reportFonts.ReadFile("rapor_assets/fonts/ArialNarrow.ttf")
		reportMeasure.AddUTF8FontFromBytes("Narrow", "", font)
		reportMeasure.SetFont("Narrow", "", 11)
	})
	reportMeasureMutex.Lock()
	defer reportMeasureMutex.Unlock()
	return len(reportMeasure.SplitText(text, width)) <= maxLines
}
func reportClassName(n int) string {
	names := []string{"", "Satu", "Dua", "Tiga", "Empat", "Lima", "Enam", "Tujuh", "Delapan", "Sembilan", "Sepuluh", "Sebelas", "Dua Belas"}
	if n > 0 && n < len(names) {
		return reportRoman(n) + " (" + names[n] + ")"
	}
	return fmt.Sprint(n)
}
func reportDate(v string) string {
	t, e := time.Parse("2006-01-02", v)
	if e != nil {
		return v
	}
	months := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%d %s %d", t.Day(), months[int(t.Month())], t.Year())
}
func reportPrintName(name string) string {
	formatPart := func(part string) string {
		// Preserve intentional mixed case, such as McDonald, and normalize
		// the first letter of each part of the name.
		if part == strings.ToUpper(part) {
			part = strings.ToLower(part)
		}
		for i, r := range part {
			if unicode.IsLetter(r) {
				return part[:i] + string(unicode.ToTitle(r)) + part[i+len(string(r)):]
			}
		}
		return part
	}
	var printed strings.Builder
	start := 0
	for i, r := range name {
		if unicode.IsSpace(r) || r == '.' || unicode.Is(unicode.Pd, r) {
			printed.WriteString(formatPart(name[start:i]))
			printed.WriteRune(r)
			start = i + len(string(r))
		}
	}
	printed.WriteString(formatPart(name[start:]))
	return printed.String()
}

var identityWord = regexp.MustCompile("[\\p{L}\\p{M}]+")

func reportIdentityText(value string) string {
	return identityWord.ReplaceAllStringFunc(value, func(word string) string {
		if strings.EqualFold(word, "rt") || strings.EqualFold(word, "rw") {
			return strings.ToUpper(word)
		}
		return reportPrintName(strings.ToLower(word))
	})
}

func reportValues(d ReportDocument, name string) map[string]string {
	v := map[string]string{}
	studentName := reportPrintName(d.Student.Nama)
	if name == "CETAK RAPOR" {
		semester := "1 (Satu)"
		if d.Scope.Semester == "Genap" {
			semester = "2 (Dua)"
		}
		v = map[string]string{"A9": d.Config.Program, "F11": studentName, "F12": d.Student.NIS, "F13": d.Student.NISN, "AA11": reportClassName(d.Class.Jenjang), "AA12": d.Config.Phase, "AA13": semester, "AA14": d.Class.TahunAjaran.NamaTahunAjaran, "H47": strconv.Itoa(d.Attendance.Sakit), "H48": strconv.Itoa(d.Attendance.Izin), "H49": strconv.Itoa(d.Attendance.Alpa), "L47": d.Details.Note, "U61": d.Config.City + ", " + reportDate(d.Config.Date), "T68": d.Config.Teacher, "U69": "NIP. " + d.Config.TeacherNIP, "J78": d.Config.Principal, "J79": "NIP. " + d.Config.PrincipalNIP, "A52": "", "C44": "-", "K44": "-"}
		if d.Scope.Semester == "Genap" {
			decision := "TINGGAL DI KELAS " + reportClassName(d.Class.Jenjang)
			if d.Details.Promotion == "naik" {
				decision = "NAIK KELAS ke " + d.Details.NextClass
			}
			if d.Details.Promotion == "lulus" {
				decision = "LULUS"
			} else if d.Details.Promotion == "belum_lulus" {
				decision = "BELUM LULUS"
			}
			if d.Details.Promotion != "" {
				v["A52"] = "Berdasarkan Laporan Hasil Belajar (Rapor) Kelas " + reportClassName(d.Class.Jenjang) + " Fase " + d.Config.Phase + " Semester 1 (Satu) dan Semester 2 (Dua) Kurikulum Merdeka, maka peserta didik " + studentName + " dinyatakan " + decision + "."
				if d.Class.Jenjang == 6 && (d.Details.Promotion == "lulus" || d.Details.Promotion == "belum_lulus") {
					v["A52"] = "Berdasarkan pertimbangan kelulusan peserta didik dan Laporan Hasil belajar (Rapor) Fase A, B, C, serta hasil Ujian Pendidikan Kesetaraan (UPK) PKBM Tunas Ilmu, maka peserta didik " + studentName + " dinyatakan " + decision + " dari Program Kesetaraan Paket A PKBM Tunas Ilmu."
				}
			}
		}
		if len(d.Details.Extras) > 0 {
			a, b := []string{}, []string{}
			for _, e := range d.Details.Extras {
				a = append(a, e.Name)
				b = append(b, e.Description)
			}
			v["C44"] = strings.Join(a, "\n")
			v["K44"] = strings.Join(b, "\n")
		}
		for i, r := range reportSubjectRows {
			for _, col := range []string{"A", "C", "K", "N"} {
				v[fmt.Sprintf("%s%d", col, r)] = ""
			}
			v[fmt.Sprintf("N%d", r+1)] = ""
			if i < len(d.Subjects) && d.Subjects[i].Name != "" {
				m := d.Subjects[i]
				number := m.Number
				if number == 0 {
					number = i + 1
				}
				v[fmt.Sprintf("A%d", r)] = strconv.Itoa(number)
				v[fmt.Sprintf("C%d", r)] = m.Name
				if m.Score != nil {
					v[fmt.Sprintf("K%d", r)] = fmt.Sprintf("%.0f", *m.Score)
				}
				v[fmt.Sprintf("N%d", r)] = m.Strength
				v[fmt.Sprintf("N%d", r+1)] = m.Growth
			}
		}
	} else if name == "CETAK COVER" {
		v = map[string]string{"A6": d.Config.Program, "B26": strings.ToUpper(d.Student.Nama), "B30": d.Student.NIS, "F30": d.Student.NISN}
	} else {
		v = map[string]string{"D4": studentName, "D5": d.Student.NIS, "D6": d.Student.NISN, "D7": "", "D8": "", "D9": reportIdentityGender(d.Student.JenisKelamin), "D10": "", "D11": "", "D12": "", "D13": "", "D14": reportClassName(d.Class.Jenjang), "D15": "", "D16": "", "D17": "", "D18": "", "D19": "", "D20": "", "D21": "", "D22": "", "D23": "", "D24": ""}
		if d.Student.TanggalLahir != nil {
			v["D8"] = reportDate(d.Student.TanggalLahir.Format("2006-01-02"))
		}
		v["D27"] = strings.TrimSpace(d.Config.City)
		if date := reportDate(d.Config.Date); date != "" {
			if v["D27"] != "" {
				v["D27"] += ", "
			}
			v["D27"] += date
		}
		v["D33"] = d.Config.Principal
		for key, cell := range map[string]string{"birthPlace": "D7", "birthDate": "D8", "gender": "D9", "religion": "D10", "phone": "D11", "address": "D12", "admissionClass": "D14", "admissionStatus": "D15", "admissionYear": "D16", "father": "D18", "mother": "D19", "fatherJob": "D21", "motherJob": "D22", "guardian": "D23", "guardianJob": "D24"} {
			if value, ok := d.Details.Identity[key]; ok {
				switch key {
				case "birthDate":
					value = reportDate(value)
				case "father", "mother", "guardian":
					value = reportPrintName(value)
				case "birthPlace", "religion", "address", "fatherJob", "motherJob", "guardianJob", "admissionStatus":
					value = reportIdentityText(value)
				case "admissionClass":
					if grade, err := strconv.Atoi(value); err == nil && grade >= 1 && grade <= 12 {
						value = identityClassLabel(grade)
					}
				}
				v[cell] = value
			}
		}
	}
	return v
}
func reportRGB(color string) (int, int, int) {
	color = strings.TrimPrefix(color, "#")
	if len(color) == 8 {
		color = color[2:]
	}
	if len(color) != 6 {
		return 0, 0, 0
	}
	n, e := strconv.ParseUint(color, 16, 32)
	if e != nil {
		return 0, 0, 0
	}
	return int(n >> 16), int(n >> 8 & 255), int(n & 255)
}
func reportRenderTemplate(p *gofpdf.Fpdf, t reportTemplate, d ReportDocument, from, to, page int) {
	t = reportStyledTemplate(t)
	if t.Name == "CETAK IDENTITAS" {
		t.Rows = append([]float64(nil), t.Rows...)
		const mmToPoints = 72 / 25.4
		additionalHeight := 8 * mmToPoints
		if stampHeight := reportIdentityStampHeight(d.Config); stampHeight > 0 {
			// The signature starts 1 mm into row 29 and the name starts at row 33.
			spaceBeforeName := reportRowsHeight([]int{29, 30, 31, 32}, t.Rows)
			additionalHeight = max(additionalHeight, (1+stampHeight-identityStampNameOverlapMM-spaceBeforeName)*mmToPoints)
		}
		t.Rows[30] += additionalHeight
	}
	p.AddPage()
	xs := []float64{10}
	ys := []float64{16}
	total := 0.0
	for i, w := range t.Columns {
		if len(t.ColumnPoints) == len(t.Columns) {
			total += t.ColumnPoints[i] * 25.4 / 72
		} else {
			total += math.Floor(w*7+.5) * 25.4 / 96
		}
	}
	// Excel template is printed at 100%, not stretched to fit the paper.
	scale := 1.0
	xs[0] = 10 + (190-total)/2
	for i, w := range t.Columns {
		width := math.Floor(w*7+.5) * 25.4 / 96
		if len(t.ColumnPoints) == len(t.Columns) {
			width = t.ColumnPoints[i] * 25.4 / 72
		}
		xs = append(xs, xs[len(xs)-1]+width*scale)
	}
	for i := from; i <= to; i++ {
		ys = append(ys, ys[len(ys)-1]+t.Rows[i-1]*25.4/72*scale)
	}
	type rect struct{ c1, r1, c2, r2 int }
	merges := map[string]rect{}
	membership := map[string]rect{}
	skip := map[string]bool{}
	for _, m := range t.Merges {
		parts := strings.Split(m, ":")
		c1, r1, _ := excelize.CellNameToCoordinates(parts[0])
		c2, r2, _ := excelize.CellNameToCoordinates(parts[1])
		if r1 < from || r2 > to || c2 > len(t.Columns) {
			continue
		}
		merges[parts[0]] = rect{c1, r1, c2, r2}
		for r := r1; r <= r2; r++ {
			for c := c1; c <= c2; c++ {
				address, _ := excelize.CoordinatesToCellName(c, r)
				membership[address] = rect{c1, r1, c2, r2}
				if address != parts[0] {
					skip[address] = true
				}
			}
		}
	}
	values := reportValues(d, t.Name)
	if t.values != nil {
		values = t.values
	}
	content := map[string]string{}
	for _, cell := range t.Cells {
		content[cell.Address] = cell.Text
	}
	for address, value := range values {
		content[address] = value
	}
	// Draw artwork first, including the cover frame. The principal stamp in the
	// source is not automatically used as a signature on a newly issued report.
	for i, pic := range t.Pictures {
		if t.Name == "CETAK RAPOR" && pic.Cell == "J69" || t.Name == "CETAK IDENTITAS" && pic.Cell == "C26" {
			continue
		}
		col, row, e := excelize.CellNameToCoordinates(pic.Cell)
		if e != nil || row < from || row > to || col > len(t.Columns) {
			continue
		}
		width, height := pic.Width, pic.Height
		if width == 0 {
			cfg, _, e := image.DecodeConfig(bytes.NewReader(pic.Data))
			if e != nil {
				continue
			}
			width = float64(cfg.Width) * 25.4 / 96
			height = float64(cfg.Height) * 25.4 / 96
		}
		name := fmt.Sprintf("%s-%d", t.Name, i)
		kind := strings.ToUpper(strings.TrimPrefix(pic.Extension, "."))
		p.RegisterImageOptionsReader(name, gofpdf.ImageOptions{ImageType: kind}, bytes.NewReader(pic.Data))
		p.ImageOptions(name, xs[col-1]+pic.X*scale, ys[row-from]+pic.Y*scale, width*scale, height*scale, false, gofpdf.ImageOptions{ImageType: kind}, 0, "")
	}
	if t.Name == "CETAK RAPOR" && from == 1 && !t.continuation {
		y := ys[6] + 1.8*scale
		p.SetLineWidth(.6)
		p.Line(xs[0], y, xs[len(xs)-1], y)
		p.SetLineWidth(.25)
		p.Line(xs[0], y+1.2, xs[len(xs)-1], y+1.2)
	}
	// Paint every background before any border. A white spacer cell next to
	// the attendance box otherwise paints over the preceding cell's edge.
	for _, cell := range t.Cells {
		col, row, e := excelize.CellNameToCoordinates(cell.Address)
		if e != nil || row < from || row > to || col > len(t.Columns) || cell.Style == nil {
			continue
		}
		x, y := xs[col-1], ys[row-from]
		w, h := xs[col]-x, ys[row-from+1]-y
		style := cell.Style
		if style.Fill.Pattern == 1 && len(style.Fill.Color) > 0 {
			r, g, b := reportRGB(style.Fill.Color[0])
			p.SetFillColor(r, g, b)
			p.Rect(x, y, w, h, "F")
		}
	}
	// Borders belong to individual cells, including the merged perimeter.
	for _, cell := range t.Cells {
		col, row, e := excelize.CellNameToCoordinates(cell.Address)
		if e != nil || row < from || row > to || col > len(t.Columns) || cell.Style == nil {
			continue
		}
		x, y := xs[col-1], ys[row-from]
		w, h := xs[col]-x, ys[row-from+1]-y
		style := cell.Style
		p.SetDrawColor(105, 105, 105)
		p.SetLineWidth(.13)
		for _, border := range style.Border {
			if border.Style == 0 {
				continue
			}
			if m, ok := membership[cell.Address]; ok {
				if border.Type == "left" && col != m.c1 || border.Type == "right" && col != m.c2 || border.Type == "top" && row != m.r1 || border.Type == "bottom" && row != m.r2 {
					continue
				}
			}
			switch border.Type {
			case "left":
				p.Line(x, y, x, y+h)
			case "right":
				p.Line(x+w, y, x+w, y+h)
			case "top":
				p.Line(x, y, x+w, y)
			case "bottom":
				p.Line(x, y+h, x+w, y+h)
			}
		}
	}
	for _, cell := range t.Cells {
		col, row, e := excelize.CellNameToCoordinates(cell.Address)
		if e != nil || row < from || row > to || col > len(t.Columns) || skip[cell.Address] {
			continue
		}
		c2, r2 := col, row
		if m, ok := merges[cell.Address]; ok {
			c2 = m.c2
			r2 = m.r2
		}
		x, y := xs[col-1], ys[row-from]
		w, h := xs[c2]-x, ys[r2-from+1]-y
		style := cell.Style
		if style == nil {
			continue
		}
		padding := reportCellPadding(cell)
		text := cell.Text
		if value, ok := values[cell.Address]; ok {
			text = value
		}
		if text == "" {
			continue
		}
		fontSize := 11.0
		fontStyle := ""
		if style.Font != nil {
			if style.Font.Size > 0 {
				fontSize = style.Font.Size
			}
			if style.Font.Bold {
				fontStyle += "B"
			}
			if style.Font.Italic {
				fontStyle += "I"
			}
			r, g, b := reportRGB(style.Font.Color)
			p.SetTextColor(r, g, b)
		} else {
			p.SetTextColor(0, 0, 0)
		}
		family := "Arial"
		if style.Font != nil {
			if style.Font.Family == "Times New Roman" {
				family = "Times"
			}
			if style.Font.Family == "Arial Narrow" {
				family = "Narrow"
			}
		}
		p.SetFont(family, fontStyle, fontSize*scale)
		coverIDRow := t.Name == "CETAK COVER" && (cell.Address == "B30" || cell.Address == "E30" || cell.Address == "F30")
		guardianJobLabel := t.Name == "CETAK IDENTITAS" && cell.Address == "B24"
		if coverIDRow || guardianJobLabel {
			availableWidth := w - 2*padding
			if textWidth := p.GetStringWidth(text); textWidth > availableWidth {
				fontSize *= availableWidth / textWidth
				p.SetFont(family, fontStyle, fontSize*scale)
			}
		}
		if coverIDRow {
			// Center the visible capitals and digits, whose height is about 72% of Arial's em.
			baseline := y + h/2 + .36*fontSize*25.4/72*scale
			p.Text(x+(w-p.GetStringWidth(text))/2, baseline, text)
			continue
		}
		lineHeight := fontSize * 25.4 / 72 * 1.29 * scale
		align := "L"
		vertical := "bottom"
		wrap := false
		if style.Alignment != nil {
			switch style.Alignment.Horizontal {
			case "center":
				align = "C"
			case "right":
				align = "R"
			}
			vertical = style.Alignment.Vertical
			wrap = style.Alignment.WrapText
		}
		if t.Name == "CETAK IDENTITAS" && col == 4 && (row >= 4 && row <= 24 || row == 27 || row == 33) {
			availableWidth := w - 2*padding
			if wrap {
				for float64(len(p.SplitText(text, availableWidth)))*lineHeight > h-2*padding && fontSize > 6 {
					fontSize -= 0.5
					p.SetFont(family, fontStyle, fontSize*scale)
					lineHeight = fontSize * 25.4 / 72 * 1.29 * scale
				}
			} else if textWidth := p.GetStringWidth(text); textWidth > availableWidth {
				fontSize *= availableWidth / textWidth
				p.SetFont(family, fontStyle, fontSize*scale)
				lineHeight = fontSize * 25.4 / 72 * 1.29 * scale
			}
		}
		lines := []string{text}
		if !wrap && align == "L" {
			if _, merged := merges[cell.Address]; !merged {
				for next := col + 1; next <= len(t.Columns); next++ {
					address, _ := excelize.CoordinatesToCellName(next, row)
					if content[address] != "" {
						break
					}
					w = xs[next] - x
				}
			}
		}
		if wrap {
			lines = p.SplitText(text, w-2*padding)
		}
		if cell.role == "description" && len(lines) == 1 {
			vertical = "center"
		}
		textHeight := float64(len(lines)) * lineHeight
		ty := y + padding
		if vertical == "center" {
			ty = y + (h-textHeight)/2
		}
		if vertical == "bottom" || vertical == "" {
			ty = y + h - textHeight - padding
		}
		if ty < y+padding {
			ty = y + padding
		}
		p.ClipRect(x, y, w, h, false)
		p.SetXY(x+padding, ty)
		if _, overridden := values[cell.Address]; !overridden && len(cell.Runs) > 1 && !wrap {
			width := 0.0
			for _, run := range cell.Runs {
				runStyle := fontStyle
				size := fontSize
				if run.Font != nil {
					runStyle = ""
					if run.Font.Bold {
						runStyle += "B"
					}
					if run.Font.Italic {
						runStyle += "I"
					}
					if run.Font.Underline != "" {
						runStyle += "U"
					}
					if run.Font.Size > 0 {
						size = run.Font.Size
					}
				}
				p.SetFont(family, runStyle, size)
				width += p.GetStringWidth(run.Text)
			}
			left := x + padding
			if align == "C" {
				left = x + (w-width)/2
			}
			if align == "R" {
				left = x + w - width - padding
			}
			p.SetXY(left, ty)
			for _, run := range cell.Runs {
				runStyle := fontStyle
				size := fontSize
				if run.Font != nil {
					runStyle = ""
					if run.Font.Bold {
						runStyle += "B"
					}
					if run.Font.Italic {
						runStyle += "I"
					}
					if run.Font.Underline != "" {
						runStyle += "U"
					}
					if run.Font.Size > 0 {
						size = run.Font.Size
					}
				}
				p.SetFont(family, runStyle, size)
				p.CellFormat(p.GetStringWidth(run.Text), lineHeight, run.Text, "", 0, "L", false, 0, "")
			}
			p.ClipEnd()
			continue
		}
		if wrap {
			// Pass the original paragraph: inserting hard newlines after each
			// measured line would prevent MultiCell from justifying it.
			if cell.role == "description" && style.Alignment.Horizontal == "justify" && len(lines) > 1 {
				align = "J"
			}
			p.MultiCell(w-2*padding, lineHeight, text, "", align, false)
		} else {
			p.CellFormat(w-2*padding, lineHeight, text, "", 0, align, false, 0, "")
		}
		p.ClipEnd()
	}
	if t.Name == "CETAK IDENTITAS" && from == 1 && len(ys) > 32 {
		p.SetDrawColor(0, 0, 0)
		p.SetLineWidth(.2)
		x, y := xs[1]+388469.0/36000, ys[27]+104588.0/36000
		p.Rect(x, y, 30, 40, "")
		p.SetFont("Arial", "", 9)
		p.SetTextColor(0, 0, 0)
		p.SetXY(x, y+13)
		p.MultiCell(30, 5, "Pas Foto\n\n3 x 4", "", "C", false)
		reportDrawIdentitySignature(p, d.Config, xs[3], ys[28]+1, ys[32]-1)
	}
	if t.Name == "CETAK RAPOR" {
		if t.signatureRow >= from && t.signatureRow <= to {
			reportDrawSignatures(p, d, ys[t.signatureRow-from], xs[0], xs[len(xs)-1])
		}
		semester := "Satu"
		if d.Scope.Semester == "Genap" {
			semester = "Dua"
		}
		p.SetFont("Times", "", 8)
		p.SetTextColor(0, 0, 0)
		p.SetXY(10, 285)
		p.CellFormat(165, 4, fmt.Sprintf("%s (%s / %s) | Rapor Semester %s | Kelas %s | Tahun Ajaran %s | PKBM Tunas Ilmu", reportPrintName(d.Student.Nama), d.Student.NIS, d.Student.NISN, semester, reportRoman(d.Class.Jenjang), d.Class.TahunAjaran.NamaTahunAjaran), "", 0, "L", false, 0, "")
		p.SetXY(175, 285)
		p.CellFormat(25, 4, fmt.Sprintf("Halaman | %d", page), "", 0, "R", false, 0, "")
	}
}
func reportSubjectsForPDF(subjects []ReportSubject, order []ReportSubjectConfig) []ReportSubject {
	if len(order) == 0 {
		return subjects
	}
	ranks := make(map[string]int, len(order))
	for i, subject := range order {
		if subject.MapelID != "" {
			ranks[subject.MapelID] = i + 1
		}
	}
	rows := append([]ReportSubject(nil), subjects...)
	matched := false
	for i, row := range rows {
		if rank := ranks[row.MapelID]; rank > 0 {
			matched = true
			if group := order[rank-1].Group; group == "umum" || group == "pemberdayaan" {
				rows[i].Group = group
			}
		}
	}
	if !matched {
		return subjects
	}
	sort.SliceStable(rows, func(i, j int) bool {
		iEmpower, jEmpower := rows[i].Group == "pemberdayaan", rows[j].Group == "pemberdayaan"
		if iEmpower != jEmpower {
			return !iEmpower
		}
		iRank, jRank := ranks[rows[i].MapelID], ranks[rows[j].MapelID]
		return iRank > 0 && (jRank == 0 || iRank < jRank)
	})
	number := 0
	for i := range rows {
		if strings.TrimSpace(rows[i].Name) != "" {
			number++
			rows[i].Number = number
		}
	}
	return rows
}

func reportSendPDF(c *fiber.Ctx, docs []ReportDocument, kind, identityDate string, subjectOrder []ReportSubjectConfig) error {
	p := reportPDF()
	var templates []reportTemplate
	if err := json.Unmarshal(reportLayout, &templates); err != nil {
		return err
	}
	for _, d := range docs {
		if kind == "cover" || kind == "lengkap" {
			reportRenderTemplate(p, templates[1], d, 1, 45, 0)
		}
		if kind == "identitas" || kind == "lengkap" {
			identity := d
			identity.Config.Date = identityDate
			reportRenderTemplate(p, templates[2], identity, 1, 34, 0)
		}
		if kind == "rapor" || kind == "lengkap" {
			general, empower := []ReportSubject{}, []ReportSubject{}
			for i, m := range reportSubjectsForPDF(d.Subjects, subjectOrder) {
				if strings.TrimSpace(m.Name) == "" {
					continue
				}
				if m.Number == 0 {
					m.Number = i + 1
				}
				if m.Group == "pemberdayaan" {
					empower = append(empower, m)
				} else {
					general = append(general, m)
				}
			}
			for i, page := range reportDraftPages(p, templates[0], d, general, empower) {
				reportRenderTemplate(p, page, d, 1, len(page.Rows), i+1)
			}
		}
	}
	if p.Error() != nil {
		return p.Error()
	}
	c.Set("Content-Type", "application/pdf")
	c.Set("Cache-Control", "no-store")
	c.Set("Content-Disposition", "inline; filename=rapor-"+kind+".pdf")
	return p.Output(c.Response().BodyWriter())
}
func (s *Server) reportPrint(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, false)
	if err != nil {
		return err
	}
	if err = s.scopeKelas(c, k.ID); err != nil {
		return err
	}
	kind := c.Query("kind", "rapor")
	if kind == "label-map" {
		if err := s.canManageKelas(c, k.ID); err != nil {
			return err
		}
		if c.Query("studentId") != "" || c.Query("version") != "" {
			return fiber.NewError(400, "Label map dicetak untuk satu kelas")
		}
		roster, err := s.reportRoster(s.db, k)
		if err != nil {
			return err
		}
		if len(roster) == 0 {
			return fiber.NewError(404, "Tidak ada siswa untuk dicetak")
		}
		p := reportFolderLabels(roster)
		c.Set("Content-Type", "application/pdf")
		c.Set("Cache-Control", "no-store")
		c.Attachment("rapor-label-map.pdf")
		return p.Output(c.Response().BodyWriter())
	}
	if kind != "rapor" && kind != "cover" && kind != "identitas" && kind != "lengkap" {
		return fiber.ErrBadRequest
	}
	var subjectOrder []ReportSubjectConfig
	if kind == "rapor" || kind == "lengkap" {
		subjectOrder, err = s.reportPrintSubjectOrder(p)
		if err != nil {
			return err
		}
	}
	identityDate := ""
	if kind == "identitas" || kind == "lengkap" {
		identityDate, err = s.reportIdentityDate()
		if err != nil {
			return err
		}
		c.Set("Cache-Control", "no-store")
	}
	if version := c.QueryInt("version"); version > 0 {
		if c.Query("studentId") == "" {
			return fiber.NewError(400, "Pilih siswa untuk melihat versi rapor")
		}
		var rec ReportRecord
		if err = s.db.Where("period_id = ? AND student_id = ?", p.ID, c.Query("studentId")).First(&rec).Error; err != nil {
			return fiber.ErrNotFound
		}
		var revision ReportRevision
		if err = s.db.Where("record_id = ? AND version = ?", rec.ID, version).First(&revision).Error; err != nil {
			return fiber.ErrNotFound
		}
		var d ReportDocument
		if err = json.Unmarshal([]byte(revision.Snapshot), &d); err != nil {
			return err
		}
		return reportSendPDF(c, []ReportDocument{d}, kind, identityDate, subjectOrder)
	}
	studentID := c.Query("studentId")
	docs, readiness, err := s.reportPrintDocuments(k, p, studentID, kind)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		return fiber.NewError(404, "Tidak ada siswa untuk dicetak")
	}
	// Admins and the class's homeroom teacher can print standalone pages before grades are complete.
	if studentID == "" && (kind == "cover" || kind == "identitas") && s.canManageKelas(c, k.ID) == nil {
		return reportSendPDF(c, docs, kind, identityDate, nil)
	}
	for _, student := range readiness {
		if len(student.Issues) > 0 {
			c.Set("Cache-Control", "no-store")
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "Rapor belum lengkap. Periksa ceklis kelengkapan sebelum mengunduh.", "students": readiness})
		}
	}
	return reportSendPDF(c, docs, kind, identityDate, subjectOrder)
}

type reportPrintCheck struct {
	StudentID string   `json:"studentId"`
	Name      string   `json:"name"`
	Issues    []string `json:"issues"`
}

func (s *Server) reportPrintDocuments(k Kelas, p ReportPeriod, studentID, kind string) ([]ReportDocument, []reportPrintCheck, error) {
	roster, err := s.reportRoster(s.db, k)
	if err != nil {
		return nil, nil, err
	}
	docs := make([]ReportDocument, 0, len(roster))
	checks := make([]reportPrintCheck, 0, len(roster))
	for _, student := range roster {
		if studentID != "" && student.ID != studentID {
			continue
		}
		doc, rec, err := s.buildReportForStudent(s.db, k, p, student)
		if err != nil {
			return nil, nil, err
		}
		// Current identity sheets follow the editable A4 form. Explicit historical
		// versions bypass this path, and the stored report remains unchanged.
		if (kind == "identitas" || kind == "lengkap") && (rec.Status == "final" || rec.Status == "published") && rec.Snapshot != "" {
			doc.Details.Identity, _, err = loadStudentReportIdentity(s.db, student, doc.Details.Identity)
			if err != nil {
				return nil, nil, err
			}
		}
		docs = append(docs, doc)
		checks = append(checks, reportPrintCheck{StudentID: student.ID, Name: student.Nama, Issues: doc.Issues})
	}
	return docs, checks, nil
}

func (s *Server) reportPrintReadiness(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, false)
	if err != nil {
		return err
	}
	if err = s.scopeKelas(c, k.ID); err != nil {
		return err
	}
	_, checks, err := s.reportPrintDocuments(k, p, "", "rapor")
	if err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(checks)
}
func (s *Server) reportLedger(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, false)
	if err != nil {
		return err
	}
	if err = s.scopeKelas(c, k.ID); err != nil {
		return err
	}
	roster, err := s.reportRoster(s.db, k)
	if err != nil {
		return err
	}
	type ledgerRow struct {
		Student  PesertaDidik    `json:"student"`
		Subjects []ReportSubject `json:"subjects"`
		Total    *float64        `json:"total"`
		Rank     *int            `json:"rank"`
	}
	rows := []ledgerRow{}
	for _, pd := range roster {
		d, _, e := s.buildReport(s.db, k, p, pd.ID)
		if e != nil {
			return e
		}
		row := ledgerRow{Student: pd, Subjects: d.Subjects}
		total := 0.0
		complete := len(d.Subjects) > 0
		for _, m := range d.Subjects {
			if m.Score == nil || !m.Complete {
				complete = false
			} else {
				total += *m.Score
			}
		}
		if complete {
			row.Total = &total
		}
		rows = append(rows, row)
	}
	allComplete := len(rows) > 0
	for _, r := range rows {
		if r.Total == nil {
			allComplete = false
		}
	}
	if allComplete {
		for i := range rows {
			rank := 1
			for _, r := range rows {
				if *r.Total > *rows[i].Total {
					rank++
				}
			}
			rows[i].Rank = &rank
		}
	}
	if c.Query("format") == "xlsx" {
		f := excelize.NewFile()
		defer f.Close()
		sheet := "Sheet1"
		headers := []interface{}{"No", "Nama", "NIS", "NISN"}
		cfg, e := s.reportConfig(s.db, k, p)
		if e != nil {
			return e
		}
		for _, m := range cfg.Subjects {
			headers = append(headers, m.Name)
		}
		headers = append(headers, "Jumlah", "Peringkat")
		if e = f.SetSheetRow(sheet, "A1", &headers); e != nil {
			return e
		}
		for i, r := range rows {
			values := []interface{}{i + 1, r.Student.Nama, r.Student.NIS, r.Student.NISN}
			for _, m := range r.Subjects {
				if m.Score == nil {
					values = append(values, "")
				} else {
					values = append(values, *m.Score)
				}
			}
			total, rank := interface{}(""), interface{}("")
			if r.Total != nil {
				total = *r.Total
			}
			if r.Rank != nil {
				rank = *r.Rank
			}
			values = append(values, total, rank)
			cell, _ := excelize.CoordinatesToCellName(1, i+2)
			if e = f.SetSheetRow(sheet, cell, &values); e != nil {
				return e
			}
		}
		f.SetColWidth(sheet, "B", "B", 28)
		f.SetColWidth(sheet, "C", "D", 16)
		f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2"})
		c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		c.Attachment("leger.xlsx")
		return f.Write(c.Response().BodyWriter())
	}
	if c.Query("format") == "pdf" {
		pdf := reportPDF()
		pdf.AddPageFormat("L", gofpdf.SizeType{Wd: 297, Ht: 210})
		pdf.SetFont("Report", "B", 12)
		pdf.CellFormat(277, 8, "LEGER NILAI - "+k.TahunAjaran.NamaTahunAjaran+" / "+p.Semester, "", 1, "C", false, 0, "")
		pdf.SetFont("Report", "", 8)
		for _, r := range rows {
			if pdf.GetY() > 185 {
				pdf.AddPageFormat("L", gofpdf.SizeType{Wd: 297, Ht: 210})
			}
			text := r.Student.Nama + " | "
			for _, m := range r.Subjects {
				score := "-"
				if m.Score != nil {
					score = fmt.Sprintf("%.0f", *m.Score)
				}
				text += m.Name + ": " + score + "; "
			}
			if r.Total != nil {
				text += fmt.Sprintf("Jumlah %.0f", *r.Total)
			}
			if r.Rank != nil {
				text += fmt.Sprintf(" | Peringkat %d", *r.Rank)
			}
			pdf.MultiCell(277, 4, text, "1", "L", false)
		}
		c.Set("Content-Type", "application/pdf")
		return pdf.Output(c.Response().BodyWriter())
	}
	return c.JSON(rows)
}
