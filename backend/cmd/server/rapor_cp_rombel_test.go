package main

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestReportCPRombelAssignmentsKeepExistingSources(t *testing.T) {
	s, app, admin, center, _, subject := reportFixture(t)
	create := func(row interface{}) {
		t.Helper()
		if err := s.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	var pusat Pokjar
	if err := s.db.Where("tipe = ?", "pusat").First(&pusat).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Model(&center).Update("pokjar_id", pusat.ID).Error; err != nil {
		t.Fatal(err)
	}
	pokjar := Pokjar{NamaPokjar: "Binaan CP Rombel", Tipe: "binaan"}
	create(&pokjar)
	newRombel := func(name string) Kelas {
		row := Kelas{Jenjang: center.Jenjang, NamaRombel: name, PokjarID: pokjar.ID, TahunAjaranID: center.TahunAjaranID}
		create(&row)
		create(&KelasMapel{KelasID: row.ID, MapelID: subject.ID})
		return row
	}
	a, b, shared := newRombel("A"), newRombel("B"), newRombel("C")
	old, alreadyUsed := newRombel("D"), newRombel("E")
	teacher := func(name string) (User, string) {
		tutor := Tutor{Nama: name}
		create(&tutor)
		user := User{Username: name, Role: "guru", IsActive: true, TutorID: &tutor.ID}
		create(&user)
		token, err := s.token(user, s.cfg.AccessSecret, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return user, token
	}
	waliA, tokenA := teacher("wali-rombel-a")
	waliB, tokenB := teacher("wali-rombel-b")
	withoutMapel := Kelas{Jenjang: center.Jenjang, NamaRombel: "G", PokjarID: pokjar.ID, TahunAjaranID: center.TahunAjaranID, WaliKelasID: waliA.TutorID}
	create(&withoutMapel)
	create(&PesertaDidik{KelasID: withoutMapel.ID, Nama: "Siswa rombel G", NIS: "CP-WALI-G", NISN: "CP-WALI-G"})
	mapelA, tokenMapel := teacher("guru-mapel-rombel-a")
	mapelLain, _ := teacher("guru-mapel-lain-rombel-a")
	for _, item := range []struct {
		k Kelas
		u User
	}{{a, waliA}, {b, waliB}, {old, waliA}, {alreadyUsed, waliA}} {
		if err := s.db.Model(&item.k).Update("wali_kelas_id", item.u.TutorID).Error; err != nil {
			t.Fatal(err)
		}
	}
	otherSubject := MataPelajaran{NamaMapel: "Mapel lain", KodeMapel: "RMBL-LAIN", IsActive: true}
	create(&otherSubject)
	create(&KelasMapel{KelasID: a.ID, MapelID: otherSubject.ID})
	create(&PenugasanGuruMapel{KelasID: a.ID, TutorID: *mapelA.TutorID, MapelID: subject.ID})
	create(&PenugasanGuruMapel{KelasID: a.ID, TutorID: *mapelLain.TutorID, MapelID: otherSubject.ID})
	student := PesertaDidik{KelasID: a.ID, Nama: "Siswa rombel A", NIS: "CP-WALI-A", NISN: "CP-WALI-A"}
	create(&student)
	year := center.TahunAjaranID
	centerDefs := []reportCPDefinition{{ID: "cp-jenjang", Label: "membaca modul bersama"}}
	pokjarDefs := []reportCPDefinition{{ID: "cp-pokjar", Label: "membaca modul pokjar"}}
	for _, sem := range []string{"Ganjil", "Genap"} {
		create(&ReportCPTemplate{TahunAjaranID: year, Jenjang: 1, Semester: sem, MapelID: subject.ID, Revision: 1, Definitions: reportJSON(centerDefs)})
	}
	create(&ReportCPTemplate{TahunAjaranID: year, Jenjang: 1, Semester: "Ganjil", MapelID: otherSubject.ID, Revision: 1, Definitions: reportJSON([]reportCPDefinition{{ID: "cp-lain", Label: "membaca mapel lain"}})})
	group := ReportCPPokjar{TahunAjaranID: year, Jenjang: 1, Semester: "Ganjil", MapelID: subject.ID, PokjarID: pokjar.ID, UserID: waliB.ID, Revision: 1, Definitions: reportJSON(pokjarDefs)}
	create(&group)
	oldPeriod := ReportPeriod{ReportScope: ReportScope{old.ID, year, "Ganjil"}, Revision: 4}
	create(&oldPeriod)
	oldCP := ReportCP{PeriodID: oldPeriod.ID, MapelID: subject.ID, SharedCPID: centerDefs[0].ID, Label: centerDefs[0].Label, Urutan: 1}
	create(&oldCP)
	zero := 0.0
	create(&ReportScore{CPID: oldCP.ID, StudentID: "prior-student", Value: &zero})
	create(&ReportNarrative{PeriodID: oldPeriod.ID, MapelID: subject.ID, StudentID: "prior-student", Strength: "deskripsi lama"})
	boundPeriod := ReportPeriod{ReportScope: ReportScope{alreadyUsed.ID, year, "Ganjil"}, Revision: 7}
	create(&boundPeriod)
	create(&ReportCPPokjarBinding{PeriodID: boundPeriod.ID, MapelID: subject.ID, SetID: group.ID})

	call := func(method, path, token string, data interface{}, status int, out interface{}) {
		t.Helper()
		res, err := makeRequest(app, method, "/api/rapor-sumatif"+path, token, data, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("%s %s => %d (want %d): %s (%v)", method, path, res.StatusCode, status, body, err)
		}
		if out != nil {
			if err := json.Unmarshal(body, out); err != nil {
				t.Fatal(err)
			}
		}
	}
	query := "?tahunAjaranId=" + year + "&mapelId=" + subject.ID
	scope := func(k Kelas, sem string) string { return query + "&semester=" + sem + "&kelasId=" + k.ID }
	assign := func(k Kelas, token string, owner User, status int) {
		t.Helper()
		call("PUT", "/cp-assignments/1"+scope(k, "Ganjil"), token, fiber.Map{"userId": owner.ID}, status, nil)
	}
	type gridResult struct {
		Period     ReportPeriod
		CPs        []ReportCP
		Scores     []ReportScore
		Narratives []ReportNarrative
		CPSource   string
		CPTeacher  string
		CPRombelID string
	}
	grid := func(k Kelas, sem string) gridResult {
		t.Helper()
		var out gridResult
		call("GET", "/grid"+scope(k, sem), admin, nil, 200, &out)
		return out
	}
	assign(center, admin, waliA, 400)
	assign(withoutMapel, admin, waliA, 400)
	assign(a, tokenA, waliA, 403)
	assign(a, admin, waliB, 400)
	assign(a, admin, mapelLain, 400)
	assign(a, admin, waliA, 200)
	assign(b, admin, waliB, 200)
	if g := grid(a, "Ganjil"); g.CPSource != "rombel" || g.CPRombelID != a.ID || len(g.CPs) != 1 || g.CPs[0].Label != pokjarDefs[0].Label || g.CPs[0].ID == pokjarDefs[0].ID {
		t.Fatalf("rombel copied scope: %+v", g)
	}
	var teacherMenu struct{ Rombels []reportCPRombelMenu }
	call("GET", "/cp-assignments", tokenA, nil, 200, &teacherMenu)
	if len(teacherMenu.Rombels) != 1 || teacherMenu.Rombels[0].ID != a.ID || len(teacherMenu.Rombels[0].Owners) != 1 || teacherMenu.Rombels[0].Owners[0].TeacherName != "wali-rombel-a" || teacherMenu.Rombels[0].Subjects[0].ID != subject.ID {
		t.Fatalf("wali menu crosses rombel or mapel boundary: %+v", teacherMenu)
	}
	var adminMenu struct{ Rombels []reportCPRombelMenu }
	call("GET", "/cp-assignments", admin, nil, 200, &adminMenu)
	foundSubject := false
	foundWithoutMapel := false
	for _, rombel := range adminMenu.Rombels {
		if rombel.ID == withoutMapel.ID {
			foundWithoutMapel = true
			if rombel.Subjects == nil || len(rombel.Subjects) != 0 || len(rombel.Owners) != 0 {
				t.Fatalf("rombel without mapel should have an empty subject list and no owners: %+v", rombel)
			}
		}
		if rombel.ID == a.ID {
			for _, sub := range rombel.Subjects {
				if sub.ID == subject.ID {
					foundSubject = true
					if len(sub.Teachers) != 2 || sub.Teachers[0].ID != mapelA.ID || sub.Teachers[1].ID != waliA.ID {
						t.Fatalf("incorrect eligible teachers for the mapel: %+v", sub.Teachers)
					}
				}
			}
		}
	}
	if !foundSubject {
		t.Fatal("admin menu missing the rombel mapel")
	}
	if !foundWithoutMapel {
		t.Fatal("admin menu missing the rombel without mapel")
	}
	templateA := "/cp-templates/1" + scope(a, "Ganjil")
	templateB := "/cp-templates/1" + scope(b, "Ganjil")
	newCP := func(label string) reportCPTemplateInput {
		return reportCPTemplateInput{CPs: []reportCPDefinition{{Label: label}}}
	}
	call("PUT", templateA, tokenB, newCP("CP rombel lain"), 403, nil)
	var cpA, cpB reportCPTemplateInput
	call("PUT", templateA, tokenA, newCP("Membaca modul rombel A"), 200, &cpA)
	call("PUT", templateB, tokenB, newCP("Membaca modul rombel B"), 200, &cpB)
	if cpA.CPs[0].ID == cpB.CPs[0].ID || cpA.CPs[0].ID == pokjarDefs[0].ID || cpA.CPs[0].ID == centerDefs[0].ID {
		t.Fatal("CP definition IDs overlap across scopes")
	}
	for _, item := range []struct {
		k           Kelas
		sem, source string
		cpID        string
	}{{a, "Ganjil", "rombel", cpA.CPs[0].ID}, {b, "Ganjil", "rombel", cpB.CPs[0].ID}, {shared, "Ganjil", "pokjar", pokjarDefs[0].ID},
		{alreadyUsed, "Ganjil", "pokjar", pokjarDefs[0].ID}, {center, "Ganjil", "shared", centerDefs[0].ID}, {a, "Genap", "shared", centerDefs[0].ID}, {old, "Ganjil", "shared", oldCP.ID}} {
		if g := grid(item.k, item.sem); g.CPSource != item.source || len(g.CPs) != 1 || g.CPs[0].ID != item.cpID {
			t.Fatalf("wrong CP source for %s / %s: %+v", item.k.NamaRombel, item.sem, g)
		}
	}
	if g := grid(old, "Ganjil"); g.Period.Revision != oldPeriod.Revision || len(g.Scores) != 1 || *g.Scores[0].Value != 0 || g.Narratives[0].Strength != "deskripsi lama" {
		t.Fatalf("old report data changed: %+v", g)
	}
	// Simulate an unexpected write after remapping and before verification.
	if err := s.db.Exec(`CREATE TEMP TRIGGER simulate_cp_change AFTER INSERT ON report_cp_rombels
		BEGIN UPDATE report_scores SET value = 99 WHERE student_id = 'prior-student'; END`).Error; err != nil {
		t.Fatal(err)
	}
	assign(old, admin, waliA, 409)
	if err := s.db.Exec("DROP TRIGGER simulate_cp_change").Error; err != nil {
		t.Fatal(err)
	}
	if g := grid(old, "Ganjil"); g.CPSource != "shared" || g.Period.Revision != oldPeriod.Revision || len(g.CPs) != 1 || g.CPs[0].SharedCPID != oldCP.SharedCPID || len(g.Scores) != 1 || *g.Scores[0].Value != 0 {
		t.Fatalf("incomplete rollback: %+v", g)
	}
	assign(old, admin, waliA, 200)
	assign(alreadyUsed, admin, waliA, 200)
	if g := grid(old, "Ganjil"); g.CPSource != "rombel" || g.Period.Revision != oldPeriod.Revision+1 || len(g.CPs) != 1 || g.CPs[0].ID != oldCP.ID || g.CPs[0].SharedCPID == oldCP.SharedCPID || g.CPs[0].Label != oldCP.Label || len(g.Scores) != 1 || g.Scores[0].CPID != oldCP.ID || *g.Scores[0].Value != 0 || len(g.Narratives) != 1 || g.Narratives[0].Strength != "deskripsi lama" {
		t.Fatalf("copy lost student data: %+v", g)
	}
	for _, status := range []string{"final", "published", "excel", "unmapped"} {
		k := newRombel(status)
		if err := s.db.Model(&k).Update("wali_kelas_id", waliA.TutorID).Error; err != nil {
			t.Fatal(err)
		}
		period := ReportPeriod{ReportScope: ReportScope{k.ID, year, "Ganjil"}, Revision: 3}
		if status == "excel" {
			period.CPExcelLock = "locked"
		}
		create(&period)
		switch status {
		case "final", "published":
			create(&ReportRecord{PeriodID: period.ID, StudentID: "student", Status: status})
		case "unmapped":
			create(&ReportCP{PeriodID: period.ID, MapelID: subject.ID, SharedCPID: "missing"})
		}
		assign(k, admin, waliA, 409)
		if current, err := reportReadPeriod(s.db, period.ReportScope); err != nil || current.Revision != 3 {
			t.Fatalf("unexpected revision for %s: %+v %v", status, current, err)
		}
		if set, err := loadReportCPRombel(s.db, period.ReportScope, subject.ID); err != nil || set.ID != "" {
			t.Fatalf("unexpected activation for %s: %+v %v", status, set, err)
		}
	}
	ga := grid(a, "Ganjil")
	value := 82.0
	call("PUT", "/grid"+scope(a, "Ganjil"), tokenA, reportGridInput{Revision: ga.Period.Revision, CPs: ga.CPs, Scores: []ReportScore{{CPID: ga.CPs[0].ID, StudentID: student.ID, Value: &value}}}, 200, nil)
	ga = grid(a, "Ganjil")
	call("PUT", "/excel-lock"+scope(a, "Ganjil"), admin, fiber.Map{"revision": ga.Period.Revision, "locked": true}, 200, nil)
	lockedA := grid(a, "Ganjil")
	updatedA := reportCPTemplateInput{Revision: cpA.Revision, CPs: []reportCPDefinition{{ID: cpA.CPs[0].ID, Label: "membaca lanjutan rombel A"}}}
	call("PUT", templateA, tokenA, updatedA, 409, nil)
	pokjarDefs[0].Label = "membaca pokjar lanjutan"
	call("PUT", "/cp-templates/1"+query+"&semester=Ganjil&pokjarId="+pokjar.ID, tokenB, reportCPTemplateInput{Revision: 1, CPs: pokjarDefs}, 200, nil)
	if g := grid(alreadyUsed, "Ganjil"); g.CPSource != "rombel" || len(g.CPs) != 1 || g.CPs[0].Label != "membaca modul pokjar" {
		t.Fatalf("Pokjar edit leaked into copy: %+v", g)
	}
	if g := grid(a, "Ganjil"); g.Period.Revision != lockedA.Period.Revision || g.Period.CPExcelLock != lockedA.Period.CPExcelLock || g.CPs[0].Label != lockedA.CPs[0].Label {
		t.Fatalf("Pokjar edit changed the locked rombel: %+v", g)
	}
	call("PUT", "/excel-lock"+scope(a, "Ganjil"), admin, fiber.Map{"revision": lockedA.Period.Revision, "locked": false}, 200, nil)
	assign(a, admin, mapelA, 200)
	call("PUT", templateA, tokenA, updatedA, 403, nil)
	call("PUT", templateA, tokenMapel, reportCPTemplateInput{Revision: cpA.Revision, CPs: newCP("pengganti CP bernilai").CPs}, 409, nil)
	call("PUT", templateA, tokenMapel, updatedA, 200, nil)
	if g := grid(a, "Ganjil"); g.CPSource != "rombel" || g.CPs[0].ID != ga.CPs[0].ID || len(g.Scores) != 1 || *g.Scores[0].Value != value {
		t.Fatalf("reassigning CP author broke the stored score: %+v", g)
	}
}
