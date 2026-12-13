package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"
)

func TestReportCalculation(t *testing.T) {
	cps := []ReportCP{}
	scores := []ReportScore{}
	for i, v := range []float64{0, 65, 90, 90, 100, 70, 80} {
		id := fmt.Sprint(i)
		cps = append(cps, ReportCP{Base: Base{ID: id}, Label: "CP" + id})
		value := v
		scores = append(scores, ReportScore{CPID: id, Value: &value})
	}
	value, a, b, complete := reportCalculate(cps, scores, reportDefaultOtherScale)
	if value == nil || *value != 71 || !complete {
		t.Fatalf("calculation: %v complete %v", value, complete)
	}
	if a != reportStrengthOpening+"cP4 dan cP2." || b != reportGrowthOpening+"cP5." {
		t.Fatalf("ranking: %q / %q", a, b)
	}
	_, _, b, complete = reportCalculate(cps[:2], scores[:1], reportDefaultOtherScale)
	if complete || b != "" {
		t.Fatal("incomplete score set or overlapping growth")
	}
	if value, _, _, complete = reportCalculate(cps, nil, reportDefaultOtherScale); value != nil || complete {
		t.Fatal("missing values must not become zero")
	}
	for i := 0; i < 2; i++ {
		v := 84.5
		scores[i].Value = &v
	}
	value, _, _, _ = reportCalculate(cps[:2], scores[:2], reportDefaultOtherScale)
	if *value != 85 {
		t.Fatal("half rounding must match Excel")
	}
}

// Opt-in isolated browser harness: never opens the user's application database.
func TestReportBrowserServer(t *testing.T) {
	if os.Getenv("RAPOR_BROWSER_SERVER") != "1" {
		t.Skip("browser harness is opt-in")
	}
	s, app, _, k, _, mp := reportFixture(t)
	app.Get("/__report-audit", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"isolated": true, "storage": "memory"})
	})
	tutor := Tutor{Nama: "Tutor Mapel Rapor"}
	s.db.Create(&tutor)
	hash, _ := bcryptHash("Guru12345")
	user := User{Username: "guru-rapor", Email: "guru.rapor.fixture@gmail.com", PasswordHash: hash, Role: "guru", TutorID: &tutor.ID, IsActive: true}
	s.db.Create(&user)
	s.db.Create(&PenugasanGuruMapel{TutorID: tutor.ID, KelasID: k.ID, MapelID: mp.ID})
	wali := User{Username: "wali-rapor", Email: "wali.rapor.fixture@gmail.com", PasswordHash: hash, Role: "guru", TutorID: k.WaliKelasID, IsActive: true}
	s.db.Create(&wali)
	parallel := Kelas{Jenjang: k.Jenjang, NamaRombel: "S", PokjarID: k.PokjarID, TahunAjaranID: k.TahunAjaranID, WaliKelasID: k.WaliKelasID}
	if err := s.db.Create(&parallel).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Create(&KelasMapel{KelasID: parallel.ID, MapelID: mp.ID}).Error; err != nil {
		t.Fatal(err)
	}
	matematika := MataPelajaran{NamaMapel: "Matematika Uji", KodeMapel: "MTK-UJI", IsActive: true}
	for _, row := range []interface{}{
		&matematika,
		&PenugasanGuruMapel{TutorID: tutor.ID, KelasID: parallel.ID, MapelID: mp.ID},
	} {
		if err := s.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.db.Create(&KelasMapel{KelasID: parallel.ID, MapelID: matematika.ID}).Error; err != nil {
		t.Fatal(err)
	}
	unassigned := Tutor{Nama: "Tutor Tanpa Penugasan"}
	if err := s.db.Create(&unassigned).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Create(&User{Username: "guru-tanpa-kelas", Email: "tanpa.rapor.fixture@gmail.com", Role: "guru", TutorID: &unassigned.ID, IsActive: true, PasswordHash: hash}).Error; err != nil {
		t.Fatal(err)
	}
	app.Static("/", "../../../frontend/dist")
	app.Get("/*", func(c *fiber.Ctx) error { return c.SendFile("../../../frontend/dist/index.html") })
	if err := app.Listen("127.0.0.1:" + env("RAPOR_BROWSER_PORT", "19089")); err != nil {
		t.Fatal(err)
	}
}

