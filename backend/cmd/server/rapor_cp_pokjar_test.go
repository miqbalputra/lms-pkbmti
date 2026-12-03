package main

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestReportCPPokjarIsolationAndOldData(t *testing.T) {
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
	pokjarA := Pokjar{NamaPokjar: "CP Binaan A", Tipe: "binaan"}
	pokjarB := Pokjar{NamaPokjar: "CP Binaan B", Tipe: "binaan"}
	create(&pokjarA)
	create(&pokjarB)
	class := func(pokjar Pokjar, rombel string) Kelas {
		row := Kelas{PokjarID: pokjar.ID, TahunAjaranID: center.TahunAjaranID, Jenjang: center.Jenjang, NamaRombel: rombel}
		create(&row)
		create(&KelasMapel{KelasID: row.ID, MapelID: subject.ID})
		return row
	}
	a, oldA, b := class(pokjarA, "A"), class(pokjarA, "L"), class(pokjarB, "B")
	lockedOld := class(pokjarA, "K")
	teacher := func(k Kelas, name string) (User, string) {
		tutor := Tutor{Nama: name}
		create(&tutor)
		user := User{Username: name, Role: "guru", IsActive: true, TutorID: &tutor.ID}
		create(&user)
		create(&PenugasanGuruMapel{TutorID: tutor.ID, KelasID: k.ID, MapelID: subject.ID})
		token, err := s.token(user, s.cfg.AccessSecret, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return user, token
	}
	sharedUser, sharedToken := teacher(center, "guru-pusat")
	userA, tokenA := teacher(a, "guru-pokjar-a")
	userB, tokenB := teacher(b, "guru-pokjar-b")
	replacement, replacementToken := teacher(a, "guru-pokjar-a-baru")
	oldStudent := PesertaDidik{Nama: "Siswa lama", NIS: "CP-L", NISN: "CP-L", KelasID: oldA.ID}
	newStudent := PesertaDidik{Nama: "Siswa baru", NIS: "CP-A", NISN: "CP-A", KelasID: a.ID}
	create(&oldStudent)
	create(&newStudent)
	create(&ReportCPSubjectAssignment{TahunAjaranID: center.TahunAjaranID, Jenjang: center.Jenjang, MapelID: subject.ID, UserID: sharedUser.ID})
	centerDefs := []reportCPDefinition{{ID: "pusat-cp", Label: "membaca modul pusat"}}
	for _, semester := range []string{"Ganjil", "Genap"} {
		create(&ReportCPTemplate{TahunAjaranID: center.TahunAjaranID, Jenjang: center.Jenjang, Semester: semester, MapelID: subject.ID, Revision: 1, Definitions: reportJSON(centerDefs)})
	}
	oldPeriod := ReportPeriod{ReportScope: ReportScope{oldA.ID, center.TahunAjaranID, "Ganjil"}, Revision: 12}
	create(&oldPeriod)
	oldCP := ReportCP{PeriodID: oldPeriod.ID, MapelID: subject.ID, Label: centerDefs[0].Label, SharedCPID: centerDefs[0].ID, Urutan: 1}
	create(&oldCP)
	zero := 0.0
	create(&ReportScore{CPID: oldCP.ID, StudentID: oldStudent.ID, Value: &zero})
	create(&ReportNarrative{PeriodID: oldPeriod.ID, MapelID: subject.ID, StudentID: oldStudent.ID, Strength: "deskripsi lama", ReviewedRevision: oldPeriod.Revision})
	frozen := ReportRecord{PeriodID: oldPeriod.ID, StudentID: oldStudent.ID, Status: "published", Version: 1, Snapshot: reportJSON(ReportDocument{Subjects: []ReportSubject{{ReportSubjectConfig: ReportSubjectConfig{MapelID: subject.ID}, Strength: "rapor terbit lama"}}})}
	create(&frozen)
	base := "/api/rapor-sumatif"
	query := "?tahunAjaranId=" + center.TahunAjaranID + "&mapelId=" + subject.ID
	assign := base + "/cp-assignments/1" + query + "&semester=Ganjil&pokjarId="
	shared := base + "/cp-templates/1" + query + "&semester=Ganjil"
	template := shared + "&pokjarId="
	scope := func(k Kelas, semester string) string { return query + "&kelasId=" + k.ID + "&semester=" + semester }
	call := func(method, path, token string, data interface{}, status int, out interface{}) {
		t.Helper()
		res, err := makeRequest(app, method, path, token, data, "")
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
	type gridResult struct {
		Period      ReportPeriod
		CPs         []ReportCP
		Scores      []ReportScore
		Narratives  []ReportNarrative
		CPSource    string
		CPTeacher   string
		CPPokjarID  string
		CPProtected bool
	}
	grid := func(k Kelas, semester string) gridResult {
		t.Helper()
		var out gridResult
		call("GET", base+"/grid"+scope(k, semester), admin, nil, 200, &out)
		return out
	}
	assignUser := func(pokjar Pokjar, token, userID string, status int) {
		t.Helper()
		call("PUT", assign+pokjar.ID, token, fiber.Map{"userId": userID}, status, nil)
	}
	assignUser(pusat, admin, sharedUser.ID, 400)
	assignUser(pokjarA, admin, sharedUser.ID, 400)
	assignUser(pokjarA, tokenA, userA.ID, 403)
	call("PUT", base+"/excel-lock"+scope(lockedOld, "Ganjil"), admin, fiber.Map{"revision": 0, "locked": true}, 200, nil)
	assignUser(pokjarA, admin, userA.ID, 200)
	assignUser(pokjarB, admin, userB.ID, 200)
	if g := grid(lockedOld, "Ganjil"); !g.CPProtected || g.CPSource != "shared" || g.Period.Revision != 1 {
		t.Fatalf("activating a custom set altered a locked shared grid: %+v", g)
	}
	call("PUT", base+"/excel-lock"+scope(lockedOld, "Ganjil"), admin, fiber.Map{"revision": 1, "locked": false}, 200, nil)
	if g := grid(lockedOld, "Ganjil"); !g.CPProtected || g.CPSource != "shared" {
		t.Fatalf("unlocking the old grid changed its source: %+v", g)
	}
	if g := grid(a, "Ganjil"); g.CPSource != "pending" || g.CPTeacher != "guru-pokjar-a" || g.CPPokjarID != pokjarA.ID || len(g.CPs) != 0 {
		t.Fatalf("pending Pokjar scope: %+v", g)
	}
	if g := grid(a, "Genap"); g.CPSource != "shared" || len(g.CPs) != 1 || g.CPs[0].ID != centerDefs[0].ID {
		t.Fatalf("Ganjil assignment reached Genap: %+v", g)
	}
	if g := grid(oldA, "Ganjil"); !g.CPProtected || g.CPSource != "shared" || g.Period.Revision != 12 || len(g.CPs) != 1 || g.CPs[0].ID != oldCP.ID || len(g.Scores) != 1 || *g.Scores[0].Value != 0 || g.Narratives[0].Strength != "rapor terbit lama" {
		t.Fatalf("old data changed by assignment: %+v", g)
	}
	var menus struct{ Pokjars []reportCPPokjarMenu }
	call("GET", base+"/cp-assignments", tokenA, nil, 200, &menus)
	if len(menus.Pokjars) != 1 || menus.Pokjars[0].ID != pokjarA.ID || len(menus.Pokjars[0].Grades) != 1 || len(menus.Pokjars[0].Grades[0].PokjarOwners) != 1 {
		t.Fatalf("teacher menu crosses assignment boundaries: %+v", menus)
	}
	call("GET", template+pokjarA.ID, sharedToken, nil, 403, nil)
	call("GET", template+pokjarA.ID, tokenB, nil, 403, nil)
	call("PUT", template+pokjarA.ID, tokenA, reportCPTemplateInput{CPs: centerDefs}, 400, nil)
	var cpA, cpB reportCPTemplateInput
	call("PUT", template+pokjarA.ID, tokenA, reportCPTemplateInput{CPs: []reportCPDefinition{{Label: "Membaca modul A"}}}, 200, &cpA)
	call("PUT", template+pokjarB.ID, tokenB, reportCPTemplateInput{CPs: []reportCPDefinition{{Label: "Membaca modul B"}}}, 200, &cpB)
	if cpA.CPs[0].ID == cpB.CPs[0].ID || cpA.CPs[0].ID == centerDefs[0].ID {
		t.Fatal("CP definitions reuse IDs across scopes")
	}
	if g := grid(center, "Ganjil"); g.CPSource != "shared" || g.CPs[0].ID != centerDefs[0].ID {
		t.Fatalf("center inherited Pokjar CP: %+v", g)
	}
	if g := grid(b, "Ganjil"); g.CPSource != "pokjar" || g.CPs[0].ID != cpB.CPs[0].ID {
		t.Fatalf("Pokjar B inherited a different set: %+v", g)
	}
	if g := grid(oldA, "Ganjil"); g.Period.Revision != 12 || g.CPs[0].ID != oldCP.ID {
		t.Fatalf("Pokjar template edit altered the old period: %+v", g)
	}
	ga := grid(a, "Ganjil")
	value := 87.0
	call("PUT", base+"/grid"+scope(a, "Ganjil"), tokenA, reportGridInput{Revision: ga.Period.Revision, CPs: ga.CPs,
		Scores:     []ReportScore{{CPID: ga.CPs[0].ID, StudentID: newStudent.ID, Value: &value}},
		Narratives: []ReportNarrative{{StudentID: newStudent.ID, Strength: "deskripsi Pokjar"}}}, 200, nil)
	ga = grid(a, "Ganjil")
	if ga.CPSource != "pokjar" || ga.CPs[0].ID == cpA.CPs[0].ID || len(ga.Scores) != 1 || *ga.Scores[0].Value != value {
		t.Fatalf("saving the first score changed the CP source: %+v", ga)
	}
	call("PUT", template+pokjarA.ID, tokenA, reportCPTemplateInput{Revision: cpA.Revision, CPs: []reportCPDefinition{{Label: "Pengganti CP bernilai"}}}, 409, nil)
	call("PUT", base+"/excel-lock"+scope(a, "Ganjil"), admin, fiber.Map{"revision": ga.Period.Revision, "locked": true}, 200, nil)
	ga = grid(a, "Ganjil")
	cpA.CPs[0].Label = "membaca modul A lanjutan"
	call("PUT", template+pokjarA.ID, tokenA, cpA, 409, nil)
	centerDefs[0].Label = "membaca versi pusat"
	call("PUT", shared, sharedToken, reportCPTemplateInput{Revision: 1, CPs: centerDefs}, 200, nil)
	if g := grid(a, "Ganjil"); g.Period.Revision != ga.Period.Revision || g.CPs[0].Label != ga.CPs[0].Label || g.Narratives[0].ReviewedRevision != ga.Narratives[0].ReviewedRevision {
		t.Fatalf("shared edits reached the locked Pokjar period: %+v", g)
	}
	call("PUT", base+"/excel-lock"+scope(a, "Ganjil"), admin, fiber.Map{"revision": ga.Period.Revision, "locked": false}, 200, nil)
	assignUser(pokjarA, admin, replacement.ID, 200)
	call("PUT", template+pokjarA.ID, tokenA, cpA, 403, nil)
	call("PUT", template+pokjarA.ID, replacementToken, cpA, 200, nil)
	call("PUT", template+pokjarA.ID, replacementToken, cpA, 409, nil)
	if g := grid(a, "Ganjil"); g.CPs[0].Label != cpA.CPs[0].Label || len(g.Scores) != 1 || g.Narratives[0].Strength != "deskripsi Pokjar" || g.Narratives[0].ReviewedRevision != -1 {
		t.Fatalf("own template update lost data: %+v", g)
	}
	if err := s.db.Model(&a).Update("pokjar_id", pusat.ID).Error; err != nil {
		t.Fatal(err)
	}
	if g := grid(a, "Ganjil"); g.CPPokjarID != pokjarA.ID || len(g.Scores) != 1 || g.CPs[0].ID != ga.CPs[0].ID {
		t.Fatalf("class move switched CP or score IDs: %+v", g)
	}
	var stored ReportRecord
	if err := s.db.First(&stored, "id = ?", frozen.ID).Error; err != nil || frozen.Snapshot != stored.Snapshot || frozen.Version != stored.Version {
		t.Fatalf("frozen snapshot changed: %+v (%v)", stored, err)
	}
	if g := grid(center, "Ganjil"); len(g.Scores) != 0 || len(g.CPs) != 1 || g.CPs[0].Label != centerDefs[0].Label {
		t.Fatalf("center grid changed unexpectedly: %+v", g)
	}
}
