package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ReportCPAssignment struct {
	Base
	TahunAjaranID string `gorm:"uniqueIndex:report_cp_assignment;not null" json:"tahunAjaranId"`
	Jenjang       int    `gorm:"uniqueIndex:report_cp_assignment;not null" json:"jenjang"`
	UserID        string `gorm:"not null" json:"userId"`
}

type ReportCPSubjectAssignment struct {
	Base
	TahunAjaranID string `gorm:"uniqueIndex:report_cp_subject_assignment;not null"`
	Jenjang       int    `gorm:"uniqueIndex:report_cp_subject_assignment;not null"`
	MapelID       string `gorm:"uniqueIndex:report_cp_subject_assignment;not null"`
	UserID        string `gorm:"not null"`
}

type ReportCPTemplate struct {
	Base
	TahunAjaranID string `gorm:"uniqueIndex:report_cp_template;not null"`
	Jenjang       int    `gorm:"uniqueIndex:report_cp_template;not null"`
	Semester      string `gorm:"uniqueIndex:report_cp_template;not null"`
	MapelID       string `gorm:"uniqueIndex:report_cp_template;not null"`
	Revision      int
	Definitions   string `gorm:"type:text;not null"`
}

type reportCPDefinition struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func reportCPGradeClasses(db *gorm.DB, year string, grade int) *gorm.DB {
	return db.Model(&Kelas{}).Select("id").Where("tahun_ajaran_id = ? AND jenjang = ?", year, grade)
}

func reportCPGradeSubjects(db *gorm.DB, year string, grade int) *gorm.DB {
	return reportCPClassSubjects(db, reportCPGradeClasses(db, year, grade))
}

func reportCPClassSubjects(db *gorm.DB, classes *gorm.DB) *gorm.DB {
	return db.Model(&KelasMapel{}).Select("mapel_id").Where("kelas_id IN (?)", classes)
}

func reportCPGradeTeachers(db *gorm.DB, year string, grade int) *gorm.DB {
	return reportCPTeachers(db, reportCPGradeClasses(db, year, grade))
}

func reportCPTeachers(db *gorm.DB, classes *gorm.DB) *gorm.DB {
	homeroom := db.Model(&Kelas{}).Select("wali_kelas_id").Where("id IN (?)", classes)
	teaching := db.Model(&PenugasanGuruMapel{}).Select("tutor_id").Where("kelas_id IN (?)", classes)
	return reportCPTeacherAccounts(db).Where("users.tutor_id IN (?) OR users.tutor_id IN (?)", homeroom, teaching)
}

func reportCPTeacherAccounts(db *gorm.DB) *gorm.DB {
	return db.Model(&User{}).Joins("JOIN tutors ON tutors.id = users.tutor_id").Where("users.role = ? AND users.is_active = ?", "guru", true)
}

type reportCPSubjectOwners struct {
	bySubject map[string]string
	legacy    string
}

func (o reportCPSubjectOwners) userID(subject string) string {
	if len(o.bySubject) == 0 {
		return o.legacy
	}
	return o.bySubject[subject]
}

func loadReportCPSubjectOwners(db *gorm.DB, year string, grade int) (reportCPSubjectOwners, error) {
	var rows []ReportCPSubjectAssignment
	if err := db.Where("tahun_ajaran_id = ? AND jenjang = ?", year, grade).Find(&rows).Error; err != nil {
		return reportCPSubjectOwners{}, err
	}
	owners := reportCPSubjectOwners{bySubject: make(map[string]string, len(rows))}
	for _, row := range rows {
		owners.bySubject[row.MapelID] = row.UserID
	}
	if len(rows) == 0 {
		var legacy ReportCPAssignment
		err := db.Where("tahun_ajaran_id = ? AND jenjang = ?", year, grade).Take(&legacy).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return owners, err
		}
		owners.legacy = legacy.UserID
	}
	return owners, nil
}

type reportCPTeacher struct {
	ID   string `json:"id"`
	Nama string `json:"nama"`
}
type reportCPSubjectRow struct {
	ID          string `json:"id"`
	NamaMapel   string `json:"namaMapel"`
	UserID      string `json:"userId"`
	TeacherName string `json:"teacherName,omitempty"`
}
type reportCPGradeRow struct {
	Jenjang      int                   `json:"jenjang"`
	Subjects     []reportCPSubjectRow  `json:"subjects"`
	Teachers     []reportCPTeacher     `json:"teachers,omitempty"`
	PokjarOwners []reportCPPokjarOwner `json:"pokjarOwners,omitempty"`
}