func TestReportScopeAndPublication(t *testing.T) {
	s, app, admin, k, students, mp := reportFixture(t)
	qs := "?kelasId=" + k.ID + "&semester=Ganjil"
	parent := OrangTua{NamaBapak: "Ayah"}
	s.db.Create(&parent)
	s.db.Model(&PesertaDidik{}).Where("id = ?", students[0].ID).Update("orang_tua_id", parent.ID)
	teacher := Tutor{Nama: "Guru mapel"}
	other := Tutor{Nama: "Guru lain"}
	s.db.Create(&teacher)
	s.db.Create(&other)
	s.db.Create(&PenugasanGuruMapel{TutorID: teacher.ID, KelasID: k.ID, MapelID: mp.ID})
	for _, tc := range []struct {
		role    string
		tutor   *string
		parent  *string
		grid    int
		details int
	}{{"kepala_sekolah", nil, nil, 200, 200}, {"guru", &teacher.ID, nil, 200, 403}, {"guru", &other.ID, nil, 403, 403}, {"orang_tua", nil, &parent.ID, 403, 403}} {
		user := User{Username: "role-" + tc.role + fmt.Sprint(tc.grid), Role: tc.role, TutorID: tc.tutor, OrangTuaID: tc.parent, IsActive: true}
		s.db.Create(&user)
		token, err := s.token(user, s.cfg.AccessSecret, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]int{"/api/rapor-sumatif/grid" + qs + "&mapelId=" + mp.ID: tc.grid, "/api/rapor-sumatif/document/" + students[0].ID + qs: tc.details} {
			res, e := makeRequest(app, "GET", path, token, nil, "")
			if e != nil {
				t.Fatal(e)
			}
			res.Body.Close()
			if res.StatusCode != want {
				t.Fatalf("%s %s = %d want %d", tc.role, path, res.StatusCode, want)
			}
		}
		res, e := makeRequest(app, "PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, token, reportGridInput{CPs: []ReportCP{{Label: "Membaca"}}}, "")
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if tc.role != "guru" || tc.tutor == &other.ID {
			if res.StatusCode != 403 {
				t.Fatalf("%s write allowed: %d", tc.role, res.StatusCode)
			}
		}
		if tc.role == "orang_tua" {
			res, e = makeRequest(app, "GET", "/api/orang-tua/anak/"+students[0].ID+"/rapor-terbit", token, nil, "")
			if e != nil {
				t.Fatal(e)
			}
			data, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if string(data) != "[]" {
				t.Fatalf("draft disclosed to parent: %s", data)
			}
			res, _ = makeRequest(app, "GET", "/api/orang-tua/anak/"+students[1].ID+"/rapor-terbit", token, nil, "")
			res.Body.Close()
			if res.StatusCode != 403 {
				t.Fatal("other child visible")
			}
		}
	}
	// Archived semesters remain read-only, including for admins.
	s.db.Model(&Semester{}).Where("tahun_ajaran_id = ? AND nama_semester = ?", k.TahunAjaranID, "Ganjil").Update("is_archived", true)
	res, _ := makeRequest(app, "PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, admin, reportGridInput{}, "")
	res.Body.Close()
	if res.StatusCode != 409 {
		t.Fatalf("archived write %d", res.StatusCode)
	}
}

func reportFixture(t *testing.T) (*Server, *fiber.App, string, Kelas, []PesertaDidik, MataPelajaran) {
	t.Helper()
	s, app := setupE2EServer(t)
	token, _ := getAdminToken(t, app)
	var year TahunAjaran
	var pokjar Pokjar
	s.db.Where("is_aktif = ?", true).First(&year)
	s.db.First(&pokjar)
	teacher := Tutor{Nama: "Tutor Rapor"}
	if err := s.db.Create(&teacher).Error; err != nil {
		t.Fatal(err)
	}
	k := Kelas{Jenjang: 1, NamaRombel: "R", PokjarID: pokjar.ID, TahunAjaranID: year.ID, WaliKelasID: &teacher.ID}
	if err := s.db.Create(&k).Error; err != nil {
		t.Fatal(err)
	}
	students := []PesertaDidik{{Nama: "Siswa A", NIS: "R-001", NISN: "1234567890", KelasID: k.ID}, {Nama: "Siswa B", NIS: "R-002", NISN: "1234567891", KelasID: k.ID}}
	for i := range students {
		if err := s.db.Create(&students[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	mp := MataPelajaran{NamaMapel: "Bahasa Indonesia", KodeMapel: "BIND", IsActive: true}
	s.db.Create(&mp)
	s.db.Create(&KelasMapel{KelasID: k.ID, MapelID: mp.ID})
	return s, app, token, k, students, mp
}
func TestReportSubjectOrderAdminOnly(t *testing.T) {
	s, app, admin, k, students, _ := reportFixture(t)
	second := MataPelajaran{NamaMapel: "Matematika", KodeMapel: "MTK-URUT", IsActive: true}
	third := MataPelajaran{NamaMapel: "IPA", KodeMapel: "IPA-URUT", IsActive: true}
	wali := User{Username: "wali-urutan-rapor", Role: "guru", TutorID: k.WaliKelasID, IsActive: true}
	for _, subject := range []*MataPelajaran{&second, &third} {
		if err := s.db.Create(subject).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.db.Create(&KelasMapel{KelasID: k.ID, MapelID: subject.ID}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := s.db.Create(&wali).Error; err != nil {
		t.Fatal(err)
	}
	waliToken, err := s.token(wali, s.cfg.AccessSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	qs := "?kelasId=" + k.ID + "&semester=Ganjil"
	call := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		endpoint, extra, _ := strings.Cut(path, "&")
		url := "/api/rapor-sumatif/" + endpoint
		if endpoint != "global-subject-order" {
			url += qs
		}
		if extra != "" {
			url += "&" + extra
		}
		res, err := makeRequest(app, method, url, token, body, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s %s = %d want %d: %s (%v)", method, path, res.StatusCode, want, data, err)
		}
		return data
	}
	read := func(token string) (ReportPeriod, ReportConfig) {
		t.Helper()
		var state struct {
			Period ReportPeriod
			Config ReportConfig
		}
		if err := json.Unmarshal(call("GET", "period", token, nil, 200), &state); err != nil {
			t.Fatal(err)
		}
		return state.Period, state.Config
	}
	write := func(token string, revision int, cfg ReportConfig, want int) {
		t.Helper()
		call("PUT", "config", token, fiber.Map{"revision": revision, "config": cfg}, want)
	}
	period, config := read(waliToken)
	if len(config.Subjects) != 3 {
		t.Fatalf("expected three subjects: %+v", config.Subjects)
	}
	changed := config
	changed.Subjects = []ReportSubjectConfig{config.Subjects[1], config.Subjects[0], config.Subjects[2]}
	write(waliToken, period.Revision, changed, 403)
	write(admin, period.Revision, changed, 403)
	changed.Subjects = append([]ReportSubjectConfig(nil), config.Subjects...)
	changed.Subjects[0].Group = "pemberdayaan"
	write(waliToken, period.Revision, changed, 403)
	changed.Subjects = config.Subjects[:1]
	write(waliToken, period.Revision, changed, 403)
	if current, _ := read(admin); current.Revision != period.Revision {
		t.Fatal("rejected settings changed the period")
	}

	config.City = "Kota yang diisi wali kelas"
	write(waliToken, period.Revision, config, 200)
	period, config = read(admin)
	if config.City != "Kota yang diisi wali kelas" {
		t.Fatal("wali kelas could not save the remaining settings")
	}
	if err := s.db.First(&period, "id = ?", period.ID).Error; err != nil {
		t.Fatal(err)
	}

	score := 88.0
	oldRows := []ReportSubject{
		{ReportSubjectConfig: config.Subjects[0], Number: 1, Score: &score, Strength: "Deskripsi lama"},
		{ReportSubjectConfig: config.Subjects[1], Number: 2},
		{ReportSubjectConfig: config.Subjects[2], Number: 3},
		{ReportSubjectConfig: ReportSubjectConfig{MapelID: "legacy", Name: "Mapel historis", Group: "umum"}, Number: 4},
	}
	document := reportJSON(ReportDocument{Student: students[0], Config: config, Subjects: oldRows})
	record := ReportRecord{PeriodID: period.ID, StudentID: students[0].ID, Status: "final", Version: 1, Snapshot: document}
	if err := s.db.Create(&record).Error; err != nil {
		t.Fatal(err)
	}
	revision := ReportRevision{RecordID: record.ID, Version: record.Version, Snapshot: document}
	if err := s.db.Create(&revision).Error; err != nil {
		t.Fatal(err)
	}
	parent := OrangTua{NamaBapak: "Ayah"}
	if err := s.db.Create(&parent).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Model(&students[1]).Update("orang_tua_id", parent.ID).Error; err != nil {
		t.Fatal(err)
	}
	parentUser := User{Username: "orang-tua-urutan-rapor", Role: "orang_tua", OrangTuaID: &parent.ID, IsActive: true}
	if err := s.db.Create(&parentUser).Error; err != nil {
		t.Fatal(err)
	}
	parentToken, err := s.token(parentUser, s.cfg.AccessSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	published := ReportRecord{PeriodID: period.ID, StudentID: students[1].ID, Status: "published", Version: 1,
		Snapshot: reportJSON(ReportDocument{Student: students[1], Config: config, Subjects: oldRows})}
	if err := s.db.Create(&published).Error; err != nil {
		t.Fatal(err)
	}
	smallClass := Kelas{Jenjang: 2, NamaRombel: "Sedikit Mapel", PokjarID: k.PokjarID, TahunAjaranID: k.TahunAjaranID, WaliKelasID: k.WaliKelasID}
	if err := s.db.Create(&smallClass).Error; err != nil {
		t.Fatal(err)
	}
	smallStudent := PesertaDidik{Nama: "Siswa kelas kedua", NIS: "R-003", NISN: "1234567892", KelasID: smallClass.ID}
	if err := s.db.Create(&smallStudent).Error; err != nil {
		t.Fatal(err)
	}
	smallConfig := ReportConfig{Subjects: []ReportSubjectConfig{oldRows[1].ReportSubjectConfig, oldRows[2].ReportSubjectConfig}}
	for _, subject := range smallConfig.Subjects {
		if err := s.db.Create(&KelasMapel{KelasID: smallClass.ID, MapelID: subject.MapelID}).Error; err != nil {
			t.Fatal(err)
		}
	}
	smallPeriod := ReportPeriod{ReportScope: ReportScope{smallClass.ID, k.TahunAjaranID, "Genap"}, Revision: 1, Config: reportJSON(smallConfig)}
	if err := s.db.Create(&smallPeriod).Error; err != nil {
		t.Fatal(err)
	}
	smallRows := []ReportSubject{oldRows[1], oldRows[2]}
	smallRecord := ReportRecord{PeriodID: smallPeriod.ID, StudentID: smallStudent.ID, Status: "final", Version: 1,
		Snapshot: reportJSON(ReportDocument{Student: smallStudent, Class: smallClass, Config: smallConfig, Scope: smallPeriod.ReportScope, Subjects: smallRows})}
	if err := s.db.Create(&smallRecord).Error; err != nil {
		t.Fatal(err)
	}
	subjects := []fiber.Map{
		{"mapelId": oldRows[2].MapelID, "group": "umum"},
		{"mapelId": oldRows[1].MapelID, "group": "umum", "name": "Nama ini tidak boleh tersimpan"},
		{"mapelId": oldRows[0].MapelID, "group": "pemberdayaan"},
	}
	globalInput := fiber.Map{"revision": 0, "subjects": subjects}
	globalPath := "global-subject-order"
	printPath := "print&studentId=" + record.StudentID
	pageStream := regexp.MustCompile(`(?s)/Contents \d+ 0 R>>\nendobj\n\d+ 0 obj\n[^\n]+\nstream\n(.*?)\nendstream`)
	pages := func(pdf []byte) []byte {
		t.Helper()
		var contents []byte
		for _, match := range pageStream.FindAllSubmatch(pdf, -1) {
			contents = append(contents, match[1]...)
		}
		if len(contents) == 0 {
			t.Fatal("no pages in report PDF")
		}
		return contents
	}
	oldPDF := pages(call("GET", printPath, admin, nil, 200))
	oldClassPDF := pages(call("GET", "print", admin, nil, 200))
	printSmallClass := func() []byte {
		t.Helper()
		res, err := makeRequest(app, "GET", "/api/rapor-sumatif/print?kelasId="+smallClass.ID+"&semester=Genap", admin, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("small class PDF: status %d, error %v: %s", res.StatusCode, err, data)
		}
		return pages(data)
	}
	oldSmallPDF := printSmallClass()
	if order, err := s.reportPrintSubjectOrder(smallPeriod); err != nil || len(order) != 2 || order[0].MapelID != smallRows[0].MapelID {
		t.Fatalf("original class order should apply before enabling the global order: %+v (%v)", order, err)
	}
	write(admin, period.Revision, config, 409)
	call("GET", globalPath, waliToken, nil, 403)
	call("PUT", globalPath, waliToken, globalInput, 403)
	call("PUT", globalPath, admin, fiber.Map{"revision": 0, "subjects": []fiber.Map{subjects[0], subjects[0], subjects[2]}}, 400)
	call("PUT", globalPath, admin, globalInput, 200)
	call("PUT", globalPath, admin, globalInput, 409)
	newPDF := pages(call("GET", printPath, admin, nil, 200))
	versionPDF := pages(call("GET", printPath+"&version=1", admin, nil, 200))
	if bytes.Equal(oldPDF, newPDF) || bytes.Equal(oldClassPDF, pages(call("GET", "print", admin, nil, 200))) {
		t.Fatal("single-student or class PDF did not reflect the updated settings")
	}
	if !bytes.Equal(newPDF, versionPDF) {
		t.Fatal("printing a historic version did not use the updated settings")
	}
	if bytes.Equal(oldSmallPDF, printSmallClass()) {
		t.Fatal("the global order did not reach a different class and semester")
	}
	res, err := makeRequest(app, "GET", "/api/orang-tua/anak/"+published.StudentID+"/rapor-terbit/"+published.ID+"/print", parentToken, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	parentPDF, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 || !bytes.Equal(pages(parentPDF), pages(call("GET", "print&studentId="+published.StudentID, admin, nil, 200))) {
		t.Fatalf("parent and admin PDFs should match, status %d: %v", res.StatusCode, err)
	}
	var persistedPeriod ReportPeriod
	if err := s.db.First(&persistedPeriod, "id = ?", period.ID).Error; err != nil {
		t.Fatal(err)
	}
	if persistedPeriod.Revision != period.Revision || persistedPeriod.Config != period.Config {
		t.Fatal("global subject order changed the stored class settings")
	}
	order, err := s.reportPrintSubjectOrder(persistedPeriod)
	if err != nil || len(order) != 3 || order[1].Name != oldRows[1].Name {
		t.Fatalf("unexpected global settings: %+v (%v)", order, err)
	}
	rows := reportSubjectsForPDF(oldRows, order)
	if len(rows) != 4 || rows[0].MapelID != oldRows[2].MapelID || rows[0].Number != 1 || rows[1].MapelID != oldRows[1].MapelID || rows[1].Number != 2 || rows[2].MapelID != "legacy" || rows[2].Number != 3 || rows[3].MapelID != oldRows[0].MapelID || rows[3].Number != 4 || rows[3].Group != "pemberdayaan" || rows[3].Score != &score || rows[3].Strength != "Deskripsi lama" {
		t.Fatalf("unexpected printed subject rows: %+v", rows)
	}
	rows = reportSubjectsForPDF(smallRows, order)
	if len(rows) != 2 || rows[0].MapelID != smallRows[1].MapelID || rows[0].Number != 1 || rows[1].MapelID != smallRows[0].MapelID || rows[1].Number != 2 {
		t.Fatalf("global order inserted subjects or misnumbered rows in a class with fewer subjects: %+v", rows)
	}
	if err := s.db.First(&record, "id = ?", record.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.First(&revision, "id = ?", revision.ID).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != "final" || record.Version != 1 || record.Snapshot != document || revision.Snapshot != document || oldRows[0].Group != "umum" || oldRows[0].Number != 1 {
		t.Fatal("updating subject order changed the frozen report")
	}
}

func TestReportLifecycle(t *testing.T) {
	s, app, token, k, students, mp := reportFixture(t)
	qs := "?kelasId=" + k.ID + "&semester=Ganjil&tahunAjaranId=" + k.TahunAjaranID
	call := func(method, path string, body interface{}, status int) []byte {
		t.Helper()
		res, err := makeRequest(app, method, path, token, body, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Fatalf("%s %s = %d want %d: %s", method, path, res.StatusCode, status, data)
		}
		return data
	}
	var state struct {
		Period    ReportPeriod
		Config    ReportConfig
		CanManage bool
		CanInput  []string
	}
	json.Unmarshal(call("GET", "/api/rapor-sumatif/period"+qs, nil, 200), &state)
	if !state.CanManage || len(state.CanInput) != 1 || state.Period.ID != "" {
		t.Fatal("initial scope")
	}
	var grid struct {
		Period ReportPeriod
		CPs    []ReportCP
	}
	if err := s.db.Create(&ReportCPTemplate{TahunAjaranID: k.TahunAjaranID, Jenjang: k.Jenjang, Semester: "Ganjil", MapelID: mp.ID, Revision: 1, Definitions: reportJSON([]reportCPDefinition{{ID: "cp-membaca", Label: "membaca"}, {ID: "cp-menulis", Label: "menulis"}})}).Error; err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(call("GET", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, nil, 200), &grid)
	if len(grid.CPs) != 2 {
		t.Fatal("missing CP IDs")
	}
	v1, v2 := 84.5, 85.5
	scores := []ReportScore{{CPID: grid.CPs[0].ID, StudentID: students[0].ID, Value: &v1}, {CPID: grid.CPs[1].ID, StudentID: students[0].ID, Value: &v2}}
	json.Unmarshal(call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: grid.Period.Revision, CPs: grid.CPs, Scores: scores}, 200), &grid)
	for i := range scores {
		scores[i].CPID = grid.CPs[i].ID
	}
	call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: 0, CPs: grid.CPs}, 409)
	// Reject a score from another class and roll back the period's revision.
	call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: grid.Period.Revision, CPs: grid.CPs, Scores: []ReportScore{{CPID: grid.CPs[0].ID, StudentID: "other-student", Value: &v1}}}, 400)
	var p ReportPeriod
	s.db.First(&p, "id = ?", grid.Period.ID)
	if p.Revision != grid.Period.Revision {
		t.Fatal("failed request changed revision")
	}
	state.Config.Date = "2026-06-01"
	state.Config.Teacher = "Tutor Rapor"
	// Semester one is signed only by the parent and homeroom tutor.
	state.Config.Principal = ""
	json.Unmarshal(call("PUT", "/api/rapor-sumatif/config"+qs, fiber.Map{"revision": p.Revision, "config": state.Config}, 200), &p)
	// A valid manual description may exceed the original print box and must
	// remain eligible for review, finalisation and publication.
	json.Unmarshal(call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: p.Revision, CPs: grid.CPs, Narratives: []ReportNarrative{{StudentID: students[0].ID, Strength: strings.Repeat("Ananda mampu membaca dan memahami teks dengan baik. ", 30), Growth: "Terus berlatih menulis."}}}, 200), &grid)
	p = grid.Period
	docURL := "/api/rapor-sumatif/document/" + students[0].ID
	var result struct {
		Document ReportDocument
		Record   ReportRecord
		Period   ReportPeriod
	}
	json.Unmarshal(call("GET", docURL+qs, nil, 200), &result)
	if len(result.Document.Issues) > 0 || *result.Document.Subjects[0].Score != 85 {
		t.Fatalf("document issues: %v", result.Document.Issues)
	}
	printURL := "/api/rapor-sumatif/print" + qs
	if pdf := call("GET", printURL+"&studentId="+students[0].ID, nil, 200); !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatal("complete draft did not produce a PDF")
	}
	var checks []reportPrintCheck
	json.Unmarshal(call("GET", "/api/rapor-sumatif/print-readiness"+qs, nil, 200), &checks)
	if len(checks) != 2 || checks[0].StudentID != students[0].ID || len(checks[0].Issues) != 0 || len(checks[1].Issues) == 0 {
		t.Fatalf("wrong checklist for mixed readiness: %+v", checks)
	}
	call("GET", printURL, nil, 409)
	call("GET", printURL+"&kind=lengkap", nil, 409)
	call("GET", printURL+"&studentId="+students[1].ID, nil, 409)
	moved := PesertaDidik{Nama: "Siswa pindah", NIS: "R-003", KelasID: k.ID, Status: "pindah"}
	if err := s.db.Create(&moved).Error; err != nil {
		t.Fatal(err)
	}
	pageMarker := regexp.MustCompile(`/Type /Page\b`)
	for _, kind := range []string{"identitas", "cover"} {
		pdf := call("GET", printURL+"&kind="+kind, nil, 200)
		if !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pageMarker.FindAll(pdf, -1)) != len(students) {
			t.Fatalf("expected one %s page per student in the report roster", kind)
		}
	}
	status := func(next string, expected int) {
		data := call("POST", docURL+"/status"+qs, fiber.Map{"revision": p.Revision, "status": next}, expected)
		if expected == 200 {
			json.Unmarshal(data, &p)
		}
	}
	call("POST", "/api/rapor-sumatif/finalize-class"+qs, fiber.Map{"revision": p.Revision}, 409)
	var unchanged ReportPeriod
	s.db.First(&unchanged, "id = ?", p.ID)
	var premature int64
	s.db.Model(&ReportRevision{}).Count(&premature)
	if unchanged.Revision != p.Revision || premature != 0 {
		t.Fatal("failed class finalization changed existing reports")
	}
	status("final", 200)
	call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: p.Revision, CPs: grid.CPs, Scores: []ReportScore{{CPID: grid.CPs[0].ID, StudentID: students[0].ID}}}, 409)
	status("published", 200)
	// The report remains bound to its historical class after the student moves.
	s.db.Create(&RiwayatKelasPesertaDidik{PesertaDidikID: students[0].ID, KelasID: k.ID, TahunAjaranID: k.TahunAjaranID})
	s.db.Model(&PesertaDidik{}).Where("id = ?", students[0].ID).Update("nama", "Nama berubah")
	json.Unmarshal(call("GET", docURL+qs, nil, 200), &result)
	if result.Document.Student.Nama != "Siswa A" {
		t.Fatal("published snapshot changed")
	}
	status("draft", 400)
	json.Unmarshal(call("POST", docURL+"/status"+qs, fiber.Map{"revision": p.Revision, "status": "draft", "reason": "Koreksi tutor"}, 200), &p)
	narrative := ReportNarrative{StudentID: students[0].ID, Strength: "Mampu membaca lancar.", Growth: "Terus berlatih menulis."}
	json.Unmarshal(call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: p.Revision, CPs: grid.CPs, Narratives: []ReportNarrative{narrative}}, 200), &grid)
	p = grid.Period
	v1 = 80
	scores[0].Value = &v1
	json.Unmarshal(call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: p.Revision, CPs: grid.CPs, Scores: scores}, 200), &grid)
	p = grid.Period
	json.Unmarshal(call("GET", docURL+qs, nil, 200), &result)
	if !result.Document.Subjects[0].Stale {
		t.Fatal("manual description must be marked stale")
	}
	call("GET", printURL+"&studentId="+students[0].ID, nil, 409)
	for _, format := range []string{"xlsx", "pdf"} {
		data := call("GET", "/api/rapor-sumatif/leger"+qs+"&format="+format, nil, 200)
		if len(data) < 500 {
			t.Fatalf("empty %s export", format)
		}
	}
	call("GET", "/api/rapor-sumatif/period?kelasId="+k.ID+"&semester=bad", nil, 400)
	call("GET", "/api/rapor-sumatif/print"+qs+"&studentId="+students[0].ID+"&version=1", nil, 200)
	var revisions int64
	s.db.Model(&ReportRevision{}).Count(&revisions)
	if revisions != 1 {
		t.Fatalf("revision history lost: %d", revisions)
	}
	json.Unmarshal(call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: p.Revision, CPs: grid.CPs, Narratives: []ReportNarrative{narrative}}, 200), &grid)
	p = grid.Period
	status("ready", 200)
	status("final", 200)
	status("published", 200)
	s.db.Model(&ReportRevision{}).Count(&revisions)
	if revisions != 2 {
		t.Fatalf("revision history overwritten: %d", revisions)
	}
	// Finish the other student's draft in one class action, preserving the
	// published student's snapshot and both historical versions.
	var published ReportRecord
	s.db.Where("period_id = ? AND student_id = ?", p.ID, students[0].ID).First(&published)
	for i := range scores {
		scores[i].StudentID = students[1].ID
	}
	json.Unmarshal(call("PUT", "/api/rapor-sumatif/grid"+qs+"&mapelId="+mp.ID, reportGridInput{Revision: p.Revision, CPs: grid.CPs, Scores: scores}, 200), &grid)
	p = grid.Period
	if pdf := call("GET", printURL+"&kind=lengkap", nil, 200); !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatal("complete rombel did not produce a combined PDF before finalization")
	}
	var batch struct {
		Finalized int
		Period    ReportPeriod
	}
	json.Unmarshal(call("POST", "/api/rapor-sumatif/finalize-class"+qs, fiber.Map{"revision": p.Revision}, 200), &batch)
	if batch.Finalized != 1 {
		t.Fatalf("expected one new final report, got %d", batch.Finalized)
	}
	var preserved ReportRecord
	s.db.First(&preserved, "id = ?", published.ID)
	if preserved.Snapshot != published.Snapshot || preserved.Version != published.Version || preserved.Status != "published" {
		t.Fatal("class finalization changed published data")
	}
	json.Unmarshal(call("POST", "/api/rapor-sumatif/finalize-class"+qs, fiber.Map{"revision": batch.Period.Revision}, 200), &batch)
	if batch.Finalized != 0 {
		t.Fatal("repeated class finalization created duplicate versions")
	}
}

