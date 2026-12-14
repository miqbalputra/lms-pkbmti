package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestReportStudentIdentity(t *testing.T) {
	s, app, admin, class, students, subject := reportFixture(t)
	student := students[0]
	wali := User{Username: "wali-identitas", Role: "guru", TutorID: class.WaliKelasID, IsActive: true}
	tutor := Tutor{Nama: "Tutor Mapel Identitas"}
	if err := s.db.Create(&tutor).Error; err != nil {
		t.Fatal(err)
	}
	subjectTeacher := User{Username: "mapel-identitas", Role: "guru", TutorID: &tutor.ID, IsActive: true}
	principal := User{Username: "kepala-identitas", Role: "kepala_sekolah", IsActive: true}
	tokens := map[string]string{}
	for _, user := range []*User{&wali, &subjectTeacher, &principal} {
		if err := s.db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
		token, err := s.token(*user, s.cfg.AccessSecret, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		tokens[user.Username] = token
	}
	if err := s.db.Create(&PenugasanGuruMapel{TutorID: tutor.ID, KelasID: class.ID, MapelID: subject.ID}).Error; err != nil {
		t.Fatal(err)
	}

	period := ReportPeriod{ReportScope: ReportScope{class.ID, class.TahunAjaranID, "Ganjil"}, Config: reportJSON(ReportConfig{City: "Purbalingga", Date: "2026-12-18", Principal: defaultReportPrincipal})}
	if err := s.db.Create(&period).Error; err != nil {
		t.Fatal(err)
	}
	legacy := ReportRecord{PeriodID: period.ID, StudentID: student.ID, Status: "draft",
		Details: reportJSON(ReportDetails{Identity: map[string]string{"father": "Nama Lama", "admissionClass": "I (Satu)", "birthPlace": "0"}})}
	if err := s.db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/peserta-didik/" + student.ID + "/identitas-rapor"
	call := func(method, url, token string, input interface{}, want int) []byte {
		t.Helper()
		res, err := makeRequest(app, method, url, token, input, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s %s = %d want %d: %s (%v)", method, url, res.StatusCode, want, body, err)
		}
		return body
	}
	printClass := "/api/rapor-sumatif/print?kelasId=" + class.ID + "&semester=Ganjil&kind="
	for _, token := range []string{admin, tokens[wali.Username]} {
		pdf := call("GET", printClass+"label-map", token, nil, 200)
		if !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(regexp.MustCompile(`/Type /Page\b`).FindAll(pdf, -1)) != 1 {
			t.Fatal("expected one sheet of folder labels")
		}
	}
	call("GET", printClass+"label-map", tokens[subjectTeacher.Username], nil, 403)
	call("GET", printClass+"label-map", tokens[principal.Username], nil, 403)
	call("GET", printClass+"lengkap", tokens[wali.Username], nil, 409)
	for _, kind := range []string{"cover", "identitas"} {
		pdf := call("GET", printClass+kind, tokens[wali.Username], nil, 200)
		if !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(regexp.MustCompile(`/Type /Page\b`).FindAll(pdf, -1)) != len(students) {
			t.Fatalf("expected one %s page per student for wali kelas", kind)
		}
		call("GET", printClass+kind, tokens[subjectTeacher.Username], nil, 403)
		call("GET", printClass+kind, tokens[principal.Username], nil, 409)
	}
	type state struct {
		Fields                    map[string]string
		CanEdit, CanEditAdmission bool
		Revision                  int
		PrincipalSignature        string
		PrincipalStampHeightMM    float64 `json:"principalStampHeightMm"`
		Date                      string
	}
	read := func(token string) state {
		t.Helper()
		var got state
		if err := json.Unmarshal(call("GET", path, token, nil, 200), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	edit := func(token string, revision int, fields map[string]string, want int) {
		t.Helper()
		call("PUT", path, token, fiber.Map{"revision": revision, "fields": fields}, want)
	}
	waliToken := tokens[wali.Username]
	got := read(waliToken)
	if !got.CanEdit || !got.CanEditAdmission || got.Fields["father"] != "Nama Lama" || got.Fields["admissionClass"] != "1" || got.Fields["birthPlace"] != "" {
		t.Fatalf("unexpected wali identity: %+v", got)
	}
	if !validSignature(got.PrincipalSignature) || got.PrincipalSignature != defaultIdentitySignature() {
		t.Fatal("identity preview does not use the supplied signature and stamp")
	}
	if got.PrincipalStampHeightMM != 40 {
		t.Fatalf("identity stamp height = %v mm, want 40 mm", got.PrincipalStampHeightMM)
	}
	if got.Date != "" {
		t.Fatalf("identity used a date before an admin set one: %q", got.Date)
	}
	settingsPath := "/api/rapor-sumatif/identity-settings"
	call("GET", settingsPath, waliToken, nil, 403)
	call("PUT", settingsPath, waliToken, fiber.Map{"date": "2026-12-03"}, 403)
	call("PUT", settingsPath, admin, fiber.Map{"date": "2026-02-30"}, 400)
	call("PUT", settingsPath, admin, fiber.Map{"date": "2026-12-03"}, 200)
	call("PUT", settingsPath, admin, fiber.Map{"date": "2026-12-04"}, 200)
	if date := read(waliToken).Date; date != "4 Desember 2026" {
		t.Fatalf("wali identity date = %q", date)
	}
	otherClass := Kelas{Jenjang: 2, NamaRombel: "R", PokjarID: class.PokjarID, TahunAjaranID: class.TahunAjaranID}
	if err := s.db.Create(&otherClass).Error; err != nil {
		t.Fatal(err)
	}
	otherStudent := PesertaDidik{Nama: "Siswa Kelas Lain", KelasID: otherClass.ID, NIS: "R-IDENTITAS-2"}
	if err := s.db.Create(&otherStudent).Error; err != nil {
		t.Fatal(err)
	}
	var other state
	if err := json.Unmarshal(call("GET", "/api/peserta-didik/"+otherStudent.ID+"/identitas-rapor", admin, nil, 200), &other); err != nil || other.Date != "4 Desember 2026" {
		t.Fatalf("different class identity date = %q, error = %v", other.Date, err)
	}
	if got := read(tokens[principal.Username]); got.CanEdit || got.CanEditAdmission {
		t.Fatalf("principal can edit: %+v", got)
	}
	call("GET", path, tokens[subjectTeacher.Username], nil, 403)
	call("GET", path+"?format=pdf", tokens[subjectTeacher.Username], nil, 403)
	edit(tokens[principal.Username], 0, map[string]string{"father": "Tidak boleh"}, 403)
	edit(tokens[subjectTeacher.Username], 0, map[string]string{"admissionStatus": "Pindahan", "admissionYear": "2025"}, 403)
	edit(waliToken, 0, map[string]string{"admissionStatus": "Pindah"}, 400)
	edit(waliToken, 0, map[string]string{"admissionYear": "25/26"}, 400)
	edit(waliToken, 0, map[string]string{"birthDate": "2019-02-30"}, 400)
	edit(waliToken, 0, map[string]string{"phone": "nomor tidak valid"}, 400)
	edit(waliToken, 0, map[string]string{"admissionClass": "13"}, 400)
	edit(waliToken, 0, map[string]string{"admissionClass": "2", "admissionStatus": "Pindahan", "admissionYear": "2025"}, 200)
	edit(waliToken, 0, map[string]string{"birthPlace": "Tertimpa"}, 409)
	edit(waliToken, 1, map[string]string{"birthPlace": "Banjarnegara", "birthDate": "2019-05-15", "gender": "Perempuan", "phone": "081234567890/085123456789", "father": ""}, 200)

	got = read(admin)
	if got.Revision != 2 || got.Fields["gender"] != "Perempuan" || got.Fields["phone"] != "081234567890 / 085123456789" || got.Fields["admissionClass"] != "2" || got.Fields["admissionYear"] != "2025" || got.Fields["father"] != "" {
		t.Fatalf("unexpected persisted identity: %+v", got)
	}
	docPath := "/api/rapor-sumatif/document/" + student.ID + "?kelasId=" + class.ID
	call("PUT", docPath+"&semester=Ganjil", waliToken,
		fiber.Map{"revision": 0, "details": ReportDetails{Identity: map[string]string{"admissionStatus": "Siswa Baru"}}}, 400)
	var draft struct{ Document ReportDocument }
	if err := json.Unmarshal(call("GET", docPath+"&semester=Genap", waliToken, nil, 200), &draft); err != nil {
		t.Fatal(err)
	}
	if fields := draft.Document.Details.Identity; fields["birthPlace"] != "Banjarnegara" || fields["admissionStatus"] != "Pindahan" {
		t.Fatalf("identity missing from next semester: %v", fields)
	}

	snapshot, _, err := s.buildReport(s.db, class, period, student.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.db.Model(&legacy).Updates(map[string]interface{}{"status": "final", "snapshot": reportJSON(snapshot)}).Error; err != nil {
		t.Fatal(err)
	}
	edit(waliToken, 2, map[string]string{"birthPlace": "Purbalingga"}, 200)
	final, _, err := s.buildReport(s.db, class, period, student.ID)
	if err != nil || final.Details.Identity["birthPlace"] != "Banjarnegara" || final.Config.Date != "2026-12-18" {
		t.Fatalf("final snapshot changed: %v, date = %q, error = %v", final.Details.Identity, final.Config.Date, err)
	}
	for _, kind := range []string{"identitas", "lengkap", "rapor"} {
		docs, _, err := s.reportPrintDocuments(class, period, student.ID, kind)
		want := "Purbalingga"
		if kind == "rapor" {
			want = "Banjarnegara"
		}
		if err != nil || len(docs) != 1 || docs[0].Details.Identity["birthPlace"] != want {
			t.Fatalf("%s: expected identity from %s, count %d, error %v", kind, want, len(docs), err)
		}
	}
	pdf := call("GET", path+"?format=pdf", waliToken, nil, 200)
	a4 := regexp.MustCompile(`/MediaBox\s*\[0(?:\.0+)?\s+0(?:\.0+)?\s+595\.28\s+841\.89\]`)
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !a4.Match(pdf) || bytes.Count(pdf, []byte("/Type /Page\n")) != 1 {
		t.Fatal("identity is not a one-page A4 PDF")
	}
	if !bytes.Contains(pdf, []byte("/Subtype /Image")) {
		t.Fatal("identity PDF does not contain the principal signature")
	}
	if directory := os.Getenv("RAPOR_QA_OUTPUT"); directory != "" {
		if err := os.MkdirAll(directory, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "identitas-a4.pdf"), pdf, 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportFolderLabels(t *testing.T) {
	names := []string{"Alya Putri", "Rizki Ramadhan", "Dewi", "Ahmad Nur Hidayat", "Rani Kusuma Dewi", "Farhan Muhammad Abdurrahman Pratama", "Syifa Nur Azzahra", "Zahra", "Dimas", "Aditya Putra", "Hana Safitri", "Fajar Nugraha", "Nur Aini", "Ilham Maulana"}
	students := make([]PesertaDidik, len(names))
	for i, name := range names {
		students[i] = PesertaDidik{Nama: name, NIS: fmt.Sprintf("%03d", i+1), NISN: fmt.Sprintf("%010d", 12345678+i)}
	}
	p := reportFolderLabels(students)
	if p.PageNo() != 1 || p.Error() != nil {
		t.Fatal("expected 14 labels on one sheet", p.Error())
	}
	if next := reportFolderLabels(append(students, students[0])); next.PageNo() != 2 || next.Error() != nil {
		t.Fatal("expected label 15 on a new sheet", next.Error())
	}
	if path := os.Getenv("RAPOR_LABEL_TEST_PDF"); path != "" {
		if err := p.OutputFileAndClose(path); err != nil {
			t.Fatal(err)
		}
	}
}
