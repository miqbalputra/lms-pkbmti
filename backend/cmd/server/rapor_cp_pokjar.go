package main

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A Pokjar assignment owns a different set of definitions for one semester.
// Its identity and its CP IDs are independent of the CP per jenjang.
type ReportCPPokjar struct {
	Base
	TahunAjaranID string `gorm:"uniqueIndex:report_cp_pokjar_scope;not null"`
	Jenjang       int    `gorm:"uniqueIndex:report_cp_pokjar_scope;not null"`
	Semester      string `gorm:"uniqueIndex:report_cp_pokjar_scope;not null"`
	MapelID       string `gorm:"uniqueIndex:report_cp_pokjar_scope;not null"`
	PokjarID      string `gorm:"uniqueIndex:report_cp_pokjar_scope;not null"`
	UserID        string `gorm:"index;not null"`
	Revision      int
	Definitions   string `gorm:"type:text;not null"`
}

// A binding keeps the CP source stable after activation or a class move.
// An empty SetID preserves the CP per jenjang already used by the period.
type ReportCPPokjarBinding struct {
	Base
	PeriodID string `gorm:"uniqueIndex:report_cp_pokjar_binding;not null"`
	MapelID  string `gorm:"uniqueIndex:report_cp_pokjar_binding;not null"`
	SetID    string `gorm:"index;not null"`
}

func reportCPPokjarQuery(db *gorm.DB, year string, grade int, semester, subject string) *gorm.DB {
	return db.Model(&ReportCPPokjar{}).Where("tahun_ajaran_id = ? AND jenjang = ? AND semester = ? AND mapel_id = ?", year, grade, semester, subject)
}

func (set ReportCPPokjar) definitions() ([]reportCPDefinition, error) {
	defs := []reportCPDefinition{}
	if set.Revision == 0 {
		return defs, nil
	}
	err := json.Unmarshal([]byte(set.Definitions), &defs)
	return defs, err
}

func reportCPExistingPeriods(db *gorm.DB, subject string) *gorm.DB {
	return db.Model(&ReportPeriod{}).Select("id").Where(`
		EXISTS (SELECT 1 FROM report_cps WHERE period_id = report_periods.id AND mapel_id = ?)
		OR EXISTS (SELECT 1 FROM report_narratives WHERE period_id = report_periods.id AND mapel_id = ?)
		OR (cp_excel_lock <> '' AND cp_excel_lock <> ?)
		OR EXISTS (SELECT 1 FROM report_records WHERE period_id = report_periods.id AND status IN ('final', 'published'))`, subject, subject, reportExcelUnlocked)
}

func reportCPTemplatePeriods(db *gorm.DB, year string, grade int, semester, subject string, set ReportCPPokjar) *gorm.DB {
	links := db.Model(&KelasMapel{}).Select("kelas_id").Where("mapel_id = ?", subject)
	classes := reportCPGradeClasses(db, year, grade).Where("id IN (?)", links)
	rombels := reportCPRombelQuery(db, year, semester, subject).Select("kelas_id")
	periods := db.Model(&ReportPeriod{}).Where("tahun_ajaran_id = ? AND semester = ? AND kelas_id NOT IN (?)", year, semester, rombels)
	bindings := db.Model(&ReportCPPokjarBinding{}).Select("period_id").Where("mapel_id = ?", subject)
	existing := reportCPExistingPeriods(db, subject)
	if set.ID != "" {
		bound := bindings.Session(&gorm.Session{}).Where("set_id = ?", set.ID)
		return periods.Where("id IN (?) OR (kelas_id IN (?) AND id NOT IN (?) AND id NOT IN (?))", bound, classes.Where("pokjar_id = ?", set.PokjarID), bindings, existing)
	}
	pokjars := reportCPPokjarQuery(db, year, grade, semester, subject).Select("pokjar_id")
	sharedClasses := classes.Session(&gorm.Session{}).Where("(pokjar_id IS NULL OR pokjar_id NOT IN (?))", pokjars)
	custom := bindings.Session(&gorm.Session{}).Where("set_id <> ''")
	protected := bindings.Session(&gorm.Session{}).Where("set_id = ''")
	return periods.Where("kelas_id IN (?) AND id NOT IN (?) AND (kelas_id IN (?) OR id IN (?) OR id IN (?))", classes, custom, sharedClasses, protected, existing)
}