func TestReportImportTransaction(t *testing.T) {
	s, app, token, k, students, mp := reportFixture(t)
	qs := "?kelasId=" + k.ID + "&semester=Genap"
	if err := s.db.Model(&Semester{}).Where("tahun_ajaran_id = ? AND nama_semester = ?", k.TahunAjaranID, "Genap").Update("is_archived", true).Error; err != nil {
		t.Fatal(err)
	}
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "IDENTITAS PD")
	f.NewSheet("1 BIND")
	f.NewSheet("CATATAN & PRESENSI")
	f.SetCellValue("IDENTITAS PD", "B4", students[0].Nama)
	f.SetCellValue("IDENTITAS PD", "D4", students[0].NIS)
	f.SetCellValue("IDENTITAS PD", "E4", students[0].NISN)
	f.SetCellValue("1 BIND", "A2", mp.NamaMapel)
	f.SetCellValue("1 BIND", "F6", "Membaca")
	f.SetCellValue("1 BIND", "C7", students[0].NIS)
	f.SetCellValue("1 BIND", "D7", students[0].NISN)
	f.SetCellValue("1 BIND", "F7", 0)
	f.SetCellValue("CATATAN & PRESENSI", "F4", 2)
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	preview := func(status int) []byte {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, _ := writer.CreateFormFile("file", "rapor.xlsm")
		part.Write(buf.Bytes())
		writer.Close()
		req := httptest.NewRequest("POST", "/api/rapor-sumatif/import/preview"+qs, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		res, e := app.Test(req, -1)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Fatalf("preview %d: %s", res.StatusCode, data)
		}
		return data
	}
	var v struct {
		ID      string
		Preview reportImportPayload
	}
	json.Unmarshal(preview(200), &v)
	if v.Preview.Students[0].StudentID != students[0].ID {
		t.Fatal("NIS/NISN match failed")
	}
	var count int64
	s.db.Model(&ReportScore{}).Count(&count)
	if count != 0 {
		t.Fatal("preview saved academic data")
	}
	body := fiber.Map{"revision": 0, "students": map[int]string{4: students[0].ID}, "subjects": map[string]string{"1 BIND": mp.ID}}
	res, err := makeRequest(app, "POST", "/api/rapor-sumatif/import/"+v.ID+"/confirm"+qs, token, body, "")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("confirm %d: %s", res.StatusCode, data)
	}
	var score ReportScore
	s.db.First(&score)
	if score.Value == nil || *score.Value != 0 {
		t.Fatal("zero imported as blank")
	}
	preview(409)
}

