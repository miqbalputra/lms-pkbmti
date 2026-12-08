package main

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// A rombel keeps its own CP IDs for each mapel and semester. The rombel ID
// keeps the source stable when a class moves between Pokjar.
type ReportCPRombel struct {
	Base
	TahunAjaranID string `gorm:"uniqueIndex:report_cp_rombel_scope;not null"`
	Semester      string `gorm:"uniqueIndex:report_cp_rombel_scope;not null"`
	MapelID       string `gorm:"uniqueIndex:report_cp_rombel_scope;not null"`
	KelasID       string `gorm:"uniqueIndex:report_cp_rombel_scope;index;not null"`
	UserID        string `gorm:"index;not null"`
	Revision      int
	Definitions   string `gorm:"type:text;not null"`
}

func reportCPRombelQuery(db *gorm.DB, year, semester, subject string) *gorm.DB {
	return db.Model(&ReportCPRombel{}).Where("tahun_ajaran_id = ? AND semester = ? AND mapel_id = ?", year, semester, subject)
}

func loadReportCPRombel(db *gorm.DB, scope ReportScope, subject string) (ReportCPRombel, error) {
	var set ReportCPRombel
	err := reportCPRombelQuery(db, scope.TahunAjaranID, scope.Semester, subject).Where("kelas_id = ?", scope.KelasID).Limit(1).Find(&set).Error
	return set, err
}

func (set ReportCPRombel) definitions() ([]reportCPDefinition, error) {
	defs := []reportCPDefinition{}
	err := json.Unmarshal([]byte(set.Definitions), &defs)
	return defs, err
}

type reportClassCPSource struct {
	Pokjar    ReportCPPokjar
	Rombel    ReportCPRombel
	Protected bool
}

func reportClassCPDefinitions(db *gorm.DB, k Kelas, p ReportPeriod, subject string) (reportClassCPSource, []reportCPDefinition, error) {
	set, err := loadReportCPRombel(db, ReportScope{k.ID, k.TahunAjaranID, p.Semester}, subject)
	if err != nil {
		return reportClassCPSource{}, nil, err
	}
	if set.ID != "" {
		defs, err := set.definitions()
		return reportClassCPSource{Rombel: set}, defs, err
	}
	pokjar, defs, protected, err := reportGradeCPDefinitions(db, k, p, subject)
	return reportClassCPSource{Pokjar: pokjar, Protected: protected}, defs, err
}

func reportCPRombelPeriods(db *gorm.DB, set ReportCPRombel) *gorm.DB {
	return db.Model(&ReportPeriod{}).Where("kelas_id = ? AND tahun_ajaran_id = ? AND semester = ?", set.KelasID, set.TahunAjaranID, set.Semester)
}

func reportCPRombelTeachers(db *gorm.DB, classID, subject string) *gorm.DB {
	wali := db.Model(&Kelas{}).Select("wali_kelas_id").Where("id = ?", classID)
	teaching := db.Model(&PenugasanGuruMapel{}).Select("tutor_id").Where("kelas_id = ? AND mapel_id = ?", classID, subject)
	return reportCPTeacherAccounts(db).Where("users.tutor_id IN (?) OR users.tutor_id IN (?)", wali, teaching)
}

type reportCPRombelSubject struct {
	reportCPSubjectRow
	Teachers []reportCPTeacher `json:"teachers,omitempty"`
}

type reportCPRombelMenu struct {
	ID       string                  `json:"id"`
	Nama     string                  `json:"nama"`
	Jenjang  int                     `json:"jenjang"`
	Subjects []reportCPRombelSubject `json:"subjects"`
	Owners   []reportCPPokjarOwner   `json:"owners,omitempty"`
}

type reportCPRombelTeacherLink struct {
	ID      string
	Nama    string
	MapelID string
	Wali    bool
}