func (s *Server) reportListCPAssignments(c *fiber.Ctx) error {
	role, _ := c.Locals("role").(string)
	if role != "admin" && role != "guru" {
		return fiber.ErrForbidden
	}
	var year TahunAjaran
	grades := []reportCPGradeRow{}
	pokjars := []reportCPPokjarMenu{}
	rombels := []reportCPRombelMenu{}
	archived := []string{}
	err := s.db.Where("is_aktif = ?", true).First(&year).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if year.ID != "" {
		teacherNames := map[string]string{}
		if role == "admin" {
			var teachers []reportCPTeacher
			if err = s.db.Table("users").Select("users.id, tutors.nama").Joins("JOIN tutors ON tutors.id = users.tutor_id").Where("users.role = ?", "guru").Scan(&teachers).Error; err != nil {
				return err
			}
			for _, item := range teachers {
				teacherNames[item.ID] = item.Nama
			}
		}
		var levels []int
		if err = s.db.Model(&Kelas{}).Where("tahun_ajaran_id = ? AND jenjang > 0", year.ID).Distinct().Order("jenjang").Pluck("jenjang", &levels).Error; err != nil {
			return err
		}
		for _, level := range levels {
			owners, err := loadReportCPSubjectOwners(s.db, year.ID, level)
			if err != nil {
				return err
			}
			var subjects []MataPelajaran
			if err = s.db.Where("id IN (?)", reportCPGradeSubjects(s.db, year.ID, level)).Order("nama_mapel, id").Find(&subjects).Error; err != nil {
				return err
			}
			row := reportCPGradeRow{Jenjang: level, Subjects: []reportCPSubjectRow{}}
			for _, subject := range subjects {
				owner := owners.userID(subject.ID)
				if role == "guru" && owner != c.Locals("userID") {
					continue
				}
				row.Subjects = append(row.Subjects, reportCPSubjectRow{subject.ID, subject.NamaMapel, owner, teacherNames[owner]})
			}
			if role == "admin" {
				if err = reportCPGradeTeachers(s.db, year.ID, level).Select("users.id, tutors.nama").Order("tutors.nama, users.id").Scan(&row.Teachers).Error; err != nil {
					return err
				}
			} else if len(row.Subjects) == 0 {
				continue
			}
			grades = append(grades, row)
		}
		pokjars, err = reportCPPokjarMenus(s.db, year.ID, role, c.Locals("userID").(string))
		if err != nil {
			return err
		}
		rombels, err = reportCPRombelMenus(s.db, year.ID, role, c.Locals("userID").(string))
		if err != nil {
			return err
		}
		if err = s.db.Model(&Semester{}).Where("tahun_ajaran_id = ? AND is_archived = ?", year.ID, true).Pluck("nama_semester", &archived).Error; err != nil {
			return err
		}
	}
	return c.JSON(fiber.Map{"year": year, "isAdmin": role == "admin", "grades": grades, "pokjars": pokjars, "rombels": rombels, "archivedSemesters": archived})
}

func (s *Server) reportCPGrade(c *fiber.Ctx) (string, int, error) {
	year := c.Query("tahunAjaranId")
	grade, err := strconv.Atoi(c.Params("jenjang"))
	if err != nil || grade < 1 || year == "" {
		return "", 0, fiber.ErrBadRequest
	}
	if year != s.activeYearID() {
		return "", 0, fiber.NewError(409, "Tahun ajaran ini sudah tidak aktif")
	}
	return year, grade, nil
}