func reportGradeCPDefinitions(db *gorm.DB, k Kelas, p ReportPeriod, subject string) (ReportCPPokjar, []reportCPDefinition, bool, error) {
	var set ReportCPPokjar
	if p.ID != "" {
		var binding ReportCPPokjarBinding
		if err := db.Where("period_id = ? AND mapel_id = ?", p.ID, subject).Limit(1).Find(&binding).Error; err != nil {
			return set, nil, false, err
		}
		if binding.ID != "" {
			if binding.SetID == "" {
				_, defs, err := loadReportCPTemplate(db, k.TahunAjaranID, k.Jenjang, p.Semester, subject)
				return set, defs, true, err
			}
			if err := db.Take(&set, "id = ?", binding.SetID).Error; err != nil {
				return set, nil, false, err
			}
			defs, err := set.definitions()
			return set, defs, false, err
		}
	}
	if err := reportCPPokjarQuery(db, k.TahunAjaranID, k.Jenjang, p.Semester, subject).Where("pokjar_id = ?", k.PokjarID).Limit(1).Find(&set).Error; err != nil {
		return set, nil, false, err
	}
	protected := false
	if set.ID != "" {
		var existing int64
		if p.ID != "" {
			if err := reportCPExistingPeriods(db, subject).Where("id = ?", p.ID).Count(&existing).Error; err != nil {
				return set, nil, false, err
			}
		}
		if existing == 0 {
			defs, err := set.definitions()
			return set, defs, false, err
		}
		protected = true
	}
	_, defs, err := loadReportCPTemplate(db, k.TahunAjaranID, k.Jenjang, p.Semester, subject)
	return ReportCPPokjar{}, defs, protected, err
}

func reportBindCPPokjar(db *gorm.DB, period, subject, setID string) error {
	if setID == "" {
		return nil
	}
	result := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&ReportCPPokjarBinding{PeriodID: period, MapelID: subject, SetID: setID})
	if result.Error != nil || result.RowsAffected == 1 {
		return result.Error
	}
	var binding ReportCPPokjarBinding
	if err := db.Take(&binding, "period_id = ? AND mapel_id = ?", period, subject).Error; err != nil {
		return err
	}
	if binding.SetID != setID {
		return fiber.NewError(409, "Sumber CP berubah. Muat ulang nilai sebelum menyimpan")
	}
	return nil
}

func reportPreserveSharedCPs(db *gorm.DB, set ReportCPPokjar) error {
	rombels := reportCPRombelQuery(db, set.TahunAjaranID, set.Semester, set.MapelID).Select("kelas_id")
	classes := reportCPGradeClasses(db, set.TahunAjaranID, set.Jenjang).Where("pokjar_id = ? AND id NOT IN (?)", set.PokjarID, rombels)
	var periods []string
	if err := reportCPExistingPeriods(db, set.MapelID).Where("kelas_id IN (?) AND tahun_ajaran_id = ? AND semester = ?", classes, set.TahunAjaranID, set.Semester).Pluck("id", &periods).Error; err != nil {
		return err
	}
	if len(periods) == 0 {
		return nil
	}
	bindings := make([]ReportCPPokjarBinding, 0, len(periods))
	for _, period := range periods {
		bindings = append(bindings, ReportCPPokjarBinding{PeriodID: period, MapelID: set.MapelID})
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&bindings, 100).Error
}

type reportCPPokjarOwner struct {
	MapelID     string `json:"mapelId"`
	Semester    string `json:"semester"`
	UserID      string `json:"userId"`
	TeacherName string `json:"teacherName,omitempty"`
}

type reportCPPokjarMenu struct {
	ID     string             `json:"id"`
	Nama   string             `json:"nama"`
	Grades []reportCPGradeRow `json:"grades"`
}

