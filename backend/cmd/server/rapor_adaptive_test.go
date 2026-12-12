package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestReportSingleDescriptionCells(t *testing.T) {
	var templates []reportTemplate
	if err := json.Unmarshal(reportLayout, &templates); err != nil {
		t.Fatal(err)
	}
	base := reportStyledTemplate(templates[0])
	values := map[string]string{
		"C19": "Bahasa Indonesia", "N19": "Mampu membaca.",
		"C21": "Matematika", "N21": "Mampu menjumlahkan.", "N22": "Berlatih mengukur.",
		"C26": "Pendidikan Pancasila", "N26": "Mampu bekerja sama.",
		"C38": "Pemberdayaan", "N38": "Mampu menjaga kebersihan.", "N39": "  ",
	}
	merged := reportMergeSingleDescriptions(base, values)
	for _, merge := range []string{"N19:AD20", "N21:AD21", "N22:AD22", "N23:AD23", "N24:AD24", "N26:AD27", "N38:AD39"} {
		if !slices.Contains(merged.Merges, merge) {
			t.Errorf("missing %s", merge)
		}
	}
	for _, merge := range []string{"N19:AD19", "N20:AD20", "N26:AD26", "N27:AD27", "N38:AD38", "N39:AD39"} {
		if slices.Contains(merged.Merges, merge) || !slices.Contains(base.Merges, merge) {
			t.Errorf("split cell %s remained or base template changed", merge)
		}
	}
	positions := map[string]string{"N19": "top", "N21": "top", "N22": "top", "N26": "top", "N38": "top"}
	for _, cell := range merged.Cells {
		if vertical, ok := positions[cell.Address]; ok {
			alignment := cell.Style.Alignment
			if alignment.Vertical != vertical || alignment.Horizontal != "justify" {
				t.Errorf("%s has unexpected alignment: %+v", cell.Address, alignment)
			}
		}
	}
	grown := reportGrowDescriptions(reportPDF(), merged, values)
	standard := reportGrowDescriptions(reportPDF(), base, values)
	if !reflect.DeepEqual(grown.Rows, standard.Rows) {
		t.Fatal("merging a description changed the standard table height")
	}
	fragment := reportPageFragment(grown, []int{25, 26, 27}, values, grown.Rows, true)
	if !slices.Contains(fragment.Merges, "N2:AD3") || fragment.values["N2"] != values["N26"] || fragment.Rows[2] != base.Rows[26] {
		t.Fatal("single description did not survive page layout")
	}
	values["N19"] = strings.Repeat("Mampu membaca.\n", 5) + "Mampu menulis."
	grown = reportGrowDescriptions(reportPDF(), merged, values)
	if !reflect.DeepEqual(grown.Rows, standard.Rows) {
		t.Fatal("description that fits in both rows increased the table height")
	}
}

