package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"
)

type reportPeriodBeforeExcel struct {
	Base
	ReportScope
	Revision int
	Config   string `gorm:"type:text"`
}

func (reportPeriodBeforeExcel) TableName() string { return "report_periods" }

func TestReportExcelMigrationPreservesOldPeriod(t *testing.T) {
	db := isolatedTestDB(t, "report-excel-migration")
	if err := db.AutoMigrate(&reportPeriodBeforeExcel{}); err != nil {
		t.Fatal(err)
	}
	before := reportPeriodBeforeExcel{ReportScope: ReportScope{"legacy-class", "legacy-year", "Genap"}, Revision: 17, Config: `{"city":"Kota lama"}`}
	if err := db.Create(&before).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&ReportPeriod{}); err != nil {
		t.Fatal(err)
	}
	var after ReportPeriod
	if err := db.Take(&after, "id = ?", before.ID).Error; err != nil {
		t.Fatal(err)
	}
	if after.ReportScope != before.ReportScope || after.Revision != before.Revision || after.Config != before.Config || after.CPExcelLock != "" {
		t.Fatalf("legacy report period changed: %+v", after)
	}
}

func TestReportExcelTemplateAndLock(t *testing.T) {
	s, app, admin, k, students, subject := reportFixture(t)
	create := func(row any) {
		t.Helper()
		if err := s.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	teacher := Tutor{Nama: "Guru Excel"}
	create(&teacher)
	user := User{Username: "guru-excel", Role: "guru", TutorID: &teacher.ID, IsActive: true}
	create(&user)
	create(&PenugasanGuruMapel{TutorID: teacher.ID, KelasID: k.ID, MapelID: subject.ID})
	guru, err := s.token(user, s.cfg.AccessSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	math := MataPelajaran{NamaMapel: "Matematika", KodeMapel: "XLSX-MTK", IsActive: true}
	create(&math)
	create(&KelasMapel{KelasID: k.ID, MapelID: math.ID})
	qs := "?kelasId=" + k.ID + "&semester=Ganjil"
	mapel := qs + "&mapelId=" + subject.ID
	cpScope := fmt.Sprintf("/%d?tahunAjaranId=%s", k.Jenjang, k.TahunAjaranID)
	template := "/api/rapor-sumatif/excel-template"
	gridPath := "/api/rapor-sumatif/grid" + mapel
	lock := "/api/rapor-sumatif/excel-lock" + qs
	doc := "/api/rapor-sumatif/document/" + students[0].ID

	call := func(method, path, token string, body any, status int) []byte {
		t.Helper()
		res, err := makeRequest(app, method, path, token, body, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("%s %s: %d %s, want %d (%v)", method, path, res.StatusCode, data, status, err)
		}
		return data
	}
	var state struct {
		Period ReportPeriod
		Excel  reportExcelState
	}
	period := func() ReportPeriod {
		t.Helper()
		if err := json.Unmarshal(call("GET", "/api/rapor-sumatif/period"+qs, admin, nil, 200), &state); err != nil {
			t.Fatal(err)
		}
		return state.Period
	}
	lockBody := func(locked bool) fiber.Map { return fiber.Map{"revision": period().Revision, "locked": locked} }
	for _, mp := range []MataPelajaran{subject, math} {
		call("PUT", "/api/rapor-sumatif/cp-assignments"+cpScope+"&mapelId="+mp.ID, admin, fiber.Map{"userId": user.ID}, 200)
	}
	cpPath := "/api/rapor-sumatif/cp-templates" + cpScope + "&semester=Ganjil&mapelId="
	call("PUT", cpPath+subject.ID, guru, fiber.Map{"cps": []reportCPDefinition{{Label: "membaca cerita pendek"}, {Label: "menulis kalimat"}}}, 200)
	call("PUT", lock, guru, lockBody(true), 403)
	call("PUT", lock, admin, lockBody(true), 409)
	if len(state.Excel.Missing) != 1 || state.Excel.Missing[0] != math.NamaMapel {
		t.Fatalf("missing CP: %+v", state.Excel)
	}
	call("GET", template+mapel, guru, nil, 409)
	call("PUT", cpPath+math.ID, guru, fiber.Map{"cps": []reportCPDefinition{{Label: " "}}}, 400)
	call("PUT", cpPath+math.ID, guru, fiber.Map{"cps": []reportCPDefinition{{Label: "mengenal bilangan"}}}, 200)
	call("GET", template+mapel, guru, nil, 409)
	call("PUT", lock, admin, lockBody(true), 200)
	call("GET", template+qs+"&mapelId="+math.ID, guru, nil, 403)

	var grid struct {
		Period     ReportPeriod
		CPs        []ReportCP
		Scores     []ReportScore
		Narratives []ReportNarrative
	}
	readGrid := func() {
		t.Helper()
		if err := json.Unmarshal(call("GET", gridPath, guru, nil, 200), &grid); err != nil {
			t.Fatal(err)
		}
	}
	storedScore := func(studentID string, col int) *float64 {
		t.Helper()
		readGrid()
		for _, score := range grid.Scores {
			if score.StudentID == studentID && score.CPID == grid.CPs[col].ID {
				return score.Value
			}
		}
		return nil
	}
	manual := func(studentID string, col int, value float64, narratives []ReportNarrative) {
		t.Helper()
		readGrid()
		call("PUT", gridPath, guru, reportGridInput{Revision: grid.Period.Revision, CPs: grid.CPs, Scores: []ReportScore{{CPID: grid.CPs[col].ID, StudentID: studentID, Value: &value}}, Narratives: narratives}, 200)
	}
	assertScore := func(studentID string, col int, want float64) {
		t.Helper()
		if got := storedScore(studentID, col); got == nil || *got != want {
			t.Fatalf("column %d: got %v, want %g", col, got, want)
		}
	}
	manual(students[0].ID, 0, 77, []ReportNarrative{{StudentID: students[0].ID, Strength: "Deskripsi lama", Growth: "Penguatan lama"}})
	download := func() *excelize.File {
		t.Helper()
		data := call("GET", template+mapel, guru, nil, 200)
		if path := os.Getenv("RAPOR_EXCEL_TEST_FIXTURE"); path != "" {
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		file, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { file.Close() })
		return file
	}
	upload := func(file *excelize.File, token, scope string, status int) []byte {
		t.Helper()
		xlsx, err := file.WriteToBuffer()
		if err != nil {
			t.Fatal(err)
		}
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "nilai.xlsx")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(xlsx.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err = form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/rapor-sumatif/excel-upload"+scope, &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("upload = %d %s, want %d (%v)", res.StatusCode, data, status, err)
		}
		return data
	}
	set := func(f *excelize.File, cell string, value any) {
		t.Helper()
		if err := f.SetCellValue(reportExcelSheet, cell, value); err != nil {
			t.Fatal(err)
		}
	}

	file := download()
	if value, _ := file.GetCellValue(reportExcelSheet, "D9"); value != "77" {
		t.Fatalf("existing score was not exported: %q", value)
	}
	upload(file, admin, qs+"&mapelId="+math.ID, 400)
	if err := file.SetCellFormula(reportExcelSheet, "E9", "80+5"); err != nil {
		t.Fatal(err)
	}
	upload(file, guru, mapel, 400)
	if err := file.SetCellFormula(reportExcelSheet, "E9", ""); err != nil {
		t.Fatal(err)
	}
	set(file, "D9", nil)
	set(file, "E9", 0)
	set(file, "D10", 80)
	set(file, "E10", 101)
	upload(file, guru, mapel, 400)
	if storedScore(students[0].ID, 1) != nil {
		t.Fatal("invalid workbook partially saved")
	}
	set(file, "E10", 85.5)
	if data := upload(file, guru, mapel, 200); !bytes.Contains(data, []byte(`"saved":3`)) {
		t.Fatalf("upload change count: %s", data)
	}
	assertScore(students[0].ID, 0, 77)
	assertScore(students[0].ID, 1, 0)
	assertScore(students[1].ID, 1, 85.5)
	if len(grid.Narratives) != 1 || grid.Narratives[0].Strength != "Deskripsi lama" || grid.Narratives[0].ReviewedRevision != -1 {
		t.Fatalf("old description or review status changed incorrectly: %+v", grid.Narratives)
	}
	beforeReplay := period().Revision
	upload(file, guru, mapel, 200)
	if period().Revision != beforeReplay {
		t.Fatal("upload replay changed the period")
	}

	disjoint := download()
	manual(students[0].ID, 0, 81, nil)
	set(disjoint, "E9", 93)
	upload(disjoint, guru, mapel, 200)
	assertScore(students[0].ID, 0, 81)
	assertScore(students[0].ID, 1, 93)
	conflict := download()
	manual(students[1].ID, 0, 84, nil)
	set(conflict, "E9", 94)
	set(conflict, "D10", 86)
	upload(conflict, guru, mapel, 409)
	assertScore(students[0].ID, 1, 93)
	assertScore(students[1].ID, 0, 84)

	readGrid()
	cps := []reportCPDefinition{{ID: reportExcelCPKey(grid.CPs[0]), Label: "membaca cerita baru"}, {ID: reportExcelCPKey(grid.CPs[1]), Label: "menulis kalimat"}}
	updateCP := fiber.Map{"revision": 1, "cps": cps}
	call("PUT", cpPath+subject.ID, guru, updateCP, 409)
	call("PUT", lock, admin, lockBody(false), 200)
	upload(conflict, guru, mapel, 409)
	if data := call("GET", doc+qs, admin, nil, 200); !strings.Contains(string(data), reportExcelLockIssue) {
		t.Fatalf("draft lacks the relock requirement: %s", data)
	}
	call("POST", doc+"/status"+qs, admin, fiber.Map{"revision": period().Revision, "status": "ready"}, 200)
	if data := call("POST", doc+"/status"+qs, admin, fiber.Map{"revision": period().Revision, "status": "final"}, 409); !strings.Contains(string(data), reportExcelLockIssue) {
		t.Fatalf("relock did not block finalization: %s", data)
	}
	call("PUT", cpPath+subject.ID, guru, updateCP, 200)
	call("PUT", lock, admin, lockBody(true), 200)
	upload(conflict, guru, mapel, 409)
	file = download()
	set(file, "D9", 91)
	upload(file, guru, mapel, 200)
	assertScore(students[0].ID, 0, 91)
	assertScore(students[0].ID, 1, 93)

	frozenDoc := "/api/rapor-sumatif/document/" + students[1].ID
	p := period()
	snapshot := ReportDocument{Student: students[1], Class: k, Scope: p.ReportScope, Subjects: []ReportSubject{{Strength: "Deskripsi final lama"}}}
	record := ReportRecord{PeriodID: p.ID, StudentID: students[1].ID, Status: "published", Version: 1, Snapshot: reportJSON(snapshot)}
	create(&record)
	set(file, "D10", 89)
	upload(file, guru, mapel, 409)
	assertScore(students[1].ID, 0, 84)
	if data := call("GET", frozenDoc+qs, admin, nil, 200); !bytes.Contains(data, []byte("Deskripsi final lama")) {
		t.Fatalf("published snapshot changed: %s", data)
	}
	current := download()
	if value, _ := current.GetCellValue(reportExcelSheet, "B10"); value != "" {
		t.Fatalf("published student was exported: %q", value)
	}
}