func TestReportReferenceWorkbook(t *testing.T) {
	path := os.Getenv("RAPOR_REFERENCE_WORKBOOK")
	if path == "" {
		t.Skip("reference workbook not provided")
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, app, token, k, _, _ := reportFixture(t)
	if err := s.db.Model(&Semester{}).Where("tahun_ajaran_id = ? AND nama_semester = ?", k.TahunAjaranID, "Genap").Update("is_archived", true).Error; err != nil {
		t.Fatal(err)
	}
	value := func(sheet, cell string) string { v, _ := f.GetCellValue(sheet, cell); return strings.TrimSpace(v) }
	year := value("CETAK RAPOR", "AA14")
	if err = s.db.Model(&TahunAjaran{}).Where("id = ?", k.TahunAjaranID).Update("nama_tahun_ajaran", year).Error; err != nil {
		t.Fatal(err)
	}
	for row := 4; row <= 1000; row++ {
		name := value("IDENTITAS PD", fmt.Sprintf("B%d", row))
		if name == "" {
			continue
		}
		pd := PesertaDidik{Nama: name, NIS: value("IDENTITAS PD", fmt.Sprintf("D%d", row)), NISN: value("IDENTITAS PD", fmt.Sprintf("E%d", row)), KelasID: k.ID}
		if err = s.db.Create(&pd).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, sheet := range f.GetSheetList() {
		if strings.HasPrefix(sheet, "CETAK") || sheet == "IDENTITAS PD" || sheet == "LEGER" || sheet == "CATATAN & PRESENSI" {
			continue
		}
		name := value(sheet, "A2")
		if name == "" {
			continue
		}
		var mp MataPelajaran
		if s.db.Where("nama_mapel = ?", name).First(&mp).Error != nil {
			mp = MataPelajaran{NamaMapel: name, IsActive: true}
			if err = s.db.Create(&mp).Error; err != nil {
				t.Fatal(err)
			}
		}
		var n int64
		s.db.Model(&KelasMapel{}).Where("kelas_id = ? AND mapel_id = ?", k.ID, mp.ID).Count(&n)
		if n == 0 {
			s.db.Create(&KelasMapel{KelasID: k.ID, MapelID: mp.ID})
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", "reference.xlsm")
	part.Write(data)
	writer.Close()
	req := httptest.NewRequest("POST", "/api/rapor-sumatif/import/preview?kelasId="+k.ID+"&semester=Genap", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var result struct {
		ID      string
		Preview reportImportPayload
	}
	if err = json.NewDecoder(res.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || len(result.Preview.Students) != 20 || len(result.Preview.Subjects) != 10 || len(result.Preview.Issues) > 0 {
		t.Fatalf("reference contract: status=%d students=%d subjects=%d issues=%v", res.StatusCode, len(result.Preview.Students), len(result.Preview.Subjects), result.Preview.Issues)
	}
	for _, mp := range result.Preview.Subjects {
		if len(mp.Issues) > 0 {
			t.Fatalf("%s: %v", mp.Sheet, mp.Issues)
		}
	}
	confirmed, err := makeRequest(app, "POST", "/api/rapor-sumatif/import/"+result.ID+"/confirm?kelasId="+k.ID+"&semester=Genap", token, fiber.Map{"revision": 0}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer confirmed.Body.Close()
	if confirmed.StatusCode != 200 {
		data, _ := io.ReadAll(confirmed.Body)
		t.Fatalf("reference confirmation %d: %s", confirmed.StatusCode, data)
	}
	var imported ReportPeriod
	s.db.Where("kelas_id = ? AND semester = ?", k.ID, "Genap").First(&imported)
	var printConfig ReportConfig
	reportDecode(imported.Config, &printConfig)
	if printConfig.Date != "2026-06-01" || printConfig.Teacher != value("CETAK RAPOR", "T68") || printConfig.Subjects[0].Name != value("1 PAI", "A2") {
		t.Fatal("historical print settings/order not preserved")
	}
}

func TestReportPDFLayout(t *testing.T) {
	d := ReportDocument{Student: PesertaDidik{Nama: "Siswa Contoh", NIS: "001", NISN: "1234567890"}, Class: Kelas{Jenjang: 1, TahunAjaran: TahunAjaran{NamaTahunAjaran: "2025/2026"}}, Scope: ReportScope{Semester: "Genap"}, Config: ReportConfig{Program: "PAKET A", Phase: "A", Date: "2026-06-01", City: "Purbalingga", Teacher: "Tutor Contoh, S.Pd.", Principal: "Kepala PKBM", TeacherNIP: "-", PrincipalNIP: "-"}, Details: ReportDetails{Promotion: "naik", NextClass: "II (Dua)", Note: "Terus semangat belajar dan pertahankan kebiasaan baik."}}
	names := []string{"Pendidikan Agama dan Budi Pekerti", "Pendidikan Pancasila", "Bahasa Indonesia", "Matematika", "Pendidikan Jasmani, Olahraga dan Kesehatan", "Seni dan Budaya", "Muatan Lokal (Bahasa Arab)", "Muatan Lokal (Baca Tulis Al-Qur'an)", "Pemberdayaan", "Keterampilan"}
	for i, name := range names {
		v := 85.0
		group := "umum"
		if i > 7 {
			group = "pemberdayaan"
		}
		d.Subjects = append(d.Subjects, ReportSubject{ReportSubjectConfig: ReportSubjectConfig{MapelID: fmt.Sprint(i), Name: name, Group: group}, Score: &v, Strength: "Ananda menunjukkan penguasaan yang sangat baik dalam hal membaca dan memahami materi.", Growth: "Perlu bimbingan dan pendampingan lebih lanjut dalam hal menerapkan materi secara mandiri.", Complete: true})
	}
	app := fiber.New()
	app.Get("/pdf", func(c *fiber.Ctx) error { return reportSendPDF(c, []ReportDocument{d}, "lengkap", "2026-06-01", nil) })
	res, err := app.Test(httptest.NewRequest("GET", "/pdf", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("PDF failed: %d %s", res.StatusCode, data[:min(300, len(data))])
	}
	if directory := os.Getenv("RAPOR_QA_OUTPUT"); directory != "" {
		if err = os.MkdirAll(directory, 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(directory, "rapor-app.pdf"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	pages := regexp.MustCompile(`/Type /Page\b`)
	if got := len(pages.FindAll(data, -1)); got != 5 {
		t.Fatalf("bundle with combined signatures has %d pages, want 5", got)
	}
	for _, name := range []string{"Ilmu Pengetahuan Alam", "Ilmu Pengetahuan Sosial", "Bahasa Inggris", "Proyek Pemberdayaan"} {
		value := 86.0
		group := "umum"
		if name == "Proyek Pemberdayaan" {
			group = "pemberdayaan"
		}
		d.Subjects = append(d.Subjects, ReportSubject{ReportSubjectConfig: ReportSubjectConfig{MapelID: name, Name: name, Group: group}, Score: &value, Strength: "Ananda memahami dan menerapkan materi.", Growth: "Terus berlatih secara mandiri.", Complete: true})
	}
	d.Class.Jenjang = 7
	d.Config.Program = "PAKET B"
	d.Config.Phase = "D"
	res, err = app.Test(httptest.NewRequest("GET", "/pdf", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	upper, _ := io.ReadAll(res.Body)
	upperPages := len(pages.FindAll(upper, -1))
	if upperPages != 5 {
		t.Fatalf("upper class bundle has %d pages, want 5", upperPages)
	}
	// Legacy documents may contain empty subject slots. They must not create
	// table rows or extra pages when printed as finalized reports.
	d.Subjects = append(d.Subjects, make([]ReportSubject, 30)...)
	legacy, err := app.Test(httptest.NewRequest("GET", "/pdf", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	legacyPDF, err := io.ReadAll(legacy.Body)
	legacy.Body.Close()
	if err != nil || legacy.StatusCode != 200 || len(pages.FindAll(legacyPDF, -1)) != upperPages {
		t.Fatal("empty legacy subject slots created extra PDF rows or pages")
	}
	if directory := os.Getenv("RAPOR_QA_OUTPUT"); directory != "" {
		if err = os.WriteFile(filepath.Join(directory, "rapor-upper.pdf"), upper, 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportRosterTransfer(t *testing.T) {
	s, _, _, old, students, _ := reportFixture(t)
	id := students[0].ID
	next := Kelas{Jenjang: old.Jenjang, NamaRombel: "Transfer", PokjarID: old.PokjarID, TahunAjaranID: old.TahunAjaranID}
	year := TahunAjaran{NamaTahunAjaran: "Next"}
	for _, row := range []any{&next, &year} {
		if err := s.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	later := Kelas{Jenjang: 2, NamaRombel: "Later", PokjarID: old.PokjarID, TahunAjaranID: year.ID}
	if err := s.db.Create(&later).Error; err != nil {
		t.Fatal(err)
	}
	for i, k := range []Kelas{old, next} {
		h := RiwayatKelasPesertaDidik{Base: Base{CreatedAt: time.Now().Add(time.Duration(i) * time.Hour)}, PesertaDidikID: id, KelasID: k.ID, TahunAjaranID: old.TahunAjaranID}
		if err := s.db.Create(&h).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, current := range []Kelas{next, later} {
		if err := s.db.Model(&PesertaDidik{}).Where("id = ?", id).Update("kelas_id", current.ID).Error; err != nil {
			t.Fatal(err)
		}
		for _, k := range []Kelas{old, next, later} {
			rows, err := s.reportRoster(s.db, k)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, row := range rows {
				if row.ID == id {
					found = true
				}
			}
			if found != (k.ID == next.ID || k.ID == current.ID) {
				t.Fatalf("current %s, roster %s: found=%v", current.NamaRombel, k.NamaRombel, found)
			}
		}
	}
}