func TestReportAdaptiveRows(t *testing.T) {
	var templates []reportTemplate
	if err := json.Unmarshal(reportLayout, &templates); err != nil {
		t.Fatal(err)
	}
	base := templates[0]
	p := reportPDF()
	short := map[string]string{"N19": "Ananda mampu membaca dengan lancar."}
	if got := reportGrowDescriptions(p, base, short); !reflect.DeepEqual(got.Rows, base.Rows) {
		t.Fatal("standard dimensions changed")
	}
	long := strings.Repeat("Ananda mampu membaca serta memahami teks dan menjelaskan hasil belajar secara mandiri. ", 18)
	got := reportGrowDescriptions(p, base, map[string]string{"N19": long})
	for i, h := range base.Rows {
		if i == 18 {
			if got.Rows[i] <= h {
				t.Fatal("overflow did not grow")
			}
		} else if got.Rows[i] != h {
			t.Fatalf("unrelated row %d changed", i+1)
		}
	}
	if !reflect.DeepEqual(base.Rows, templates[0].Rows) {
		t.Fatal("shared template mutated")
	}
	for _, scenario := range []struct {
		name, a, b string
		extra      bool
	}{
		{"standard", "Mampu membaca.", "Berlatih menulis.", false},
		{"expanded", strings.Repeat("Ananda memahami bacaan dengan baik. ", 6), "Terus berlatih.", false},
		{"multipage", long + " AKHIRCAPAIAN", long + " AKHIRPENGUATAN", true},
		{"strength-only", long + " AKHIRCAPAIAN", "", true},
		{"growth-only", "", long + " AKHIRPENGUATAN", true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			d := ReportDocument{Student: PesertaDidik{Nama: "Siswa Contoh", NIS: "001", NISN: "1234567890"}, Class: Kelas{Jenjang: 1, TahunAjaran: TahunAjaran{NamaTahunAjaran: "2025/2026"}}, Scope: ReportScope{Semester: "Genap"}, Config: ReportConfig{Program: "PAKET A", Phase: "A"}}
			score := 85.0
			for i := 0; i < 10; i++ {
				d.Subjects = append(d.Subjects, ReportSubject{ReportSubjectConfig: ReportSubjectConfig{Name: "Bahasa Indonesia"}, Score: &score, Strength: "Mampu membaca.", Growth: "Terus belajar."})
			}
			d.Subjects[0].Strength = scenario.a
			d.Subjects[0].Growth = scenario.b
			pdf := reportPDF()
			n := reportRenderAdaptive(pdf, base, d, 1, 24, 1)
			if scenario.extra && n < 2 {
				t.Fatal("expected continuation pages")
			}
			if !scenario.extra && n != 1 {
				t.Fatalf("unexpected page count %d", n)
			}
			if scenario.extra {
				for _, section := range []struct{ from, to, index int }{{25, 35, 3}, {36, 70, 8}} {
					other := d
					other.Subjects = append([]ReportSubject(nil), d.Subjects...)
					other.Subjects[section.index].Strength = scenario.a
					other.Subjects[section.index].Growth = scenario.b
					extra := reportPDF()
					if reportRenderAdaptive(extra, base, other, section.from, section.to, 1) < 2 {
						t.Fatal("later section did not paginate")
					}
					var data bytes.Buffer
					if err := extra.Output(&data); err != nil {
						t.Fatal(err)
					}
				}
			}
			var out bytes.Buffer
			if err := pdf.Output(&out); err != nil {
				t.Fatal(err)
			}
			if directory := os.Getenv("RAPOR_QA_OUTPUT"); directory != "" {
				if err := os.MkdirAll(directory, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(directory, "adaptive-"+scenario.name+".pdf"), out.Bytes(), 0644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestReportCompactSubjectRowsAndContinuation(t *testing.T) {
	var templates []reportTemplate
	if err := json.Unmarshal(reportLayout, &templates); err != nil {
		t.Fatal(err)
	}
	base := reportStyledTemplate(templates[0])
	p := reportPDF()
	short := map[string]string{"C19": "Matematika", "N19": "Mampu menjumlahkan bilangan."}
	compact := reportFitSubjectRows(p, base, 19, short)
	if compact.Rows[18]+compact.Rows[19] >= (base.Rows[18]+base.Rows[19])/2 || !slices.Contains(compact.Merges, "N19:AD20") {
		t.Fatal("a short single description did not compact into one cell")
	}
	paired := reportFitSubjectRows(p, base, 38, map[string]string{"C38": "Keterampilan", "N38": "Mampu membuat anyaman.", "N39": "Perlu berlatih mengukur."})
	if !slices.Contains(paired.Merges, "N38:AD38") || !slices.Contains(paired.Merges, "N39:AD39") {
		t.Fatal("paired descriptions lost their dividing line")
	}
	strength := strings.Repeat("Mampu membaca teks dan merangkum hasil pengamatan secara mandiri. ", 35) + "AKHIR CAPAIAN"
	growth := strings.Repeat("Perlu berlatih menjelaskan hasilnya dengan kalimat yang runtut. ", 30) + "AKHIR PENGUATAN"
	values := map[string]string{"A19": "1", "C19": "Bahasa Indonesia", "K19": "85", "N19": strength, "N20": growth}
	fragments := reportSplitSubject(p, base, 19, []int{18, 19, 20}, values, 65, 245)
	var displayed []string
	for i, fragment := range fragments {
		room := 245.0
		if i == 0 {
			room = 65
		}
		height := reportRowsHeight(fragment.block.rows, fragment.template.Rows)
		if height > room || (i < len(fragments)-1 && room-height > 12) {
			t.Fatalf("unexpected space on part %d: used %.1f out of %.1f mm", i+1, height, room)
		}
		displayed = append(displayed, fragment.block.values["N19"], fragment.block.values["N20"])
	}
	if len(fragments) < 2 || !slices.Equal(strings.Fields(strings.Join(displayed, " ")), strings.Fields(strength+" "+growth)) {
		t.Fatal("description content or order changed when splitting pages")
	}
}

func TestReportDraftPacksSubjectsAcrossFormerPageBreak(t *testing.T) {
	var templates []reportTemplate
	if err := json.Unmarshal(reportLayout, &templates); err != nil {
		t.Fatal(err)
	}
	base := templates[0]
	d := ReportDocument{
		Student: PesertaDidik{Nama: "Siswa Contoh", NIS: "001"},
		Class:   Kelas{Jenjang: 1, TahunAjaran: TahunAjaran{NamaTahunAjaran: "2026/2027"}},
		Scope:   ReportScope{Semester: "Ganjil"}, Config: ReportConfig{Program: "PAKET A", Phase: "A"},
	}
	score := 81.0
	general := []ReportSubject{}
	for _, name := range []string{"Bahasa Indonesia", "Matematika", "Seni dan Budaya", "Pendidikan Jasmani", "Ilmu Pengetahuan Alam", "Bahasa Arab", "Bahasa Inggris", "Pendidikan Pancasila", "Muatan Lokal"} {
		general = append(general, ReportSubject{ReportSubjectConfig: ReportSubjectConfig{Name: name}, Number: len(general) + 1, Score: &score, Strength: "Mampu menjelaskan contoh yang dipelajari.", Growth: "Perlu berlatih menerapkannya."})
	}
	general[0].Strength = strings.Repeat("Ananda memahami isi bacaan dan merangkum informasi penting. ", 16) + " AKHIR CAPAIAN"
	empower := []ReportSubject{{ReportSubjectConfig: ReportSubjectConfig{Name: "Keterampilan", Group: "pemberdayaan"}, Number: 10, Score: &score, Strength: "Mampu membuat anyaman.", Growth: ""}}
	d.Subjects = append(slices.Clone(general), empower...)
	d.Details.Extras = []ReportExtra{{Name: "Pramuka", Description: "Aktif mengikuti kegiatan."}}

	pdf := reportPDF()
	pages := reportDraftPages(pdf, base, d, general, empower)
	locations := map[string]int{}
	tailFound := false
	signatures := 0
	extrasSeparated := false
	for i, page := range pages {
		if !reflect.DeepEqual(page.Columns, base.Columns) || !reflect.DeepEqual(page.ColumnPoints, base.ColumnPoints) {
			t.Fatal("draft changed the column geometry")
		}
		points := 0.0
		for _, height := range page.Rows {
			points += height
		}
		if len(page.Rows) == 0 || points*25.4/72 > reportBodyHeight {
			t.Fatalf("page %d exceeds the printable area", i+1)
		}
		if page.signatureRow != 0 {
			signatures++
		}
		for _, cell := range page.Cells {
			if cell.Text != "Ekstrakurikuler" {
				continue
			}
			_, row, _ := excelize.CellNameToCoordinates(cell.Address)
			extrasSeparated = row > 3 && page.Rows[row-2] == base.Rows[41] &&
				page.values["C"+strconv.Itoa(row-3)] == "Keterampilan"
		}
		for _, value := range page.values {
			tailFound = tailFound || strings.Contains(value, "AKHIR CAPAIAN")
			for _, subject := range d.Subjects {
				if subject.Name == value {
					if locations[value] != 0 {
						t.Fatalf("duplicated subject %s", value)
					}
					locations[value] = i + 1
				}
			}
		}
		reportRenderTemplate(pdf, page, d, 1, len(page.Rows), i+1)
	}
	if len(locations) != len(d.Subjects) || !tailFound || signatures != 1 {
		t.Fatalf("lost report content or signatures: %v", locations)
	}
	if locations["Seni dan Budaya"] != locations["Pendidikan Jasmani"] {
		t.Fatalf("former forced break still separates rows 3 and 4: %v", locations)
	}
	if !extrasSeparated {
		t.Fatal("extracurricular table should be separated from the subject table")
	}
	var data bytes.Buffer
	if err := pdf.Output(&data); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("RAPOR_QA_OUTPUT"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "draft-subject-flow.pdf"), data.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}
}