func reportCPRombelMenus(db *gorm.DB, year, role, userID string) ([]reportCPRombelMenu, error) {
	menus := []reportCPRombelMenu{}
	binaan := db.Model(&Pokjar{}).Select("id").Where("tipe = ?", "binaan")
	sets := db.Model(&ReportCPRombel{}).Where("report_cp_rombels.tahun_ajaran_id = ?", year)
	classes := db.Where("tahun_ajaran_id = ? AND jenjang > 0 AND pokjar_id IN (?)", year, binaan)
	if role == "guru" {
		sets = sets.Where("report_cp_rombels.user_id = ?", userID)
		classes = classes.Where("id IN (?)", sets.Session(&gorm.Session{}).Select("kelas_id"))
	}
	var rows []Kelas
	if err := classes.Preload("Pokjar").Order("jenjang, nama_rombel, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, k := range rows {
		classSets := sets.Session(&gorm.Session{}).Where("report_cp_rombels.kelas_id = ?", k.ID)
		links := db.Model(&KelasMapel{}).Select("mapel_id").Where("kelas_id = ?", k.ID)
		subjects := db.Where("id IN (?)", links)
		if role == "guru" {
			subjects = subjects.Where("id IN (?)", classSets.Session(&gorm.Session{}).Select("mapel_id"))
		}
		var mapels []MataPelajaran
		if err := subjects.Order("nama_mapel, id").Find(&mapels).Error; err != nil {
			return nil, err
		}
		teachers := reportCPTeacherAccounts(db).Joins("LEFT JOIN penugasan_guru_mapels AS teaching ON teaching.tutor_id = users.tutor_id AND teaching.kelas_id = ?", k.ID).
			Where("users.tutor_id = ? OR teaching.id IS NOT NULL", k.WaliKelasID).
			Select("users.id, tutors.nama, teaching.mapel_id, CASE WHEN users.tutor_id = ? THEN TRUE ELSE FALSE END AS wali", k.WaliKelasID)
		if role == "guru" {
			teachers = teachers.Where("users.id = ?", userID)
		}
		var teacherLinks []reportCPRombelTeacherLink
		if err := teachers.Order("tutors.nama, users.id").Scan(&teacherLinks).Error; err != nil {
			return nil, err
		}
		menu := reportCPRombelMenu{
			ID: k.ID, Nama: fmt.Sprintf("Kelas %d %s · %s", k.Jenjang, k.NamaRombel, k.Pokjar.NamaPokjar),
			Jenjang: k.Jenjang, Subjects: []reportCPRombelSubject{},
		}
		allowed := map[string]bool{}
		for _, subject := range mapels {
			record := reportCPRombelSubject{reportCPSubjectRow: reportCPSubjectRow{ID: subject.ID, NamaMapel: subject.NamaMapel}}
			seen := map[string]bool{}
			for _, teacher := range teacherLinks {
				if (teacher.Wali || teacher.MapelID == subject.ID) && !seen[teacher.ID] {
					seen[teacher.ID] = true
					if role == "admin" {
						record.Teachers = append(record.Teachers, reportCPTeacher{ID: teacher.ID, Nama: teacher.Nama})
					}
				}
			}
			if role == "guru" && !seen[userID] {
				continue
			}
			allowed[subject.ID] = true
			menu.Subjects = append(menu.Subjects, record)
		}
		if len(menu.Subjects) == 0 {
			if role == "admin" {
				menus = append(menus, menu)
			}
			continue
		}
		var owners []reportCPPokjarOwner
		if err := classSets.Select("report_cp_rombels.mapel_id, report_cp_rombels.semester, report_cp_rombels.user_id, tutors.nama AS teacher_name").
			Joins("LEFT JOIN users ON users.id = report_cp_rombels.user_id").Joins("LEFT JOIN tutors ON tutors.id = users.tutor_id").Scan(&owners).Error; err != nil {
			return nil, err
		}
		for _, owner := range owners {
			if allowed[owner.MapelID] {
				menu.Owners = append(menu.Owners, owner)
			}
		}
		menus = append(menus, menu)
	}
	return menus, nil
}

func reportCPRombelScope(c *fiber.Ctx, db *gorm.DB, year string, grade int) (ReportCPRombel, bool, error) {
	scope := ReportScope{c.Query("kelasId"), year, c.Query("semester")}
	subject := c.Query("mapelId")
	if !reportSemester(scope.Semester) || subject == "" || c.Query("pokjarId") != "" {
		return ReportCPRombel{}, false, fiber.ErrBadRequest
	}
	binaan := db.Model(&Pokjar{}).Select("id").Where("tipe = ?", "binaan")
	var count int64
	if err := reportCPGradeClasses(db, year, grade).Where("id = ? AND pokjar_id IN (?)", scope.KelasID, binaan).Count(&count).Error; err != nil {
		return ReportCPRombel{}, false, err
	}
	if count == 0 {
		return ReportCPRombel{}, false, fiber.NewError(400, "Pilih rombel Pokjar binaan pada jenjang ini")
	}
	if err := db.Model(&KelasMapel{}).Where("kelas_id = ? AND mapel_id = ?", scope.KelasID, subject).Count(&count).Error; err != nil {
		return ReportCPRombel{}, false, err
	}
	if count == 0 {
		return ReportCPRombel{}, false, fiber.NewError(400, "Mapel belum terdaftar pada rombel ini")
	}
	var sem Semester
	err := db.Where("tahun_ajaran_id = ? AND nama_semester = ?", year, scope.Semester).Take(&sem).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return ReportCPRombel{}, false, err
	}
	set, err := loadReportCPRombel(db, scope, subject)
	if set.ID == "" {
		set = ReportCPRombel{KelasID: scope.KelasID, TahunAjaranID: year, Semester: scope.Semester, MapelID: subject, Definitions: "[]"}
	}
	return set, sem.IsArchived, err
}