func reportCPPokjarMenus(db *gorm.DB, year, role, userID string) ([]reportCPPokjarMenu, error) {
	menus := []reportCPPokjarMenu{}
	var pokjars []Pokjar
	if err := db.Where("tipe = ?", "binaan").Order("nama_pokjar, id").Find(&pokjars).Error; err != nil {
		return nil, err
	}
	for _, pokjar := range pokjars {
		sets := db.Model(&ReportCPPokjar{}).Where("report_cp_pokjars.tahun_ajaran_id = ? AND report_cp_pokjars.pokjar_id = ?", year, pokjar.ID)
		levels := db.Model(&Kelas{}).Where("tahun_ajaran_id = ? AND pokjar_id = ? AND jenjang > 0", year, pokjar.ID)
		if role == "guru" {
			sets = sets.Where("report_cp_pokjars.user_id = ?", userID)
			levels = levels.Where("jenjang IN (?)", sets.Session(&gorm.Session{}).Select("jenjang"))
		}
		var grades []int
		if err := levels.Distinct().Order("jenjang").Pluck("jenjang", &grades).Error; err != nil {
			return nil, err
		}
		menu := reportCPPokjarMenu{ID: pokjar.ID, Nama: pokjar.NamaPokjar, Grades: []reportCPGradeRow{}}
		for _, grade := range grades {
			classes := reportCPGradeClasses(db, year, grade).Where("pokjar_id = ?", pokjar.ID)
			teachers := reportCPTeachers(db, classes)
			row := reportCPGradeRow{Jenjang: grade, Subjects: []reportCPSubjectRow{}}
			gradeSets := sets.Session(&gorm.Session{}).Where("report_cp_pokjars.jenjang = ?", grade)
			subjects := db.Model(&MataPelajaran{}).Where("id IN (?)", reportCPClassSubjects(db, classes))
			if role == "guru" {
				var eligible int64
				if err := teachers.Where("users.id = ?", userID).Count(&eligible).Error; err != nil {
					return nil, err
				}
				if eligible == 0 {
					continue
				}
				subjects = subjects.Where("id IN (?)", gradeSets.Session(&gorm.Session{}).Select("mapel_id"))
			} else if err := teachers.Select("users.id, tutors.nama").Order("tutors.nama, users.id").Scan(&row.Teachers).Error; err != nil {
				return nil, err
			}
			if err := subjects.Select("id, nama_mapel").Order("nama_mapel, id").Scan(&row.Subjects).Error; err != nil {
				return nil, err
			}
			if len(row.Subjects) == 0 {
				continue
			}
			if err := gradeSets.Select("report_cp_pokjars.mapel_id, report_cp_pokjars.semester, report_cp_pokjars.user_id, tutors.nama AS teacher_name").
				Joins("LEFT JOIN users ON users.id = report_cp_pokjars.user_id").Joins("LEFT JOIN tutors ON tutors.id = users.tutor_id").Scan(&row.PokjarOwners).Error; err != nil {
				return nil, err
			}
			menu.Grades = append(menu.Grades, row)
		}
		if len(menu.Grades) > 0 {
			menus = append(menus, menu)
		}
	}
	return menus, nil
}

func (s *Server) reportCPPokjarScope(c *fiber.Ctx, db *gorm.DB, year string, grade int) (ReportCPPokjar, bool, error) {
	set := ReportCPPokjar{TahunAjaranID: year, Jenjang: grade, Semester: c.Query("semester"), MapelID: c.Query("mapelId"), PokjarID: c.Query("pokjarId")}
	if !reportSemester(set.Semester) || set.MapelID == "" || set.PokjarID == "" {
		return set, false, fiber.ErrBadRequest
	}
	var n int64
	if err := db.Model(&Pokjar{}).Where("id = ? AND tipe = ?", set.PokjarID, "binaan").Count(&n).Error; err != nil {
		return set, false, err
	}
	if n == 0 {
		return set, false, fiber.NewError(400, "Pilih Pokjar binaan")
	}
	classes := reportCPGradeClasses(db, year, grade).Where("pokjar_id = ?", set.PokjarID)
	if err := reportCPClassSubjects(db, classes).Where("mapel_id = ?", set.MapelID).Count(&n).Error; err != nil {
		return set, false, err
	}
	if n == 0 {
		return set, false, fiber.NewError(400, "Mapel belum terdaftar pada jenjang Pokjar ini")
	}
	var sem Semester
	err := db.Where("tahun_ajaran_id = ? AND nama_semester = ?", year, set.Semester).Take(&sem).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return set, false, err
	}
	var stored ReportCPPokjar
	err = reportCPPokjarQuery(db, year, grade, set.Semester, set.MapelID).Where("pokjar_id = ?", set.PokjarID).Take(&stored).Error
	if err == nil {
		return stored, sem.IsArchived, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return set, sem.IsArchived, err
}

