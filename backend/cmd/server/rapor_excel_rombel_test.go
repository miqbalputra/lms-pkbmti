package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"
)

func TestReportClassExcelRoundTrip(t *testing.T) {
	s, app, admin, k, students, subject := reportFixture(t)
	create := func(value any) {
		t.Helper()
		if err := s.db.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	wali := User{Username: "wali-template", Role: "guru", TutorID: k.WaliKelasID, IsActive: true}
	create(&wali)
	guru := Tutor{Nama: "Ibu Penyusun CP"}
	create(&guru)
	author := User{Username: "penyusun-template", Role: "guru", TutorID: &guru.ID, IsActive: true}
	create(&author)
	mathSubject := MataPelajaran{NamaMapel: "Matematika", KodeMapel: "MTK-EXCEL", IsActive: true}
	create(&mathSubject)
	create(&KelasMapel{KelasID: k.ID, MapelID: mathSubject.ID})
	for _, id := range []string{subject.ID, mathSubject.ID} {
		create(&PenugasanGuruMapel{TutorID: guru.ID, KelasID: k.ID, MapelID: id})
		create(&ReportCPSubjectAssignment{TahunAjaranID: k.TahunAjaranID, Jenjang: k.Jenjang, MapelID: id, UserID: author.ID})
	}
	getToken := func(user User) string {
		t.Helper()
		token, err := s.token(user, s.cfg.AccessSecret, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	waliToken, authorToken := getToken(wali), getToken(author)
	qs := "?kelasId=" + k.ID + "&semester=Ganjil"
	const path = "/api/rapor-sumatif"
	call := func(method, endpoint, token string, body any, status int) []byte {
		t.Helper()
		res, err := makeRequest(app, method, endpoint, token, body, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("%s %s = %d, want %d: %s (%v)", method, endpoint, res.StatusCode, status, data, err)
		}
		return data
	}
	cpPath := fmt.Sprintf("%s/cp-templates/%d?tahunAjaranId=%s&semester=Ganjil&mapelId=", path, k.Jenjang, k.TahunAjaranID)
	call("PUT", cpPath+subject.ID, authorToken, fiber.Map{"cps": []reportCPDefinition{{Label: "Membaca teks pendek"}}}, 200)
	template := path + "/excel-rombel-template" + qs
	call("GET", template, authorToken, nil, 403)
	call("GET", template, admin, nil, 403)
	var unavailable struct {
		Missing []struct{ Name, Teacher string }
	}
	if err := json.Unmarshal(call("GET", template, waliToken, nil, 409), &unavailable); err != nil {
		t.Fatal(err)
	}
	if len(unavailable.Missing) != 1 || unavailable.Missing[0].Name != mathSubject.NamaMapel || unavailable.Missing[0].Teacher != guru.Nama {
		t.Fatalf("wrong missing CP notice: %+v", unavailable)
	}
	var mathCP struct {
		Revision int
		CPs      []reportCPDefinition
	}
	call("PUT", cpPath+mathSubject.ID, authorToken, fiber.Map{"cps": []reportCPDefinition{{Label: "Mengenal bilangan"}}}, 200)
	if err := json.Unmarshal(call("GET", cpPath+mathSubject.ID, authorToken, nil, 200), &mathCP); err != nil {
		t.Fatal(err)
	}

	download := func() *excelize.File {
		t.Helper()
		data := call("GET", template, waliToken, nil, 200)
		f, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	set := func(f *excelize.File, sheet, cell string, value any) {
		t.Helper()
		if err := f.SetCellValue(sheet, cell, value); err != nil {
			t.Fatal(err)
		}
	}
	upload := func(f *excelize.File, token, query string, status int) []byte {
		t.Helper()
		data, err := f.WriteToBuffer()
		if err != nil {
			t.Fatal(err)
		}
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "template-rapor.xlsx")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(data.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err = form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path+"/excel-rombel-upload"+query, &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		payload, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("upload = %d, want %d: %s (%v)", res.StatusCode, status, payload, err)
		}
		return payload
	}
	period := func() ReportPeriod {
		t.Helper()
		p, err := reportReadPeriod(s.db, ReportScope{k.ID, k.TahunAjaranID, "Ganjil"})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	document := func(index int) ReportDocument {
		t.Helper()
		var result struct{ Document ReportDocument }
		if err := json.Unmarshal(call("GET", path+"/document/"+students[index].ID+qs, waliToken, nil, 200), &result); err != nil {
			t.Fatal(err)
		}
		return result.Document
	}

	inactive := download()
	set(inactive, reportExcelAttendanceSheet, "D9", 1)
	set(inactive, reportExcelAttendanceSheet, "E9", 0)
	set(inactive, reportExcelAttendanceSheet, "F9", 0)
	upload(inactive, waliToken, qs, 409)
	call("PUT", path+"/attendance-mode"+qs, admin, fiber.Map{"revision": period().Revision, "mode": "excel"}, 200)
	f := download()
	tabs := f.GetSheetList()
	if len(tabs) != 5 || !slices.Equal(tabs[2:], []string{reportExcelAttendanceSheet, reportExcelExtrasSheet, reportExcelMetadata}) {
		t.Fatalf("unexpected workbook tabs: %v", tabs)
	}
	if path := os.Getenv("RAPOR_CLASS_EXCEL_TEST_FIXTURE"); path != "" {
		if err := f.SaveAs(path); err != nil {
			t.Fatal(err)
		}
	}
	set(f, tabs[0], "D9", 84.5)
	set(f, tabs[1], "D9", 0)
	set(f, reportExcelAttendanceSheet, "D9", 3)
	set(f, reportExcelAttendanceSheet, "E9", 0)
	set(f, reportExcelAttendanceSheet, "F9", 1)
	set(f, reportExcelExtrasSheet, "D9", "Pramuka")
	set(f, reportExcelExtrasSheet, "E9", "Aktif mengikuti kegiatan")
	upload(f, authorToken, qs, 403)
	upload(f, waliToken, "?kelasId="+k.ID+"&semester=Genap", 400)
	if err := f.SetCellFormula(tabs[1], "D10", "1+2"); err != nil {
		t.Fatal(err)
	}
	upload(f, waliToken, qs, 400)
	if err := f.SetCellFormula(tabs[1], "D10", ""); err != nil {
		t.Fatal(err)
	}
	set(f, reportExcelAttendanceSheet, "E10", 1)
	if out := upload(f, waliToken, qs, 400); !strings.Contains(string(out), "Presensi!D10") {
		t.Fatalf("missing attendance error location: %s", out)
	}
	set(f, reportExcelAttendanceSheet, "E10", "")
	if p := period(); p.Revision != 1 {
		t.Fatalf("invalid upload changed the period: %+v", p)
	}
	var result reportClassExcelResult
	if err := json.Unmarshal(upload(f, waliToken, qs, 200), &result); err != nil {
		t.Fatal(err)
	}
	if result.Scores != 2 || result.Attendance != 1 || result.Extras != 1 {
		t.Fatalf("incorrect import totals: %+v", result)
	}
	p := period()
	if p.Revision != 2 || p.CPExcelLock != "" {
		t.Fatalf("import should make one revision with no admin CP lock: %+v", p)
	}
	doc := document(0)
	if doc.AttendanceSource != "excel" || doc.Attendance.Sakit != 3 || doc.Attendance.Izin != 0 || doc.Attendance.Alpa != 1 ||
		!slices.Equal(doc.Details.Extras, []ReportExtra{{Name: "Pramuka", Description: "Aktif mengikuti kegiatan"}}) {
		t.Fatalf("unexpected report data: %+v", doc)
	}
	if len(doc.Subjects) != 2 || doc.Subjects[0].Score == nil || *doc.Subjects[0].Score != 85 ||
		doc.Subjects[1].Score == nil || *doc.Subjects[1].Score != 0 {
		t.Fatalf("unexpected report scores: %+v", doc.Subjects)
	}
	if out := upload(f, waliToken, qs, 200); string(out) != `{"scores":0,"attendance":0,"extras":0}` || period().Revision != p.Revision {
		t.Fatalf("repeat import changed the period: %s", out)
	}

	conflict := download()
	if got, err := conflict.GetCellValue(reportExcelExtrasSheet, "D9"); err != nil || got != "Pramuka" {
		t.Fatalf("expected prefilled activity, got %q (%v)", got, err)
	}
	doc.Details.Note = "Catatan wali kelas"
	doc.Details.HistoricalAttendance = nil
	doc.Details.Extras[0].Description = "Diperbarui di LMS"
	call("PUT", path+"/document/"+students[0].ID+qs, waliToken, fiber.Map{"revision": p.Revision, "details": doc.Details}, 200)
	set(conflict, tabs[0], "D9", 49)
	set(conflict, reportExcelExtrasSheet, "E9", "Diperbarui di Excel")
	upload(conflict, waliToken, qs, 409)
	current := document(0)
	if *current.Subjects[0].Score != 85 || current.Details.Extras[0].Description != "Diperbarui di LMS" ||
		current.Details.Note != "Catatan wali kelas" || current.AttendanceSource != "excel" || period().Revision != p.Revision+1 {
		t.Fatalf("failed upload changed data: %+v", current)
	}

	switchMode := func(mode string) {
		call("PUT", path+"/attendance-mode"+qs, admin, fiber.Map{"revision": period().Revision, "mode": mode}, 200)
	}
	switchMode("automatic")
	if d := document(0); d.AttendanceSource != "automatic" || d.Attendance.Sakit != 0 {
		t.Fatal("Excel overrode application attendance")
	}
	switchMode("manual")
	call("PUT", path+"/attendance"+qs, admin, fiber.Map{"revision": period().Revision, "rows": []fiber.Map{{"studentId": students[0].ID, "sakit": 7, "izin": 1, "alpa": 0}}}, 200)
	switchMode("excel")
	if d := document(0); d.Attendance.Sakit != 3 || d.Details.ManualAttendance.Sakit != 7 {
		t.Fatal("manual and Excel counts were mixed")
	}
	stale := download()
	newCP := mathCP.CPs
	newCP[0].Label = "Membandingkan bilangan"
	call("PUT", cpPath+mathSubject.ID, authorToken, fiber.Map{"revision": mathCP.Revision, "cps": newCP}, 200)
	set(stale, tabs[1], "D9", 60)
	upload(stale, waliToken, qs, 409)

	locked := download()
	rec := ReportRecord{PeriodID: p.ID, StudentID: students[1].ID, Status: "published"}
	create(&rec)
	set(locked, tabs[0], "D10", 87)
	upload(locked, waliToken, qs, 409)
	if got, _ := download().GetCellValue(tabs[0], "B10"); got != "" {
		t.Fatalf("published student included: %q", got)
	}
}
