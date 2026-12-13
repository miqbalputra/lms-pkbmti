package main

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestReportSemesterDate(t *testing.T) {
	s, app, admin, k, students, _ := reportFixture(t)
	other := Kelas{Jenjang: 7, NamaRombel: "B", TahunAjaranID: k.TahunAjaranID, PokjarID: k.PokjarID}
	wali := User{Username: "wali-tanggal", Role: "guru", TutorID: k.WaliKelasID, IsActive: true}
	p := ReportPeriod{ReportScope: ReportScope{k.ID, k.TahunAjaranID, "Ganjil"}, Config: reportJSON(ReportConfig{Date: "2026-12-01"})}
	for _, row := range []any{&other, &wali, &p} {
		if err := s.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	token, err := s.token(wali, s.cfg.AccessSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/rapor-sumatif/semester-date?tahunAjaranId=" + k.TahunAjaranID + "&semester=Ganjil"
	call := func(method, user, date string, want int) string {
		t.Helper()
		res, err := makeRequest(app, method, path, user, map[string]string{"date": date}, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%d want %d: %s %v", res.StatusCode, want, data, err)
		}
		return string(data)
	}
	call("PUT", token, "2026-12-18", 403)
	call("PUT", admin, "2026-02-30", 400)
	call("PUT", admin, "2026-12-18", 200)
	call("PUT", admin, "2026-12-19", 200)
	if !strings.Contains(call("GET", admin, "", 200), "2026-12-19") {
		t.Fatal("updated date missing")
	}
	for _, row := range []Kelas{k, other} {
		for _, semester := range []string{"Ganjil", "Genap"} {
			period := ReportPeriod{ReportScope: ReportScope{row.ID, row.TahunAjaranID, semester}}
			if row.ID == k.ID && semester == "Ganjil" {
				period = p
			}
			cfg, err := s.reportConfig(s.db, row, period)
			if err != nil {
				t.Fatal(err)
			}
			if semester == "Ganjil" && (!cfg.GlobalDate || cfg.Date != "2026-12-19") || semester == "Genap" && (cfg.GlobalDate || cfg.Date != "") {
				t.Fatalf("%s %s: %s", row.ID, semester, cfg.Date)
			}
		}
	}
	snapshot := reportJSON(ReportDocument{Scope: p.ReportScope, Config: ReportConfig{Date: "2026-12-01"}})
	record := ReportRecord{PeriodID: p.ID, StudentID: students[0].ID, Status: "published", Snapshot: snapshot}
	if err := s.db.Create(&record).Error; err != nil {
		t.Fatal(err)
	}
	doc, stored, err := s.buildReport(s.db, k, p, students[0].ID)
	if err != nil || doc.Config.Date != "2026-12-19" || stored.Snapshot != snapshot {
		t.Fatalf("published date %s, err %v", doc.Config.Date, err)
	}
}
