package main

import (
	"encoding/json"
	"io"
	"sort"
	"testing"
	"time"
)

func TestReportGradeScalesMigrationKeepsExistingPeriod(t *testing.T) {
	db := isolatedTestDB(t, "report-grade-scales-migration")
	type legacyPeriod struct {
		Base
		ReportScope
		Revision    int
		Config      string `gorm:"type:text"`
		CPExcelLock string `gorm:"not null;default:''"`
	}
	table := db.Table("report_periods")
	if err := table.AutoMigrate(&legacyPeriod{}); err != nil {
		t.Fatal(err)
	}
	legacy := legacyPeriod{
		ReportScope: ReportScope{"legacy-class", "legacy-year", "Ganjil"}, Revision: 12, CPExcelLock: "legacy-lock",
		Config: `{"city":"Purbalingga","otherGradeScale":{"kkm":70,"bMin":84,"aMin":90,"growthCategory":"B"}}`,
	}
	if err := table.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(reportModels()...); err != nil {
		t.Fatal(err)
	}
	var migrated ReportPeriod
	if err := db.First(&migrated, "id = ?", legacy.ID).Error; err != nil {
		t.Fatal(err)
	}
	var config ReportConfig
	reportDecode(migrated.Config, &config)
	if migrated.Config != legacy.Config || migrated.CPExcelLock != legacy.CPExcelLock || migrated.ReportScope != legacy.ReportScope ||
		migrated.Revision != legacy.Revision || migrated.GradeScales != "" || migrated.effectiveGradeScales(config).Other.BMin != 84 {
		t.Fatal("migration rewrote the existing period, lock, or legacy grading rules")
	}
}