func (s *Server) reportSetCPAssignment(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	year, grade, err := s.reportCPGrade(c)
	if err != nil {
		return err
	}
	subject := c.Query("mapelId")
	var in struct {
		UserID *string `json:"userId"`
	}
	if subject == "" || c.BodyParser(&in) != nil || in.UserID == nil {
		return fiber.ErrBadRequest
	}
	if c.Query("kelasId") != "" {
		return s.reportSetCPRombelAssignment(c, year, grade, *in.UserID)
	}
	if c.Query("pokjarId") != "" {
		return s.reportSetCPPokjarAssignment(c, year, grade, *in.UserID)
	}
	a := ReportCPSubjectAssignment{TahunAjaranID: year, Jenjang: grade, MapelID: subject, UserID: *in.UserID}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockReportCPGrade(tx, year, grade); err != nil {
			return err
		}
		var n int64
		if err := reportCPGradeSubjects(tx, year, grade).Where("mapel_id = ?", subject).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return fiber.NewError(400, "Mapel belum terdaftar pada jenjang ini")
		}
		if a.UserID != "" {
			if err := reportCPGradeTeachers(tx, year, grade).Where("users.id = ?", a.UserID).Count(&n).Error; err != nil {
				return err
			}
			if n != 1 {
				return fiber.NewError(400, "Pilih guru aktif yang mengajar atau menjadi wali kelas di jenjang ini")
			}
		}
		owners, err := loadReportCPSubjectOwners(tx, year, grade)
		if err != nil {
			return err
		}
		if owners.legacy != "" {
			// Retain the existing teacher for every other subject already registered
			// in the grade. New subjects start unassigned after this transition.
			var subjects []string
			if err := reportCPGradeSubjects(tx, year, grade).Where("mapel_id <> ?", subject).Distinct().Pluck("mapel_id", &subjects).Error; err != nil {
				return err
			}
			inherited := make([]ReportCPSubjectAssignment, 0, len(subjects))
			for _, id := range subjects {
				inherited = append(inherited, ReportCPSubjectAssignment{TahunAjaranID: year, Jenjang: grade, MapelID: id, UserID: owners.legacy})
			}
			if len(inherited) > 0 {
				if err := tx.Create(&inherited).Error; err != nil {
					return err
				}
			}
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "tahun_ajaran_id"}, {Name: "jenjang"}, {Name: "mapel_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"user_id", "updated_at"}),
		}).Create(&a).Error
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "penugasan_cp", fmt.Sprintf("%s/%d/%s/%s", year, grade, a.MapelID, a.UserID))
	return c.JSON(fiber.Map{"userId": a.UserID})
}

func loadReportCPTemplate(db *gorm.DB, year string, grade int, semester, subject string) (ReportCPTemplate, []reportCPDefinition, error) {
	var template ReportCPTemplate
	defs := []reportCPDefinition{}
	err := db.Where("tahun_ajaran_id = ? AND jenjang = ? AND semester = ? AND mapel_id = ?", year, grade, semester, subject).First(&template).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return template, defs, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(template.Definitions), &defs)
	}
	return template, defs, err
}

