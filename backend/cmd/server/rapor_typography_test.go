package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestReportPrintNames(t *testing.T) {
	raw := "M. MA'RUF NUR-FAUZAN McDonald"
	d := ReportDocument{
		Student: PesertaDidik{Nama: raw},
		Scope:   ReportScope{Semester: "Genap"},
		Details: ReportDetails{
			Promotion: "tinggal",
			Identity:  map[string]string{"father": "AHMAD FAUZAN", "mother": "siti maryam", "guardian": "NUR AISYAH"},
		},
	}
	const formatted = "M. Ma'ruf Nur-Fauzan McDonald"
	if got := reportValues(d, "CETAK COVER")["B26"]; got != strings.ToUpper(raw) {
		t.Errorf("cover name = %q", got)
	}
	identity := reportValues(d, "CETAK IDENTITAS")
	if identity["D4"] != formatted || identity["D18"] != "Ahmad Fauzan" || identity["D19"] != "Siti Maryam" {
		t.Errorf("unexpected identity names: student %q, father %q, mother %q", identity["D4"], identity["D18"], identity["D19"])
	}
	if identity["D23"] != "Nur Aisyah" {
		t.Errorf("guardian name = %q, want %q", identity["D23"], "Nur Aisyah")
	}
	if d.Details.Identity["father"] != "AHMAD FAUZAN" || d.Details.Identity["mother"] != "siti maryam" || d.Details.Identity["guardian"] != "NUR AISYAH" {
		t.Error("printing modified the original identity data")
	}
	values := reportValues(d, "CETAK RAPOR")
	if values["F11"] != formatted || !strings.Contains(values["A52"], formatted) {
		t.Errorf("report name = %q, decision = %q", values["F11"], values["A52"])
	}
	if got := reportPrintName("élodie Ahmad Fauzan"); got != "Élodie Ahmad Fauzan" {
		t.Errorf("mixed input name = %q", got)
	}
}

func TestReportTypographyAndContinuation(t *testing.T) {
	var templates []reportTemplate
	if err := json.Unmarshal(reportLayout, &templates); err != nil {
		t.Fatal(err)
	}
	base := templates[0]
	styled := reportStyledTemplate(base)
	found := false
	for _, cell := range styled.Cells {
		if cell.Address == "N17" && (len(cell.Style.Fill.Color) == 0 || cell.Style.Fill.Color[0] != "F1F3F5") {
			t.Fatal("table header should be light gray")
		}
		if cell.Address == "N19" {
			found = true
			if cell.Style.Font.Family != "Arial" || cell.Style.Font.Size != 11 || cell.Style.Alignment.Horizontal != "justify" || reportCellPadding(cell) != 2 {
				t.Fatal("description typography is inconsistent")
			}
		}
	}
	if !found {
		t.Fatal("missing description")
	}
	for _, cell := range base.Cells {
		if cell.Address == "N19" && cell.Style.Font.Family != "Arial Narrow" {
			t.Fatal("shared source template changed")
		}
	}
	values := reportValues(ReportDocument{}, base.Name)
	grown := reportGrowDescriptions(reportPDF(), styled, values)
	if grown.Rows[48]*25.4/72 > 25 {
		t.Fatal("attendance label wrapped into individual letters")
	}
	rows := []int{61, 62, 63, 64, 65, 66, 67, 68, 69, 70}
	f := reportPageFragment(styled, rows, values, grown.Rows, true)
	if len(f.Pictures) != 0 {
		t.Fatal("workbook signature picture leaked into continuation")
	}
}

func TestReportDescriptionAlignmentByLineCount(t *testing.T) {
	var templates []reportTemplate
	if err := json.Unmarshal(reportLayout, &templates); err != nil {
		t.Fatal(err)
	}
	base := reportStyledTemplate(templates[0])
	wordSpacing := regexp.MustCompile(`(?m)^(?:[1-9]\d*\.\d+|0\.\d*[1-9]\d*) Tw$`)
	textPosition := regexp.MustCompile(`BT (?:0 Tw )?[\d.]+ ([\d.]+) Td`)
	for _, tc := range []struct {
		name, text string
		lines      int
	}{
		{"single line", "Mampu membaca dengan lancar.", 1},
		{"two wrapped lines", "Mampu membaca teks dengan lancar dan menjelaskan isi bacaan secara runtut.", 2},
		{"long paragraph", strings.Repeat("Mampu membaca teks dengan lancar dan menjelaskan isi bacaan secara runtut. ", 2), 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := reportPDF()
			p.SetCompression(false)
			if lines, _ := reportDescriptionLines(p, base, tc.text); len(lines) != tc.lines {
				t.Fatalf("fixture uses %d lines, want %d", len(lines), tc.lines)
			}
			values := map[string]string{"C19": "Bahasa Indonesia", "N19": tc.text}
			template := reportMergeSingleDescriptions(base, values)
			page := reportPageFragment(template, []int{19, 20}, values, template.Rows, true)
			page.Cells = slices.DeleteFunc(page.Cells, func(cell reportTemplateCell) bool { return cell.Address != "N1" })
			reportRenderTemplate(p, page, ReportDocument{}, 1, 2, 1)
			var out bytes.Buffer
			if err := p.Output(&out); err != nil {
				t.Fatal(err)
			}
			if wordSpacing.Match(out.Bytes()) != (tc.lines > 1) {
				t.Fatal("PDF applied unexpected word spacing")
			}
			position := textPosition.FindSubmatch(out.Bytes())
			if len(position) != 2 {
				t.Fatal("missing PDF text position")
			}
			baseline, err := strconv.ParseFloat(string(position[1]), 64)
			if err != nil {
				t.Fatal(err)
			}
			// In PDF coordinates a larger ordinate is closer to the page top.
			if tc.lines == 1 && baseline >= 760 || tc.lines > 1 && baseline <= 775 {
				t.Fatalf("unexpected vertical placement at %.2f points", baseline)
			}
		})
	}
}
