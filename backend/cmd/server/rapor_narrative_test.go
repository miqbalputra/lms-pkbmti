package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestReportNarrativeMathUsesMasterSubjectName(t *testing.T) {
	s, app, token, class, students, other := reportFixture(t)
	math := MataPelajaran{NamaMapel: "Matematika", KodeMapel: "MTK-RAPOR", IsActive: true}
	period := ReportPeriod{ReportScope: ReportScope{KelasID: class.ID, TahunAjaranID: class.TahunAjaranID, Semester: "Ganjil"}}
	create := func(row interface{}) {
		t.Helper()
		if err := s.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	create(&math)
	create(&KelasMapel{KelasID: class.ID, MapelID: math.ID})
	period.Config = reportJSON(ReportConfig{Subjects: []ReportSubjectConfig{{MapelID: math.ID, Name: "Numerasi", Group: "umum"}}})
	create(&period)
	for i, label := range []string{"Mengenal bilangan", "Mengukur panjang"} {
		cp := ReportCP{PeriodID: period.ID, MapelID: math.ID, Label: label, Urutan: i + 1}
		create(&cp)
		for j, student := range students {
			value := [][2]float64{{95, 68}, {95, 67}}[j][i]
			create(&ReportScore{CPID: cp.ID, StudentID: student.ID, Value: &value})
		}
	}
	qs := "?kelasId=" + class.ID + "&semester=Ganjil&mapelId=" + math.ID
	read := func(path string, into interface{}) {
		t.Helper()
		res, err := makeRequest(app, "GET", path+qs, token, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("GET %s: %d", path, res.StatusCode)
		}
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			t.Fatal(err)
		}
	}
	var grid struct{ GradeScale ReportGradeScale }
	read("/api/rapor-sumatif/grid", &grid)
	if grid.GradeScale != reportDefaultMathScale {
		t.Fatalf("Matematika scale: %+v", grid.GradeScale)
	}
	for i, want := range []string{"", reportGrowthOpening + "mengukur panjang."} {
		var response struct{ Document ReportDocument }
		read("/api/rapor-sumatif/document/"+students[i].ID, &response)
		subject := response.Document.Subjects[0]
		printed := reportValues(response.Document, "CETAK RAPOR")
		if subject.Name != "Numerasi" || subject.Growth != want || printed["N20"] != want {
			t.Fatalf("Matematika at %d: subject %+v, printed growth %q; want %q", 68-i, subject, printed["N20"], want)
		}
	}
	var state struct{ Config ReportConfig }
	read("/api/rapor-sumatif/period", &state)
	state.Config.MathGradeScale.BMin = 60
	save := func(status int) {
		t.Helper()
		path := "/api/rapor-sumatif/grade-scales?tahunAjaranId=" + class.TahunAjaranID + "&semester=Ganjil"
		body := map[string]interface{}{
			"scope": "single", "targets": []reportGradeScaleTarget{{KelasID: class.ID, Revision: period.Revision}},
			"mathGradeScale": state.Config.MathGradeScale, "otherGradeScale": state.Config.OtherGradeScale,
		}
		res, err := makeRequest(app, "PUT", path, token, body, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("save config status %d, want %d", res.StatusCode, status)
		}
	}
	save(400)
	state.Config.MathGradeScale.BMin = 69
	save(200)
	read("/api/rapor-sumatif/grid", &grid)
	if grid.GradeScale.BMin != 69 {
		t.Fatalf("grid uses outdated settings: %+v", grid.GradeScale)
	}
	gridQS := "?kelasId=" + class.ID + "&semester=Ganjil&mapelId="
	qs = gridQS + other.ID
	read("/api/rapor-sumatif/grid", &grid)
	if grid.GradeScale != reportDefaultOtherScale {
		t.Fatalf("updating Matematika changed the other subjects: %+v", grid.GradeScale)
	}
	qs = gridQS + math.ID
	var response struct{ Document ReportDocument }
	read("/api/rapor-sumatif/document/"+students[0].ID, &response)
	if want := reportGrowthOpening + "mengukur panjang."; response.Document.Subjects[0].Growth != want || reportValues(response.Document, "CETAK RAPOR")["N20"] != want {
		t.Fatal("updated settings did not apply to the existing scores in preview and print")
	}
}