func (s *Server) reportSetCPRombelAssignment(c *fiber.Ctx, year string, grade int, userID string) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockReportCPGrade(tx, year, grade); err != nil {
			return err
		}
		set, archived, err := reportCPRombelScope(c, tx, year, grade)
		if err != nil {
			return err
		}
		if archived {
			return fiber.NewError(409, "Semester diarsipkan")
		}
		if userID != "" {
			var count int64
			if err := reportCPRombelTeachers(tx, set.KelasID, set.MapelID).Where("users.id = ?", userID).Count(&count).Error; err != nil {
				return err
			}
			if count != 1 {
				return fiber.NewError(400, "Pilih wali kelas atau guru mapel aktif di rombel ini")
			}
		}
		if set.ID != "" {
			return tx.Model(&set).Update("user_id", userID).Error
		}
		if userID == "" {
			return fiber.NewError(400, "Pilih guru untuk mengaktifkan CP rombel")
		}
		periods := reportCPRombelPeriods(tx, set)
		bindings := tx.Model(&ReportCPPokjarBinding{}).Select("period_id").Where("mapel_id = ?", set.MapelID)
		var protected int64
		if err := periods.Session(&gorm.Session{}).Where("id IN (?) OR id IN (?)", reportCPExistingPeriods(tx, set.MapelID), bindings).Count(&protected).Error; err != nil {
			return err
		}
		if protected > 0 {
			return fiber.NewError(409, "Rombel ini sudah memakai sumber CP lain untuk mapel dan semester ini. Daftar CP yang sedang dipakai dipertahankan agar data rapor tetap aman.")
		}
		set.UserID = userID
		if err := tx.Create(&set).Error; err != nil {
			return err
		}
		return periods.Update("revision", gorm.Expr("revision + 1")).Error
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "penugasan_cp_rombel", fmt.Sprintf("%s/%s/%s/%s/%s", year, c.Query("kelasId"), c.Query("semester"), c.Query("mapelId"), userID))
	return c.JSON(fiber.Map{"userId": userID})
}

func (s *Server) reportCPRombelTemplate(c *fiber.Ctx, year string, grade int) error {
	load := func(db *gorm.DB) (ReportCPRombel, bool, error) {
		set, archived, err := reportCPRombelScope(c, db, year, grade)
		if err != nil {
			return set, archived, err
		}
		if set.UserID == "" || set.UserID != c.Locals("userID") {
			return set, archived, fiber.ErrForbidden
		}
		var count int64
		if err = reportCPRombelTeachers(db, set.KelasID, set.MapelID).Where("users.id = ?", set.UserID).Count(&count).Error; err == nil && count != 1 {
			err = fiber.ErrForbidden
		}
		return set, archived, err
	}
	if c.Method() == fiber.MethodGet {
		set, archived, err := load(s.db)
		if err != nil {
			return err
		}
		defs, err := set.definitions()
		if err != nil {
			return err
		}
		locked, err := reportExcelLockedClasses(s.db, reportCPRombelPeriods(s.db, set))
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"revision": set.Revision, "cps": defs, "archived": archived, "lockedClasses": locked})
	}
	in, err := reportReadCPTemplateInput(c)
	if err != nil {
		return err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockReportCPGrade(tx, year, grade); err != nil {
			return err
		}
		set, archived, err := load(tx)
		if err != nil {
			return err
		}
		if archived {
			return fiber.NewError(409, "Semester diarsipkan")
		}
		old, err := set.definitions()
		if err != nil {
			return err
		}
		periods := reportCPRombelPeriods(tx, set)
		definitions, err := reportPrepareCPTemplate(tx, periods, set.Revision, set.Definitions, old, in)
		if err != nil || definitions == set.Definitions {
			return err
		}
		set.Revision++
		in.Revision, set.Definitions = set.Revision, definitions
		if err := tx.Save(&set).Error; err != nil {
			return err
		}
		return reportRefreshCPPeriods(tx, periods, set.MapelID)
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "cp_rombel", fmt.Sprintf("%s/%s/%s/%s", year, c.Query("kelasId"), c.Query("semester"), c.Query("mapelId")))
	return c.JSON(fiber.Map{"revision": in.Revision, "cps": in.CPs, "archived": false})
}