func TestReportGradeScalesAdminScopesAndPreservation(t *testing.T) {
	s, app, admin, class, students, subject := reportFixture(t)
	create := func(row interface{}) {
		t.Helper()
		if err := s.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	call := func(method, path, token string, body interface{}, want int) []byte {
		t.Helper()
		res, err := makeRequest(app, method, path, token, body, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s %s returned %d, want %d: %s (%v)", method, path, res.StatusCode, want, data, err)
		}
		return data
	}
	decode := func(data []byte, dest interface{}) {
		t.Helper()
		if err := json.Unmarshal(data, dest); err != nil {
			t.Fatal(err)
		}
	}
	path := "/api/rapor-sumatif/grade-scales?tahunAjaranId=" + class.TahunAjaranID + "&semester="
	ganjil := path + "Ganjil"
	read := func(path string) map[string]reportGradeScaleTarget {
		t.Helper()
		var rows []reportGradeScaleTarget
		decode(call("GET", path, admin, nil, 200), &rows)
		result := make(map[string]reportGradeScaleTarget, len(rows))
		for _, row := range rows {
			result[row.KelasID] = row
		}
		return result
	}
	periods := func() map[string]ReportPeriod {
		t.Helper()
		rows, err := reportGradeScalePeriods(s.db, class.TahunAjaranID, "Ganjil")
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	legacy := reportDefaultOtherScale
	legacy.BMin = 84
	legacyConfig := ReportConfig{
		City: "Purbalingga", Teacher: "Wali kelas", AttendanceMode: "manual", OtherGradeScale: &legacy,
		Subjects: []ReportSubjectConfig{{MapelID: subject.ID, Name: subject.NamaMapel, Group: "umum"}},
	}
	p := ReportPeriod{ReportScope: ReportScope{class.ID, class.TahunAjaranID, "Ganjil"}, Revision: 3, Config: reportJSON(legacyConfig), CPExcelLock: "kunci lama"}
	create(&p)
	other := Kelas{Jenjang: class.Jenjang, NamaRombel: "Uji Rentang 2", PokjarID: class.PokjarID, TahunAjaranID: class.TahunAjaranID}
	third := Kelas{Jenjang: class.Jenjang, NamaRombel: "Uji Rentang 3", PokjarID: class.PokjarID, TahunAjaranID: class.TahunAjaranID}
	create(&other)
	create(&third)
	archivedYear := TahunAjaran{NamaTahunAjaran: "Uji Rentang Arsip"}
	create(&archivedYear)
	archivedClass := Kelas{Jenjang: class.Jenjang, NamaRombel: "Uji Rentang Arsip", PokjarID: class.PokjarID, TahunAjaranID: archivedYear.ID}
	create(&archivedClass)
	guardian := User{Username: "wali-rentang", Role: "guru", TutorID: class.WaliKelasID, IsActive: true}
	create(&guardian)
	wali, err := s.token(guardian, s.cfg.AccessSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	qs := "?kelasId=" + class.ID + "&semester=Ganjil"
	configPath := "/api/rapor-sumatif/config" + qs
	initial := read(ganjil)
	if initial[class.ID].Other != legacy || initial[other.ID].Other != reportDefaultOtherScale || len(periods()) != 1 {
		t.Fatal("read did not preserve legacy or default rules, or created another period")
	}
	call("GET", ganjil, wali, nil, 403)
	legacyConfig.OtherGradeScale = &reportDefaultOtherScale
	call("PUT", configPath, wali, map[string]interface{}{"revision": p.Revision, "config": legacyConfig}, 403)
	call("PUT", configPath, admin, map[string]interface{}{"revision": p.Revision, "config": legacyConfig}, 400)
	if periods()[class.ID].Revision != p.Revision || periods()[class.ID].Config != p.Config {
		t.Fatal("ordinary settings endpoint modified grade scales")
	}
	legacyConfig.OtherGradeScale = nil
	legacyConfig.City = "Kota diperbarui wali kelas"
	call("PUT", configPath, wali, map[string]interface{}{"revision": p.Revision, "config": legacyConfig}, 200)
	p = periods()[class.ID]
	if read(ganjil)[class.ID].Other != legacy {
		t.Fatal("saving other settings lost the legacy rules")
	}
	cp := ReportCP{PeriodID: p.ID, MapelID: subject.ID, Label: "Menceritakan pengalaman", Urutan: 1}
	create(&cp)
	value := 82.5
	score := ReportScore{CPID: cp.ID, StudentID: students[0].ID, Value: &value}
	create(&score)
	narrative := ReportNarrative{PeriodID: p.ID, MapelID: subject.ID, StudentID: students[0].ID, Strength: "Capaian yang dicatat tutor.", Growth: "Penguatan yang dicatat tutor.", ReviewedRevision: p.Revision}
	create(&narrative)
	frozen := ReportDocument{Student: students[1], Subjects: []ReportSubject{{ReportSubjectConfig: legacyConfig.Subjects[0], Strength: "Capaian rapor terbit.", Growth: "Penguatan rapor terbit."}}}
	final := ReportRecord{PeriodID: p.ID, StudentID: students[1].ID, Status: "published", Version: 2, Details: `{"note":"Catatan terbit"}`, Snapshot: reportJSON(frozen)}
	create(&final)
	history := ReportRevision{RecordID: final.ID, Version: final.Version, Snapshot: final.Snapshot}
	create(&history)

	mathScale, otherScale := reportDefaultMathScale, reportDefaultOtherScale
	mathScale.GrowthCategory = "B"
	otherScale.BMin = 86
	payload := func(scope string, targets ...reportGradeScaleTarget) map[string]interface{} {
		return map[string]interface{}{"scope": scope, "targets": targets, "mathGradeScale": mathScale, "otherGradeScale": otherScale}
	}
	initial = read(ganjil)
	chosen := []reportGradeScaleTarget{initial[class.ID], initial[other.ID]}
	call("PUT", ganjil, wali, payload("selected", chosen...), 403)
	call("PUT", ganjil, admin, payload("selected", chosen[0], chosen[0]), 400)
	call("PUT", ganjil, admin, payload("selected", chosen[0], reportGradeScaleTarget{KelasID: archivedClass.ID}), 400)
	call("PUT", ganjil, admin, payload("all", chosen...), 409)
	invalid := payload("selected", chosen...)
	invalid["mathGradeScale"] = map[string]interface{}{"bMin": 68, "aMin": 80, "growthCategory": "C"}
	call("PUT", ganjil, admin, invalid, 400)
	stale := append([]reportGradeScaleTarget(nil), chosen...)
	sort.Slice(stale, func(i, j int) bool { return stale[i].KelasID < stale[j].KelasID })
	stale[1].Revision++
	call("PUT", ganjil, admin, payload("selected", stale...), 409)
	if after := periods(); len(after) != 1 || after[class.ID].Revision != p.Revision || after[class.ID].GradeScales != "" {
		t.Fatal("invalid or stale batch partially committed")
	}

	call("PUT", ganjil, admin, payload("selected", chosen...), 200)
	selected := read(ganjil)
	if selected[class.ID].Math != mathScale || selected[other.ID].Other != otherScale || selected[third.ID].Other != reportDefaultOtherScale {
		t.Fatal("selected rules reached the wrong rombels")
	}
	var draft struct{ Document ReportDocument }
	decode(call("GET", "/api/rapor-sumatif/document/"+students[0].ID+qs, admin, nil, 200), &draft)
	if row := draft.Document.Subjects[0]; row.Growth != narrative.Growth || row.Strength != narrative.Strength || row.Score == nil || *row.Score != 83 {
		t.Fatalf("draft used outdated scopes or lost existing grades/descriptions: %+v", row)
	}
	var published struct{ Document ReportDocument }
	decode(call("GET", "/api/rapor-sumatif/document/"+students[1].ID+qs, admin, nil, 200), &published)
	if reportJSON(published.Document) != final.Snapshot {
		t.Fatal("published document changed after updating draft grade scales")
	}
	if selectedPeriod := periods()[class.ID]; selectedPeriod.Config != p.Config || selectedPeriod.CPExcelLock != p.CPExcelLock {
		t.Fatal("grade scales overwrote print settings or Excel lock")
	}

	otherScale.BMin = 87
	call("PUT", ganjil, admin, payload("single", selected[other.ID]), 200)
	single := read(ganjil)
	if single[other.ID].Other.BMin != 87 || single[class.ID].Other.BMin != 86 {
		t.Fatal("single rombel override affected another rombel")
	}
	all := make([]reportGradeScaleTarget, 0, len(single))
	for _, target := range single {
		all = append(all, target)
	}
	otherScale.GrowthCategory = "B"
	call("PUT", ganjil, admin, payload("all", all...), 200)
	for _, target := range read(ganjil) {
		if target.Math != mathScale || target.Other != otherScale {
			t.Fatalf("all did not replace the rules for rombel %s", target.KelasID)
		}
	}
	if read(path + "Genap")[class.ID].Other != reportDefaultOtherScale {
		t.Fatal("updating Ganjil changed Genap")
	}
	if err := s.db.Model(&Semester{}).Where("tahun_ajaran_id = ? AND nama_semester = ?", class.TahunAjaranID, "Ganjil").Update("is_archived", true).Error; err != nil {
		t.Fatal(err)
	}
	call("PUT", ganjil, admin, payload("single", read(ganjil)[class.ID]), 409)
	call("PUT", "/api/rapor-sumatif/grade-scales?tahunAjaranId="+archivedYear.ID+"&semester=Ganjil", admin,
		payload("single", reportGradeScaleTarget{KelasID: archivedClass.ID}), 409)

	var savedCP ReportCP
	var savedScore ReportScore
	var savedNarrative ReportNarrative
	var savedFinal ReportRecord
	var savedHistory ReportRevision
	for _, row := range []struct {
		dest interface{}
		id   string
	}{{&savedCP, cp.ID}, {&savedScore, score.ID}, {&savedNarrative, narrative.ID}, {&savedFinal, final.ID}, {&savedHistory, history.ID}} {
		if err := s.db.First(row.dest, "id = ?", row.id).Error; err != nil {
			t.Fatal(err)
		}
	}
	if savedCP.Label != cp.Label || savedScore.Value == nil || *savedScore.Value != value ||
		savedNarrative.Strength != narrative.Strength || savedNarrative.Growth != narrative.Growth || savedNarrative.ReviewedRevision != narrative.ReviewedRevision ||
		savedFinal.Snapshot != final.Snapshot || savedFinal.Details != final.Details || savedFinal.Status != final.Status ||
		savedFinal.Version != final.Version || savedHistory.Snapshot != history.Snapshot {
		t.Fatal("applying grade scales changed existing CP, scores, descriptions, or snapshots")
	}
	if rows := periods(); rows[other.ID].Config != "" || rows[third.ID].Config != "" {
		t.Fatal("grade scales made new periods look like their print settings had been saved")
	}
}