func TestReportNarrativeCurriculumRules(t *testing.T) {
	data, err := os.ReadFile("testdata/report_narrative_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name             string
		Labels           []string
		Values           []*float64
		GradeScale       *ReportGradeScale
		Strength, Growth string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			cps, scores := []ReportCP{}, []ReportScore{}
			for i, label := range tc.Labels {
				id := fmt.Sprint(i)
				cps = append(cps, ReportCP{Base: Base{ID: id}, Label: label, Urutan: i + 1})
				scores = append(scores, ReportScore{CPID: id, Value: tc.Values[i]})
			}
			before := reportJSON([]interface{}{cps, scores})
			scale := reportDefaultOtherScale
			if tc.GradeScale != nil {
				scale = *tc.GradeScale
			}
			_, a, b, _ := reportCalculate(cps, scores, scale)
			if a != tc.Strength || b != tc.Growth {
				t.Fatalf("got %q / %q; want %q / %q", a, b, tc.Strength, tc.Growth)
			}
			if strings.Contains(a+b, "dan dan") {
				t.Fatal("joining duplicated a conjunction")
			}
			if after := reportJSON([]interface{}{cps, scores}); after != before {
				t.Fatal("generating a description mutated CP labels or scores")
			}
		})
	}
}

func TestReportNarrativeAIUsesSelectedEvidence(t *testing.T) {
	cps, scores := []ReportCP{}, []ReportScore{}
	for i, value := range []float64{100, 70, 90, 71, 80} {
		id := fmt.Sprint(i)
		cps = append(cps, ReportCP{Base: Base{ID: id}, Label: "Membaca CP" + id})
		score := value
		scores = append(scores, ReportScore{CPID: id, Value: &score})
	}
	strong, growth := reportSelectNarrativeCPs(cps, scores, reportDefaultOtherScale)
	prompt := reportNarrativeAIPrompt("Bahasa Indonesia", 1, strong, growth, "catatan tutor")
	for _, text := range []string{reportStrengthOpening, reportGrowthOpening, "antarfrasa CP dengan kata dan", "pisahkan dengan titik", "maksimal 2 per bagian", "jika daftar capaian terendah kosong", "membaca CP0", "membaca CP2", "membaca CP3", "membaca CP1"} {
		if !strings.Contains(prompt, text) {
			t.Fatalf("AI prompt missing %q", text)
		}
	}
	if strings.Contains(prompt, "membaca CP4") {
		t.Fatal("unselected middle CP was sent as AI evidence")
	}
	valid := reportAIResult{Strength: reportStrengthOpening + "membaca teks.", Growth: reportGrowthOpening + "menulis kalimat."}
	if !reportAIMatchesNarrativeFormat(valid, strong, growth) {
		t.Fatal("valid AI format rejected")
	}
	for _, tc := range []struct {
		result    reportAIResult
		hasGrowth bool
	}{
		{reportAIResult{Strength: "Ananda mampu membaca.", Growth: valid.Growth}, true},
		{reportAIResult{Strength: reportStrengthOpening + "Membaca teks.", Growth: valid.Growth}, true},
		{reportAIResult{Strength: valid.Strength, Growth: "Perlu bimbingan lebih lanjut."}, true},
		{reportAIResult{Strength: reportStrengthOpening + ".", Growth: valid.Growth}, true},
		{reportAIResult{Strength: valid.Strength}, true},
		{valid, false},
	} {
		wantedGrowth := growth
		if !tc.hasGrowth {
			wantedGrowth = nil
		}
		if reportAIMatchesNarrativeFormat(tc.result, strong, wantedGrowth) {
			t.Fatalf("noncompliant AI output accepted: %+v", tc)
		}
	}
	if !reportAIMatchesNarrativeFormat(reportAIResult{Strength: valid.Strength}, strong[:1], nil) {
		t.Fatal("single-CP suggestion must allow empty growth")
	}
	fullSentences := []reportNarrativeCP{{Label: "ananda membaca teks"}, {Label: "ananda menjawab pertanyaan"}}
	suggestion := reportAIResult{Strength: "Ananda membaca teks. Ananda menjawab pertanyaan."}
	if !reportAIMatchesNarrativeFormat(suggestion, fullSentences, nil) {
		t.Fatal("standalone sentence suggestion rejected")
	}
}