func (s *Server) reportCPTemplate(c *fiber.Ctx) error {
	if c.Locals("role") != "guru" {
		return fiber.ErrForbidden
	}
	year, grade, err := s.reportCPGrade(c)
	if err != nil {
		return err
	}
	if c.Query("kelasId") != "" {
		return s.reportCPRombelTemplate(c, year, grade)
	}
	if c.Query("pokjarId") != "" {
		return s.reportCPPokjarTemplate(c, year, grade)
	}
	semester, subject := c.Query("semester"), c.Query("mapelId")
	if !reportSemester(semester) || subject == "" {
		return fiber.ErrBadRequest
	}
	owners, err := loadReportCPSubjectOwners(s.db, year, grade)
	if err != nil {
		return err
	}
	if owner := owners.userID(subject); owner == "" || owner != c.Locals("userID") {
		return fiber.ErrForbidden
	}
	var n int64
	if err = reportCPGradeSubjects(s.db, year, grade).Where("mapel_id = ?", subject).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return fiber.NewError(400, "Mapel belum terdaftar pada jenjang ini")
	}
	var sem Semester
	err = s.db.Where("tahun_ajaran_id = ? AND nama_semester = ?", year, semester).First(&sem).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if c.Method() == fiber.MethodGet {
		template, defs, err := loadReportCPTemplate(s.db, year, grade, semester, subject)
		if err != nil {
			return err
		}
		periods := reportCPTemplatePeriods(s.db, year, grade, semester, subject, ReportCPPokjar{})
		lockedClasses, err := reportExcelLockedClasses(s.db, periods)
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"revision": template.Revision, "cps": defs, "archived": sem.IsArchived, "lockedClasses": lockedClasses})
	}
	if sem.IsArchived {
		return fiber.NewError(409, "Semester diarsipkan")
	}
	in, err := reportReadCPTemplateInput(c)
	if err != nil {
		return err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// Recheck ownership under the same lock used for reassignment.
		if err := lockReportCPGrade(tx, year, grade); err != nil {
			return err
		}
		owners, err := loadReportCPSubjectOwners(tx, year, grade)
		if err != nil {
			return err
		}
		if owner := owners.userID(subject); owner == "" || owner != c.Locals("userID") {
			return fiber.ErrForbidden
		}
		template, old, e := loadReportCPTemplate(tx, year, grade, semester, subject)
		if e != nil {
			return e
		}
		periods := reportCPTemplatePeriods(tx, year, grade, semester, subject, ReportCPPokjar{})
		definitions, e := reportPrepareCPTemplate(tx, periods, template.Revision, template.Definitions, old, in)
		if e != nil || definitions == template.Definitions {
			return e
		}
		if template.ID == "" {
			template = ReportCPTemplate{TahunAjaranID: year, Jenjang: grade, Semester: semester, MapelID: subject}
		}
		template.Revision++
		in.Revision = template.Revision
		template.Definitions = definitions
		if e = tx.Save(&template).Error; e != nil {
			return e
		}
		// Local legacy CP and frozen report snapshots are preserved. Draft grids
		// using the template refresh their revisions and flag saved narratives.
		legacy := tx.Model(&ReportCP{}).Select("period_id").Where("mapel_id = ? AND (shared_cp_id IS NULL OR shared_cp_id = '')", subject)
		shared := periods.Session(&gorm.Session{}).Where("id NOT IN (?)", legacy)
		if e = reportRefreshCPPeriods(tx, shared, subject); e != nil {
			return e
		}
		return reportAdoptMatchingCPs(tx, periods.Session(&gorm.Session{}).Select("id"), subject, in.CPs)
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "cp_jenjang", fmt.Sprintf("%s/%d/%s/%s", year, grade, semester, subject))
	return c.JSON(fiber.Map{"revision": in.Revision, "cps": in.CPs, "archived": false})
}

type reportCPTemplateInput struct {
	Revision int                  `json:"revision"`
	CPs      []reportCPDefinition `json:"cps"`
}

func reportReadCPTemplateInput(c *fiber.Ctx) (*reportCPTemplateInput, error) {
	var in reportCPTemplateInput
	if c.BodyParser(&in) != nil || len(in.CPs) < 1 || len(in.CPs) > 100 {
		return nil, fiber.NewError(400, "Isi 1–100 CP")
	}
	return &in, nil
}

func reportPrepareCPTemplate(tx *gorm.DB, periods *gorm.DB, revision int, previous string, old []reportCPDefinition, in *reportCPTemplateInput) (string, error) {
	if revision != in.Revision {
		return "", fiber.NewError(409, "CP berubah. Muat ulang sebelum menyimpan")
	}
	remaining := map[string]bool{}
	for _, cp := range old {
		remaining[cp.ID] = true
	}
	for i := range in.CPs {
		cp := &in.CPs[i]
		cp.Label = reportLowercaseCPStart(strings.TrimSpace(cp.Label))
		if cp.Label == "" || len([]rune(cp.Label)) > 500 {
			return "", fiber.NewError(400, "Label CP wajib diisi (maksimal 500 karakter)")
		}
		if cp.ID == "" {
			cp.ID = uuid.NewString()
			continue
		}
		if !remaining[cp.ID] {
			return "", fiber.NewError(400, "ID CP tidak valid")
		}
		delete(remaining, cp.ID)
	}
	definitions := reportJSON(in.CPs)
	if definitions == previous {
		return definitions, nil
	}
	if len(remaining) > 0 {
		removed := make([]string, 0, len(remaining))
		for id := range remaining {
			removed = append(removed, id)
		}
		localIDs := tx.Model(&ReportCP{}).Select("id").Where("shared_cp_id IN ?", removed)
		var scores int64
		if err := tx.Model(&ReportScore{}).Where("cp_id IN (?) AND value IS NOT NULL", localIDs).Count(&scores).Error; err != nil {
			return "", err
		}
		if scores > 0 {
			return "", fiber.NewError(409, "CP yang sudah memiliki nilai siswa tidak dapat dihapus")
		}
	}
	locked, err := reportExcelLockedClasses(tx, periods)
	if err != nil {
		return "", err
	}
	if len(locked) > 0 {
		return "", fiber.NewError(409, "CP dikunci untuk "+strings.Join(locked, ", ")+". Minta admin membuka kunci sebelum memperbarui CP.")
	}
	return definitions, nil
}