func reportCPPokjarTeacher(db *gorm.DB, set ReportCPPokjar, userID string) (bool, error) {
	var n int64
	classes := reportCPGradeClasses(db, set.TahunAjaranID, set.Jenjang).Where("pokjar_id = ?", set.PokjarID)
	err := reportCPTeachers(db, classes).Where("users.id = ?", userID).Count(&n).Error
	return n == 1, err
}

func (s *Server) reportSetCPPokjarAssignment(c *fiber.Ctx, year string, grade int, userID string) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockReportCPGrade(tx, year, grade); err != nil {
			return err
		}
		set, archived, err := s.reportCPPokjarScope(c, tx, year, grade)
		if err != nil {
			return err
		}
		if archived {
			return fiber.NewError(409, "Semester diarsipkan")
		}
		if userID != "" {
			eligible, err := reportCPPokjarTeacher(tx, set, userID)
			if err != nil {
				return err
			}
			if !eligible {
				return fiber.NewError(400, "Pilih guru aktif yang mengajar atau menjadi wali kelas di jenjang Pokjar ini")
			}
		}
		if set.ID != "" {
			return tx.Model(&set).Update("user_id", userID).Error
		}
		if userID == "" {
			return fiber.NewError(400, "Pilih guru untuk mengaktifkan CP khusus Pokjar")
		}
		set.UserID, set.Definitions = userID, "[]"
		if err := tx.Create(&set).Error; err != nil {
			return err
		}
		if err := reportPreserveSharedCPs(tx, set); err != nil {
			return err
		}
		periods := reportCPTemplatePeriods(tx, year, grade, set.Semester, set.MapelID, set)
		return periods.Update("revision", gorm.Expr("revision + 1")).Error
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "penugasan_cp_pokjar", fmt.Sprintf("%s/%s/%d/%s/%s/%s", year, c.Query("pokjarId"), grade, c.Query("semester"), c.Query("mapelId"), userID))
	return c.JSON(fiber.Map{"userId": userID})
}

func (s *Server) reportCPPokjarTemplate(c *fiber.Ctx, year string, grade int) error {
	load := func(db *gorm.DB) (ReportCPPokjar, bool, error) {
		set, archived, err := s.reportCPPokjarScope(c, db, year, grade)
		if err != nil {
			return set, archived, err
		}
		if set.UserID == "" || set.UserID != c.Locals("userID") {
			return set, archived, fiber.ErrForbidden
		}
		eligible, err := reportCPPokjarTeacher(db, set, set.UserID)
		if err == nil && !eligible {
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
		periods := reportCPTemplatePeriods(s.db, year, grade, set.Semester, set.MapelID, set)
		locked, err := reportExcelLockedClasses(s.db, periods)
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
		periods := reportCPTemplatePeriods(tx, year, grade, set.Semester, set.MapelID, set)
		// A bound class may have moved to another grade. Serialize its score
		// writes even when they now use a different grade lock.
		if err := periods.Session(&gorm.Session{}).UpdateColumn("revision", gorm.Expr("revision")).Error; err != nil {
			return err
		}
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
	s.reportAudit(c, "cp_pokjar", fmt.Sprintf("%s/%s/%d/%s/%s", year, c.Query("pokjarId"), grade, c.Query("semester"), c.Query("mapelId")))
	return c.JSON(fiber.Map{"revision": in.Revision, "cps": in.CPs, "archived": false})
}