func reportRefreshCPPeriods(db *gorm.DB, periods *gorm.DB, subject string) error {
	if err := db.Model(&ReportNarrative{}).Where("mapel_id = ? AND period_id IN (?)", subject, periods.Session(&gorm.Session{}).Select("id")).Update("reviewed_revision", -1).Error; err != nil {
		return err
	}
	return periods.Session(&gorm.Session{}).Update("revision", gorm.Expr("revision + 1")).Error
}

func reportAdoptMatchingCPs(db *gorm.DB, periods *gorm.DB, subject string, defs []reportCPDefinition) error {
	// Legacy CPs are matched as a complete list. Scores stay attached to the
	// same local IDs and even matching labels keep their original stored text.
	var rows []ReportCP
	if err := db.Where("period_id IN (?) AND mapel_id = ?", periods, subject).Order("period_id, urutan, id").Find(&rows).Error; err != nil {
		return err
	}
	byPeriod := map[string][]ReportCP{}
	for _, row := range rows {
		byPeriod[row.PeriodID] = append(byPeriod[row.PeriodID], row)
	}
	for _, cps := range byPeriod {
		if len(cps) != len(defs) {
			continue
		}
		matches := true
		for i, cp := range cps {
			if cp.SharedCPID != "" || reportLowercaseCPStart(strings.TrimSpace(cp.Label)) != defs[i].Label {
				matches = false
				break
			}
		}
		if matches {
			for i, cp := range cps {
				if err := db.Model(&cp).UpdateColumn("shared_cp_id", defs[i].ID).Error; err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type reportCPGrid struct {
	reportClassCPSource
	CPs    []ReportCP
	Source string
}

func lockReportCPGrade(db *gorm.DB, year string, grade int) error {
	// A stable grade row orders assignment, template, and score writes, even for
	// a grade that has never been assigned. Preserve the legacy owner and dates.
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tahun_ajaran_id"}, {Name: "jenjang"}},
		DoUpdates: clause.Assignments(map[string]interface{}{"updated_at": gorm.Expr("report_cp_assignments.updated_at")}),
	}).Create(&ReportCPAssignment{TahunAjaranID: year, Jenjang: grade}).Error
}

func reportEffectiveCPs(db *gorm.DB, k Kelas, p ReportPeriod, subject string) (reportCPGrid, error) {
	grid := reportCPGrid{CPs: []ReportCP{}, Source: "pending"}
	mapped := map[string]ReportCP{}
	if p.ID != "" {
		var rows []ReportCP
		if err := db.Where("period_id = ? AND mapel_id = ?", p.ID, subject).Order("urutan, id").Find(&rows).Error; err != nil {
			return grid, err
		}
		for _, row := range rows {
			if row.SharedCPID == "" {
				grid.CPs = append(grid.CPs, row)
			} else {
				mapped[row.SharedCPID] = row
			}
		}
	}
	if len(grid.CPs) > 0 {
		grid.Source = "legacy"
		return grid, nil
	}
	source, defs, err := reportClassCPDefinitions(db, k, p, subject)
	grid.reportClassCPSource = source
	if err != nil || len(defs) == 0 {
		return grid, err
	}
	switch {
	case grid.Rombel.ID != "":
		grid.Source = "rombel"
	case grid.Pokjar.ID != "":
		grid.Source = "pokjar"
	default:
		grid.Source = "shared"
	}
	for i, def := range defs {
		cp := mapped[def.ID]
		if cp.ID == "" {
			cp.ID = def.ID
		}
		cp.SharedCPID, cp.PeriodID, cp.MapelID, cp.Label, cp.Urutan = def.ID, p.ID, subject, def.Label, i+1
		grid.CPs = append(grid.CPs, cp)
	}
	return grid, nil
}

func reportCPIDs(cps []ReportCP) []string {
	ids := make([]string, 0, len(cps))
	for _, cp := range cps {
		ids = append(ids, cp.ID)
	}
	return ids
}
