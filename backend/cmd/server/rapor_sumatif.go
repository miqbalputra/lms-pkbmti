package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"gorm.io/gorm"
)

// ReportScope is the stable identity of a report, including its historical class.
type ReportScope struct {
	KelasID       string `gorm:"uniqueIndex:report_period" json:"kelasId"`
	TahunAjaranID string `gorm:"uniqueIndex:report_period" json:"tahunAjaranId"`
	Semester      string `gorm:"uniqueIndex:report_period" json:"semester"`
}
type ReportPeriod struct {
	Base
	ReportScope
	Revision    int    `json:"revision"`
	Config      string `gorm:"type:text" json:"-"`
	CPExcelLock string `gorm:"not null;default:''" json:"-"`
	GradeScales string `gorm:"type:text;not null;default:''" json:"-"`
}
type ReportCP struct {
	Base
	PeriodID   string `gorm:"index" json:"periodId"`
	MapelID    string `gorm:"index" json:"mapelId"`
	Label      string `json:"label"`
	Urutan     int    `json:"urutan"`
	SharedCPID string `gorm:"index" json:"sharedCpId,omitempty"`
}
type ReportScore struct {
	Base
	CPID      string   `gorm:"uniqueIndex:report_score" json:"cpId"`
	StudentID string   `gorm:"uniqueIndex:report_score" json:"studentId"`
	Value     *float64 `json:"value"`
}
type ReportNarrative struct {
	Base
	PeriodID         string `gorm:"uniqueIndex:report_narrative" json:"periodId"`
	StudentID        string `gorm:"uniqueIndex:report_narrative" json:"studentId"`
	MapelID          string `gorm:"uniqueIndex:report_narrative" json:"mapelId"`
	Strength         string `json:"strength"`
	Growth           string `json:"growth"`
	StrengthSource   string `json:"strengthSource,omitempty"`
	GrowthSource     string `json:"growthSource,omitempty"`
	ReviewOnly       bool   `gorm:"-" json:"reviewOnly,omitempty"`
	ReviewedRevision int    `json:"reviewedRevision"`
}
type ReportRecord struct {
	Base
	PeriodID  string `gorm:"uniqueIndex:report_record" json:"periodId"`
	StudentID string `gorm:"uniqueIndex:report_record" json:"studentId"`
	Status    string `json:"status"`
	Version   int    `json:"version"`
	Details   string `gorm:"type:text" json:"-"`
	Snapshot  string `gorm:"type:text" json:"-"`
}
type ReportRevision struct {
	Base
	RecordID string `gorm:"uniqueIndex:report_version" json:"recordId"`
	Version  int    `gorm:"uniqueIndex:report_version" json:"version"`
	Snapshot string `gorm:"type:text" json:"-"`
}
type ReportImport struct {
	Base
	Hash      string `gorm:"uniqueIndex" json:"hash"`
	Payload   string `gorm:"type:text" json:"-"`
	Confirmed bool   `json:"confirmed"`
}
type ReportSettings struct {
	Base
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	Endpoint        string `json:"-"`
	EncryptedAPIKey string `json:"-"`
}
type ReportSubjectConfig struct {
	MapelID    string `json:"mapelId"`
	Name       string `json:"name"`
	Group      string `json:"group"`
	gradeScale ReportGradeScale
}
type ReportConfig struct {
	Subjects           []ReportSubjectConfig `json:"subjects"`
	Program            string                `json:"program"`
	Phase              string                `json:"phase"`
	City               string                `json:"city"`
	Date               string                `json:"date"`
	Principal          string                `json:"principal"`
	PrincipalNIP       string                `json:"principalNip"`
	Teacher            string                `json:"teacher"`
	TeacherNIP         string                `json:"teacherNip"`
	PrincipalSignature string                `json:"principalSignature,omitempty"`
	ExtrasEnabled      *bool                 `json:"extrasEnabled,omitempty"`
	ExtraActivities    []string              `json:"extraActivities,omitempty"`
	AttendanceMode     string                `json:"attendanceMode,omitempty"`
	MathGradeScale     *ReportGradeScale     `json:"mathGradeScale,omitempty"`
	OtherGradeScale    *ReportGradeScale     `json:"otherGradeScale,omitempty"`
}
type ReportExtra struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type ReportAttendance struct {
	Sakit     int      `json:"sakit"`
	Izin      int      `json:"izin"`
	Alpa      int      `json:"alpa"`
	Conflicts []string `json:"conflicts"`
}
type ReportDetails struct {
	Note                 string                  `json:"note"`
	Promotion            string                  `json:"promotion"`
	NextClass            string                  `json:"nextClass"`
	Extras               []ReportExtra           `json:"extras"`
	HistoricalAttendance *ReportAttendance       `json:"historicalAttendance,omitempty"`
	ManualAttendance     *ReportAttendanceCounts `json:"manualAttendance,omitempty"`
	AttendanceFromExcel  bool                    `json:"attendanceFromExcel,omitempty"`
	Identity             map[string]string       `json:"identity,omitempty"`
}
type ReportSubject struct {
	ReportSubjectConfig
	Score         *float64 `json:"score"`
	Strength      string   `json:"strength"`
	Growth        string   `json:"growth"`
	Stale         bool     `json:"stale"`
	Complete      bool     `json:"complete"`
	Number        int      `json:"number"`
	CPCount       int      `json:"cpCount,omitempty"`
	FilledCPCount int      `json:"filledCpCount,omitempty"`
}
type ReportDocument struct {
	Student          PesertaDidik     `json:"student"`
	Class            Kelas            `json:"class"`
	Config           ReportConfig     `json:"config"`
	Scope            ReportScope      `json:"scope"`
	Subjects         []ReportSubject  `json:"subjects"`
	Details          ReportDetails    `json:"details"`
	Attendance       ReportAttendance `json:"attendance"`
	AttendanceSource string           `json:"attendanceSource,omitempty"`
	Issues           []string         `json:"issues"`
}

func reportModels() []interface{} {
	return []interface{}{&ReportPeriod{}, &ReportCP{}, &ReportScore{}, &ReportNarrative{}, &ReportRecord{}, &ReportRevision{}, &ReportImport{}, &ReportSettings{}, &ReportCPAssignment{}, &ReportCPSubjectAssignment{}, &ReportCPTemplate{}, &ReportCPPokjar{}, &ReportCPPokjarBinding{}, &ReportCPRombel{}, &StudentReportIdentity{}, &ReportIdentitySettings{}}
}
func (s *Server) reportRoutes(api fiber.Router) {
	api.Get("/rapor-sumatif/classes", s.reportClasses)
	api.Get("/rapor-sumatif/period", s.reportPeriod)
	api.Put("/rapor-sumatif/config", s.reportSaveConfig)
	api.Put("/rapor-sumatif/subject-order", s.reportSaveSubjectOrder)
	api.Get("/rapor-sumatif/grade-scales", s.reportReadGradeScales)
	api.Put("/rapor-sumatif/grade-scales", s.reportSaveGradeScales)
	api.Get("/rapor-sumatif/attendance", s.reportAttendanceGrid)
	api.Put("/rapor-sumatif/attendance", s.reportSaveAttendance)
	api.Put("/rapor-sumatif/attendance-mode", s.reportSaveAttendanceMode)
	api.Get("/rapor-sumatif/grid", s.reportGrid)
	api.Put("/rapor-sumatif/grid", s.reportSaveGrid)
	api.Put("/rapor-sumatif/excel-lock", s.reportSetExcelLock)
	api.Get("/rapor-sumatif/excel-template", s.reportDownloadExcel)
	api.Post("/rapor-sumatif/excel-upload", s.reportUploadExcel)
	api.Get("/rapor-sumatif/excel-rombel-template", s.reportDownloadClassExcel)
	api.Post("/rapor-sumatif/excel-rombel-upload", s.reportUploadClassExcel)
	api.Get("/rapor-sumatif/cp-assignments", s.reportListCPAssignments)
	api.Put("/rapor-sumatif/cp-assignments/:jenjang", s.reportSetCPAssignment)
	api.Get("/rapor-sumatif/cp-templates/:jenjang", s.reportCPTemplate)
	api.Put("/rapor-sumatif/cp-templates/:jenjang", s.reportCPTemplate)
	api.Get("/rapor-sumatif/document/:studentId", s.reportDocumentHandler)
	api.Put("/rapor-sumatif/document/:studentId", s.reportSaveDetails)
	api.Post("/rapor-sumatif/document/:studentId/status", s.reportSetStatus)
	api.Post("/rapor-sumatif/finalize-class", s.reportFinalizeClass)
	api.Get("/rapor-sumatif/print", s.reportPrint)
	api.Get("/rapor-sumatif/print-readiness", s.reportPrintReadiness)
	api.Get("/rapor-sumatif/identity-settings", s.reportIdentitySettings)
	api.Put("/rapor-sumatif/identity-settings", s.reportIdentitySettings)
	api.Get("/rapor-sumatif/leger", s.reportLedger)
	api.Get("/rapor-sumatif/ai/settings", s.reportAISettings)
	api.Put("/rapor-sumatif/ai/settings", s.reportAISettings)
	api.Post("/rapor-sumatif/ai/test", limiter.New(limiter.Config{Max: 5, Expiration: time.Minute, KeyGenerator: func(c *fiber.Ctx) string { return fmt.Sprint(c.Locals("userID")) }}), s.reportAITestConnection)
	api.Post("/rapor-sumatif/ai/suggest", limiter.New(limiter.Config{Max: 60, Expiration: time.Minute, KeyGenerator: func(c *fiber.Ctx) string { return fmt.Sprint(c.Locals("userID")) }}), s.reportAISuggest)
	api.Post("/rapor-sumatif/import/preview", s.reportImportPreview)
	api.Post("/rapor-sumatif/import/:id/confirm", s.reportImportConfirm)
	api.Get("/peserta-didik/:id/identitas-rapor", s.studentReportIdentity)
	api.Put("/peserta-didik/:id/identitas-rapor", s.studentReportIdentity)
	api.Get("/orang-tua/anak/:id/rapor-terbit", s.reportParent)
	api.Get("/orang-tua/anak/:id/rapor-terbit/:reportId/print", s.reportParentPrint)
}
func (s *Server) reportClasses(c *fiber.Ctx) error {
	q := s.db.Order("jenjang, nama_rombel, id").Preload("TahunAjaran").Preload("Pokjar")
	switch c.Locals("role") {
	case "admin", "kepala_sekolah":
	case "guru":
		var user User
		if err := s.db.First(&user, "id = ?", c.Locals("userID")).Error; err != nil {
			return err
		}
		if user.TutorID == nil {
			return c.JSON([]Kelas{})
		}
		q = q.Where("wali_kelas_id = ? OR id IN (?)", *user.TutorID, s.db.Model(&PenugasanGuruMapel{}).Select("kelas_id").Where("tutor_id = ?", *user.TutorID))
	default:
		return fiber.ErrForbidden
	}
	rows := []Kelas{}
	if err := q.Find(&rows).Error; err != nil {
		return err
	}
	return c.JSON(rows)
}
func reportDecode(raw string, into interface{}) {
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), into)
	}
}
func reportJSON(v interface{}) string { b, _ := json.Marshal(v); return string(b) }
func reportSemester(v string) bool    { return v == "Ganjil" || v == "Genap" }
func (s *Server) reportScope(c *fiber.Ctx, write bool) (Kelas, ReportPeriod, error) {
	var k Kelas
	var p ReportPeriod
	if !reportSemester(c.Query("semester")) {
		return k, p, fiber.NewError(400, "Semester Ganjil/Genap wajib dipilih")
	}
	if err := s.db.Preload("TahunAjaran").Preload("WaliKelas").First(&k, "id = ?", c.Query("kelasId")).Error; err != nil {
		return k, p, fiber.NewError(404, "Kelas tidak ditemukan")
	}
	if c.Query("tahunAjaranId") != "" && c.Query("tahunAjaranId") != k.TahunAjaranID {
		return k, p, fiber.NewError(400, "Tahun ajaran tidak sesuai kelas")
	}
	role := c.Locals("role")
	if role != "admin" && role != "kepala_sekolah" {
		if role != "guru" {
			return k, p, fiber.ErrForbidden
		}
		if err := s.canManageKelas(c, k.ID); err != nil {
			var u User
			var count int64
			s.db.First(&u, "id = ?", c.Locals("userID"))
			if u.TutorID == nil {
				return k, p, fiber.ErrForbidden
			}
			s.db.Model(&PenugasanGuruMapel{}).Where("kelas_id = ? AND tutor_id = ?", k.ID, *u.TutorID).Count(&count)
			if count == 0 {
				return k, p, fiber.ErrForbidden
			}
		}
	}
	if write {
		if role == "kepala_sekolah" {
			return k, p, fiber.ErrForbidden
		}
		if err := s.requireActiveYear(c, k.ID); err != nil {
			return k, p, err
		}
		var sem Semester
		err := s.db.Where("tahun_ajaran_id = ? AND nama_semester = ?", k.TahunAjaranID, c.Query("semester")).First(&sem).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return k, p, err
		}
		if sem.IsArchived {
			return k, p, fiber.NewError(409, "Semester diarsipkan")
		}
	}
	err := s.db.Where("kelas_id = ? AND tahun_ajaran_id = ? AND semester = ?", k.ID, k.TahunAjaranID, c.Query("semester")).First(&p).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return k, p, err
	}
	if p.ID == "" {
		p.ReportScope = ReportScope{k.ID, k.TahunAjaranID, c.Query("semester")}
	}
	return k, p, nil
}
func (s *Server) reportRoster(db *gorm.DB, k Kelas) ([]PesertaDidik, error) {
	rows := []PesertaDidik{}
	err := db.Where("(kelas_id = ? OR id IN (?)) AND status <> ?", k.ID, db.Model(&RiwayatKelasPesertaDidik{}).Select("peserta_didik_id").Where("kelas_id = ? AND tahun_ajaran_id = ?", k.ID, k.TahunAjaranID), "pindah").Order("urutan, nama, id").Find(&rows).Error
	return rows, err
}
func (s *Server) reportConfig(db *gorm.DB, k Kelas, p ReportPeriod) (ReportConfig, error) {
	cfg := ReportConfig{Program: "PAKET A", Phase: "A", City: "Purbalingga", Principal: defaultReportPrincipal, PrincipalNIP: "-", TeacherNIP: "-"}
	if k.Jenjang > 6 {
		cfg.Program = "PAKET B"
	}
	if k.Jenjang > 9 {
		cfg.Program = "PAKET C"
	}
	if k.Jenjang > 2 {
		cfg.Phase = "B"
	}
	if k.Jenjang > 4 {
		cfg.Phase = "C"
	}
	if k.Jenjang > 6 {
		cfg.Phase = "D"
	}
	if k.Jenjang > 9 {
		cfg.Phase = "E"
	}
	if k.Jenjang > 10 {
		cfg.Phase = "F"
	}
	if k.WaliKelas != nil {
		cfg.Teacher = k.WaliKelas.Nama
	}
	reportDecode(p.Config, &cfg)
	scales := p.effectiveGradeScales(cfg)
	cfg.MathGradeScale, cfg.OtherGradeScale = &scales.Math, &scales.Other
	{
		var links []KelasMapel
		if err := db.Preload("Mapel").Where("kelas_id = ?", k.ID).Order("created_at, id").Find(&links).Error; err != nil {
			return cfg, err
		}
		for i := range cfg.Subjects {
			cfg.Subjects[i].gradeScale = *cfg.OtherGradeScale
		}
		for _, link := range links {
			scale := cfg.gradeScale(link.Mapel)
			exists := false
			for i := range cfg.Subjects {
				if cfg.Subjects[i].MapelID == link.MapelID {
					cfg.Subjects[i].gradeScale = scale
					exists = true
					break
				}
			}
			if exists {
				continue
			}
			group := "umum"
			if strings.Contains(strings.ToLower(link.Mapel.NamaMapel), "pemberdayaan") || strings.EqualFold(link.Mapel.NamaMapel, "Keterampilan") {
				group = "pemberdayaan"
			}
			cfg.Subjects = append(cfg.Subjects, ReportSubjectConfig{MapelID: link.MapelID, Name: link.Mapel.NamaMapel, Group: group, gradeScale: scale})
		}
	}
	sort.SliceStable(cfg.Subjects, func(i, j int) bool {
		return cfg.Subjects[i].Group != "pemberdayaan" && cfg.Subjects[j].Group == "pemberdayaan"
	})
	return cfg, nil
}

// reportLock serializes every write in a period on SQLite and PostgreSQL.
func reportLock(tx *gorm.DB, p *ReportPeriod, expected int) error {
	if p.ID == "" {
		if expected != 0 {
			return fiber.NewError(409, "Data berubah; muat ulang")
		}
		p.Revision = 1
		if err := tx.Create(p).Error; err != nil {
			if isUniqueErr(err) {
				return fiber.NewError(409, "Periode baru saja dibuat pengguna lain; muat ulang")
			}
			return err
		}
		return nil
	}
	r := tx.Model(&ReportPeriod{}).Where("id = ? AND revision = ?", p.ID, expected).Update("revision", gorm.Expr("revision + 1"))
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return fiber.NewError(409, "Data berubah; muat ulang sebelum menyimpan")
	}
	p.Revision = expected + 1
	return nil
}
func reportUnlocked(tx *gorm.DB, periodID, studentID string) error {
	q := tx.Model(&ReportRecord{}).Where("period_id = ? AND status IN ?", periodID, []string{"final", "published"})
	if studentID != "" {
		q = q.Where("student_id = ?", studentID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return fiber.NewError(409, "Rapor final harus dibuka sebagai revisi terlebih dahulu")
	}
	return nil
}
func reportCalculate(cps []ReportCP, scores []ReportScore, scale ReportGradeScale) (*float64, string, string, bool) {
	values := map[string]*float64{}
	for _, v := range scores {
		values[v.CPID] = v.Value
	}
	count := 0
	sum := 0.0
	for _, cp := range cps {
		if v := values[cp.ID]; v != nil {
			count++
			sum += *v
		}
	}
	if count == 0 {
		return nil, "", "", false
	}
	avg := math.Round(sum / float64(count))
	a, b := reportAutomaticNarrative(cps, scores, scale)
	return &avg, a, b, count == len(cps)
}
func (s *Server) reportPeriod(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, false)
	if err != nil {
		return err
	}
	cfg, err := s.reportConfig(s.db, k, p)
	if err != nil {
		return err
	}
	roster, err := s.reportRoster(s.db, k)
	if err != nil {
		return err
	}
	records := []ReportRecord{}
	if p.ID != "" {
		if err = s.db.Where("period_id = ?", p.ID).Find(&records).Error; err != nil {
			return err
		}
	}
	canManage := s.canManageKelas(c, k.ID) == nil
	var semester Semester
	err = s.db.Where("tahun_ajaran_id = ? AND nama_semester = ?", k.TahunAjaranID, p.Semester).First(&semester).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	configLocked := false
	for _, record := range records {
		configLocked = configLocked || record.Status == "final" || record.Status == "published"
	}
	var linkedMapel []string
	if err = s.db.Model(&KelasMapel{}).Where("kelas_id = ?", k.ID).Pluck("mapel_id", &linkedMapel).Error; err != nil {
		return err
	}
	canInput, canViewGrid := []string{}, []string{}
	for _, mapelID := range linkedMapel {
		canWrite := canManage || s.canManageKelasMapel(c, k.ID, mapelID) == nil
		if canWrite {
			canInput = append(canInput, mapelID)
		}
		if canWrite || c.Locals("role") == "kepala_sekolah" {
			canViewGrid = append(canViewGrid, mapelID)
		}
	}
	grids, err := reportCPGrids(s.db, k, p, cfg.Subjects)
	if err != nil {
		return err
	}
	excel, _ := reportExcelLockState(p, cfg.Subjects, grids)
	return c.JSON(fiber.Map{"period": p, "config": cfg, "students": roster, "records": records, "class": k, "canManage": canManage, "canInput": canInput, "canViewGrid": canViewGrid, "isAdmin": c.Locals("role") == "admin", "promotionRules": reportPromotionRules(k.Jenjang), "semesterArchived": semester.IsArchived, "configLocked": configLocked, "excel": excel})
}
func (s *Server) reportSaveConfig(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	if err = s.canManageKelas(c, k.ID); err != nil {
		return err
	}
	var in struct {
		Revision int          `json:"revision"`
		Config   ReportConfig `json:"config"`
	}
	if c.BodyParser(&in) != nil {
		return fiber.ErrBadRequest
	}
	if len(in.Config.Subjects) == 0 {
		return fiber.NewError(400, "Pilih minimal satu mapel")
	}
	if in.Config.Date != "" {
		if _, e := time.Parse("2006-01-02", in.Config.Date); e != nil {
			return fiber.NewError(400, "Tanggal rapor tidak valid")
		}
	}
	for _, value := range []string{in.Config.Program, in.Config.Phase, in.Config.City, in.Config.Teacher, in.Config.TeacherNIP, in.Config.Principal, in.Config.PrincipalNIP} {
		if len([]rune(value)) > 200 {
			return fiber.NewError(400, "Pengaturan cetak terlalu panjang")
		}
	}
	if in.Config.PrincipalSignature != "" {
		if !validSignature(in.Config.PrincipalSignature) || len(in.Config.PrincipalSignature) > 400000 || !strings.HasPrefix(in.Config.PrincipalSignature, "data:image/png;base64,") {
			return fiber.NewError(400, "Tanda tangan harus gambar PNG maksimal 300 KB")
		}
	}
	if err := reportValidateExtraActivities(in.Config.ExtraActivities); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, mp := range in.Config.Subjects {
		var count int64
		s.db.Model(&KelasMapel{}).Where("kelas_id = ? AND mapel_id = ?", k.ID, mp.MapelID).Count(&count)
		if count != 1 || seen[mp.MapelID] || strings.TrimSpace(mp.Name) == "" || (mp.Group != "umum" && mp.Group != "pemberdayaan") {
			return fiber.NewError(400, "Daftar mapel tidak valid")
		}
		seen[mp.MapelID] = true
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if e := reportLock(tx, &p, in.Revision); e != nil {
			return e
		}
		if e := reportUnlocked(tx, p.ID, ""); e != nil {
			return e
		}
		if c.Locals("role") != "admin" {
			current, err := s.reportConfig(tx, k, p)
			if err != nil {
				return err
			}
			sameOrder := slices.EqualFunc(current.Subjects, in.Config.Subjects, func(a, b ReportSubjectConfig) bool {
				return a.MapelID == b.MapelID && a.Group == b.Group
			})
			if !sameOrder {
				return fiber.NewError(403, "Hanya admin yang dapat mengubah urutan dan kelompok mata pelajaran pada rapor")
			}
		}
		// The dedicated endpoints own the attendance source and grade scales.
		var previous ReportConfig
		reportDecode(p.Config, &previous)
		in.Config.AttendanceMode = previous.AttendanceMode
		scales := p.effectiveGradeScales(previous)
		if (in.Config.MathGradeScale != nil && *in.Config.MathGradeScale != scales.Math) || (in.Config.OtherGradeScale != nil && *in.Config.OtherGradeScale != scales.Other) {
			if c.Locals("role") != "admin" {
				return fiber.ErrForbidden
			}
			return fiber.NewError(400, "Gunakan pengaturan Rentang nilai deskripsi untuk mengubah kategori atau batas nilai")
		}
		in.Config.MathGradeScale, in.Config.OtherGradeScale = previous.MathGradeScale, previous.OtherGradeScale
		return tx.Model(&p).Update("config", reportJSON(in.Config)).Error
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "config", p.ID)
	return c.JSON(p)
}

func (s *Server) reportSaveSubjectOrder(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	var in struct {
		Revision int `json:"revision"`
		Subjects []struct {
			MapelID string `json:"mapelId"`
			Group   string `json:"group"`
		} `json:"subjects"`
	}
	if c.BodyParser(&in) != nil || len(in.Subjects) == 0 {
		return fiber.NewError(400, "Daftar mapel tidak valid")
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := reportLock(tx, &p, in.Revision); err != nil {
			return err
		}
		current, err := s.reportConfig(tx, k, p)
		if err != nil {
			return err
		}
		remaining := make(map[string]ReportSubjectConfig, len(current.Subjects))
		for _, subject := range current.Subjects {
			remaining[subject.MapelID] = subject
		}
		if len(in.Subjects) != len(remaining) {
			return fiber.NewError(400, "Daftar mapel tidak lengkap")
		}
		subjects := make([]ReportSubjectConfig, 0, len(in.Subjects))
		for _, requested := range in.Subjects {
			subject, ok := remaining[requested.MapelID]
			if !ok || (requested.Group != "umum" && requested.Group != "pemberdayaan") {
				return fiber.NewError(400, "Daftar mapel tidak valid")
			}
			delete(remaining, requested.MapelID)
			subject.Group = requested.Group
			subjects = append(subjects, subject)
		}
		var stored map[string]json.RawMessage
		if p.Config != "" {
			if err := json.Unmarshal([]byte(p.Config), &stored); err != nil {
				return err
			}
		}
		if stored == nil {
			stored = make(map[string]json.RawMessage)
		}
		stored["subjects"] = json.RawMessage(reportJSON(subjects))
		return tx.Model(&p).Update("config", reportJSON(stored)).Error
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "subject_order", p.ID)
	return c.JSON(p)
}

func (s *Server) reportAudit(c *fiber.Ctx, action, id string) {
	uid, _ := c.Locals("userID").(string)
	s.audit(&uid, action, "rapor_sumatif", id)
}

func (s *Server) reportGrid(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, false)
	if err != nil {
		return err
	}
	mp := c.Query("mapelId")
	if err = s.reportAccessMapel(c, k.ID, mp, false); err != nil {
		return err
	}
	var subject MataPelajaran
	if err = s.db.Select("nama_mapel", "kode_mapel").First(&subject, "id = ?", mp).Error; err != nil {
		return err
	}
	var config ReportConfig
	reportDecode(p.Config, &config)
	scales := p.effectiveGradeScales(config)
	config.MathGradeScale, config.OtherGradeScale = &scales.Math, &scales.Other
	grid, err := reportEffectiveCPs(s.db, k, p, mp)
	if err != nil {
		return err
	}
	scores := []ReportScore{}
	narratives := []ReportNarrative{}
	lockedStudentIDs := []string{}
	if p.ID != "" {
		if ids := reportCPIDs(grid.CPs); len(ids) > 0 {
			if err = s.db.Where("cp_id IN ?", ids).Find(&scores).Error; err != nil {
				return err
			}
		}
		if err = s.db.Where("period_id = ? AND mapel_id = ?", p.ID, mp).Find(&narratives).Error; err != nil {
			return err
		}
		// Final reports may have used an automatic description without a saved
		// ReportNarrative. Display their frozen text, never regenerate it using
		// today's rules. This modifies only the response, not stored data.
		frozen := []ReportRecord{}
		if err = s.db.Where("period_id = ? AND status IN ?", p.ID, []string{"final", "published"}).Find(&frozen).Error; err != nil {
			return err
		}
		for _, record := range frozen {
			lockedStudentIDs = append(lockedStudentIDs, record.StudentID)
			if record.Snapshot == "" {
				continue
			}
			var document ReportDocument
			if err = json.Unmarshal([]byte(record.Snapshot), &document); err != nil {
				return err
			}
			narrative := ReportNarrative{PeriodID: p.ID, StudentID: record.StudentID, MapelID: mp, ReviewedRevision: p.Revision}
			for _, subject := range document.Subjects {
				if subject.MapelID == mp {
					narrative.Strength, narrative.Growth = subject.Strength, subject.Growth
					break
				}
			}
			index := len(narratives)
			for i, saved := range narratives {
				if saved.StudentID == record.StudentID {
					index = i
					break
				}
			}
			if index == len(narratives) {
				narratives = append(narratives, narrative)
			} else {
				narratives[index].Strength = narrative.Strength
				narratives[index].Growth = narrative.Growth
				narratives[index].ReviewedRevision = narrative.ReviewedRevision
			}
		}
	}
	roster, err := s.reportRoster(s.db, k)
	if err != nil {
		return err
	}
	var cpTeacher string
	if grid.Source == "pending" {
		cpTeacher, err = reportCPTeacherName(s.db, k, mp, grid)
		if err != nil {
			return err
		}
	}
	return c.JSON(fiber.Map{"period": p, "cps": grid.CPs, "cpSource": grid.Source, "cpTeacher": cpTeacher, "cpPokjarId": grid.Pokjar.PokjarID, "cpPokjarGrade": grid.Pokjar.Jenjang, "cpRombelId": grid.Rombel.KelasID, "cpProtected": grid.Protected, "scores": scores, "narratives": narratives, "students": roster, "lockedStudentIds": lockedStudentIDs, "gradeScale": config.gradeScale(subject)})
}

// Sumatif grades can be managed by the homeroom tutor for any subject in that class.
func (s *Server) reportAccessMapel(c *fiber.Ctx, kelasID, mapelID string, write bool) error {
	var n int64
	if err := s.db.Model(&KelasMapel{}).Where("kelas_id = ? AND mapel_id = ?", kelasID, mapelID).Count(&n).Error; err != nil {
		return err
	}
	if n != 1 {
		return fiber.NewError(400, "Mapel tidak terdaftar pada kelas")
	}
	if !write && c.Locals("role") == "kepala_sekolah" {
		return nil
	}
	if s.canManageKelas(c, kelasID) == nil {
		return nil
	}
	return s.canManageKelasMapel(c, kelasID, mapelID)
}

type reportGridInput struct {
	Revision   int               `json:"revision"`
	CPs        []ReportCP        `json:"cps"`
	Scores     []ReportScore     `json:"scores"`
	Narratives []ReportNarrative `json:"narratives"`
}

func reportStoreScore(tx *gorm.DB, cp *ReportCP, old ReportScore, studentID string, value *float64) error {
	if cp.ID == cp.SharedCPID {
		// Scores for a shared definition always belong to a class-local CP.
		cp.ID = ""
		if err := tx.Create(cp).Error; err != nil {
			return err
		}
	}
	old.CPID, old.StudentID, old.Value = cp.ID, studentID, value
	if err := tx.Save(&old).Error; err != nil {
		return err
	}
	return tx.Model(&ReportNarrative{}).Where("period_id = ? AND mapel_id = ? AND student_id = ?", cp.PeriodID, cp.MapelID, studentID).
		Update("reviewed_revision", -1).Error
}

func (s *Server) reportSaveGrid(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	mp := c.Query("mapelId")
	if err = s.reportAccessMapel(c, k.ID, mp, true); err != nil {
		return err
	}
	var in reportGridInput
	if c.BodyParser(&in) != nil {
		return fiber.ErrBadRequest
	}
	if len(in.CPs) == 0 || len(in.CPs) > 100 {
		return fiber.NewError(400, "Isi 1–100 CP")
	}
	roster, err := s.reportRoster(s.db, k)
	if err != nil {
		return err
	}
	validStudents := map[string]bool{}
	for _, pd := range roster {
		validStudents[pd.ID] = true
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if e := lockReportCPGrade(tx, k.TahunAjaranID, k.Jenjang); e != nil {
			return e
		}
		if e := reportLock(tx, &p, in.Revision); e != nil {
			return e
		}
		grid, e := reportEffectiveCPs(tx, k, p, mp)
		if e != nil {
			return e
		}
		if len(in.CPs) != len(grid.CPs) {
			return fiber.NewError(409, "Daftar CP berbeda. Muat ulang nilai. Perubahan CP melalui menu Kelola CP")
		}
		indexes := map[string]int{}
		for i, cp := range grid.CPs {
			if cp.ID != in.CPs[i].ID || cp.Label != in.CPs[i].Label {
				return fiber.NewError(409, "Daftar CP berbeda. Muat ulang nilai. Perubahan CP melalui menu Kelola CP")
			}
			indexes[cp.ID] = i
		}
		if e := reportBindCPPokjar(tx, p.ID, mp, grid.Pokjar.ID); e != nil {
			return e
		}
		seenScores := map[string]bool{}
		for _, v := range in.Scores {
			key := v.StudentID + "/" + v.CPID
			idx, found := indexes[v.CPID]
			if !found || !validStudents[v.StudentID] || seenScores[key] || v.Value != nil && (math.IsNaN(*v.Value) || math.IsInf(*v.Value, 0) || *v.Value < 0 || *v.Value > 100) {
				return fiber.NewError(400, "Nilai, CP, atau siswa tidak valid")
			}
			seenScores[key] = true
			cp := &grid.CPs[idx]
			var oldScore ReportScore
			if cp.ID != cp.SharedCPID {
				e := tx.Where("cp_id = ? AND student_id = ?", cp.ID, v.StudentID).First(&oldScore).Error
				if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
					return e
				}
			}
			same := oldScore.Value == nil && v.Value == nil || oldScore.Value != nil && v.Value != nil && *oldScore.Value == *v.Value
			if same {
				continue
			}
			if e := reportUnlocked(tx, p.ID, v.StudentID); e != nil {
				return e
			}
			if e := reportStoreScore(tx, cp, oldScore, v.StudentID, v.Value); e != nil {
				return e
			}
		}
		seenNarratives := map[string]bool{}
		for _, n := range in.Narratives {
			if !validStudents[n.StudentID] || seenNarratives[n.StudentID] || !validReportNarrativeSource(n.StrengthSource) || !validReportNarrativeSource(n.GrowthSource) || len([]rune(n.Strength)) > 2000 || len([]rune(n.Growth)) > 2000 {
				return fiber.NewError(400, "Deskripsi tidak valid")
			}
			seenNarratives[n.StudentID] = true
			if e := reportUnlocked(tx, p.ID, n.StudentID); e != nil {
				return e
			}
			var existing ReportNarrative
			e := tx.Where("period_id = ? AND student_id = ? AND mapel_id = ?", p.ID, n.StudentID, mp).First(&existing).Error
			if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
			existing.PeriodID = p.ID
			existing.StudentID = n.StudentID
			existing.MapelID = mp
			if n.ReviewOnly {
				if existing.ID == "" {
					continue
				}
			} else if n.StrengthSource == "" && n.GrowthSource == "" {
				// Older clients submit the entire description.
				existing.Strength, existing.Growth = strings.TrimSpace(n.Strength), strings.TrimSpace(n.Growth)
				existing.StrengthSource, existing.GrowthSource = "", ""
			} else {
				if existing.ID == "" {
					existing.StrengthSource, existing.GrowthSource = "default", "default"
				}
				if n.StrengthSource != "" {
					existing.StrengthSource = n.StrengthSource
					if n.StrengthSource != "default" {
						existing.Strength = strings.TrimSpace(n.Strength)
					}
				}
				if n.GrowthSource != "" {
					existing.GrowthSource = n.GrowthSource
					if n.GrowthSource != "default" {
						existing.Growth = strings.TrimSpace(n.Growth)
					}
				}
			}
			existing.ReviewedRevision = p.Revision
			if e := tx.Save(&existing).Error; e != nil {
				return e
			}
		}
		in.CPs = grid.CPs
		return nil
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "nilai", p.ID)
	return c.JSON(fiber.Map{"period": p, "cps": in.CPs})
}

func (s *Server) reportAttendance(db *gorm.DB, k Kelas, p ReportPeriod, studentID string) (ReportAttendance, error) {
	result := ReportAttendance{Conflicts: []string{}}
	type attendance struct {
		Tanggal         time.Time
		StatusKehadiran string
	}
	rows := []attendance{}
	err := db.Table("presensi_details").Select("presensis.tanggal, presensi_details.status_kehadiran").Joins("JOIN presensis ON presensis.id = presensi_details.presensi_id").Where("presensi_details.peserta_didik_id = ? AND presensis.kelas_id = ? AND presensis.semester = ? AND presensis.status_pertemuan <> ?", studentID, k.ID, p.Semester, "Batal").Scan(&rows).Error
	if err != nil {
		return result, err
	}
	byDay := map[string]string{}
	for _, r := range rows {
		day := r.Tanggal.Format("2006-01-02")
		if prev, ok := byDay[day]; ok && prev != r.StatusKehadiran {
			result.Conflicts = append(result.Conflicts, day)
		}
		byDay[day] = r.StatusKehadiran
	}
	for _, v := range byDay {
		switch v {
		case "Sakit":
			result.Sakit++
		case "Izin":
			result.Izin++
		case "Alpa", "Alfa":
			result.Alpa++
		}
	}
	return result, nil
}
func (s *Server) buildReport(db *gorm.DB, k Kelas, p ReportPeriod, studentID string) (ReportDocument, ReportRecord, error) {
	roster, err := s.reportRoster(db, k)
	if err != nil {
		return ReportDocument{}, ReportRecord{}, err
	}
	for _, pd := range roster {
		if pd.ID == studentID {
			return s.buildReportForStudent(db, k, p, pd)
		}
	}
	return ReportDocument{}, ReportRecord{}, fiber.NewError(404, "Siswa tidak terdaftar pada kelas dan periode ini")
}

// The caller has already resolved the student from the report roster.
func (s *Server) buildReportForStudent(db *gorm.DB, k Kelas, p ReportPeriod, student PesertaDidik) (ReportDocument, ReportRecord, error) {
	d := ReportDocument{Student: student}
	studentID := student.ID
	var rec ReportRecord
	var err error
	rec.PeriodID = p.ID
	rec.StudentID = studentID
	rec.Status = "draft"
	if p.ID != "" {
		err = db.Where("period_id = ? AND student_id = ?", p.ID, studentID).First(&rec).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return d, rec, err
		}
	}
	if (rec.Status == "final" || rec.Status == "published") && rec.Snapshot != "" {
		if err = json.Unmarshal([]byte(rec.Snapshot), &d); err != nil {
			return d, rec, err
		}
		return d, rec, nil
	}
	d.Class = k
	d.Scope = p.ReportScope
	d.Issues = []string{}
	d.Subjects = []ReportSubject{}
	d.Config, err = s.reportConfig(db, k, p)
	if err != nil {
		return d, rec, err
	}
	reportDecode(rec.Details, &d.Details)
	d.Details.Identity, _, err = loadStudentReportIdentity(db, d.Student, d.Details.Identity)
	if err != nil {
		return d, rec, err
	}
	if len(d.Config.Subjects) == 0 {
		d.Issues = append(d.Issues, "Belum ada mapel kelas")
	}
	grids, err := reportCPGrids(db, k, p, d.Config.Subjects)
	if err != nil {
		return d, rec, err
	}
	if p.CPExcelLock != "" {
		state, _ := reportExcelLockState(p, d.Config.Subjects, grids)
		if !state.Locked {
			d.Issues = append(d.Issues, reportExcelLockIssue)
		}
	}
	for _, mp := range d.Config.Subjects {
		grid := grids[mp.MapelID]
		scores := []ReportScore{}
		var narrative ReportNarrative
		if p.ID != "" {
			if ids := reportCPIDs(grid.CPs); len(ids) > 0 {
				if err = db.Where("cp_id IN ? AND student_id = ?", ids, studentID).Find(&scores).Error; err != nil {
					return d, rec, err
				}
			}
			err = db.Where("period_id = ? AND student_id = ? AND mapel_id = ?", p.ID, studentID, mp.MapelID).First(&narrative).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return d, rec, err
			}
		}
		value, a, b, complete := reportCalculate(grid.CPs, scores, mp.gradeScale)
		stale := false
		if narrative.ID != "" {
			if narrative.StrengthSource != "default" {
				a = narrative.Strength
			}
			if b != "" && narrative.GrowthSource != "default" && narrative.Growth != "" {
				b = narrative.Growth
			}
			stale = narrative.ReviewedRevision < 0 && (narrative.StrengthSource != "default" || narrative.GrowthSource != "default" && narrative.Growth != "")
		}
		filled := 0
		for _, score := range scores {
			if score.Value != nil {
				filled++
			}
		}
		item := ReportSubject{ReportSubjectConfig: mp, Score: value, Strength: a, Growth: b, Stale: stale, Complete: complete, Number: len(d.Subjects) + 1, CPCount: len(grid.CPs), FilledCPCount: filled}
		d.Subjects = append(d.Subjects, item)
		if !complete {
			d.Issues = append(d.Issues, mp.Name+": nilai CP belum lengkap")
		}
		if stale {
			d.Issues = append(d.Issues, mp.Name+": tinjau kembali deskripsi")
		}
		if a == "" {
			d.Issues = append(d.Issues, mp.Name+": deskripsi capaian kosong")
		}
	}
	d.Attendance, d.AttendanceSource, err = s.reportResolveAttendance(db, k, p, studentID, d.Config, d.Details)
	if err != nil {
		return d, rec, err
	}
	if d.AttendanceSource == "manual" && d.Details.ManualAttendance == nil {
		d.Issues = append(d.Issues, "Lengkapi rekap presensi manual: Sakit, Izin, dan Alpa (isi 0 jika nihil)")
	}
	if len(d.Attendance.Conflicts) > 0 {
		d.Issues = append(d.Issues, "Konflik presensi pada tanggal yang sama")
	}
	if d.Config.Date == "" || d.Config.Teacher == "" || p.Semester == "Genap" && d.Config.Principal == "" {
		d.Issues = append(d.Issues, "Lengkapi tanggal dan nama penandatangan")
	}
	if p.Semester == "Genap" {
		if !reportPromotionAllowed(k.Jenjang, d.Details.Promotion) {
			issue := "Lengkapi keputusan kenaikan kelas"
			if reportPromotionRules(k.Jenjang).Completion {
				issue = "Lengkapi keputusan kelulusan: Lulus atau Belum lulus"
			}
			d.Issues = append(d.Issues, issue)
		} else if d.Details.Promotion == "naik" && d.Details.NextClass == "" {
			// Response/snapshot projection only; the historical record stays intact.
			d.Details.NextClass = reportPromotionRules(k.Jenjang).NextClass
		}
	}
	if len([]rune(d.Details.Note)) > 450 {
		d.Issues = append(d.Issues, "Catatan wali terlalu panjang (maksimal 450 karakter)")
	}
	if !reportAreaFits(d.Details.Note, 105, 3) {
		d.Issues = append(d.Issues, "Catatan wali melebihi ruang cetak")
	}
	if reportExtrasEnabled(d.Config) {
		for _, extra := range d.Details.Extras {
			if strings.TrimSpace(extra.Name) == "" || strings.TrimSpace(extra.Description) == "" {
				d.Issues = append(d.Issues, "Lengkapi nama dan keterangan ekstrakurikuler")
				break
			}
		}
	}
	return d, rec, nil
}
func (s *Server) reportDocumentHandler(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, false)
	if err != nil {
		return err
	}
	if err = s.scopeKelas(c, k.ID); err != nil {
		return err
	}
	d, rec, err := s.buildReport(s.db, k, p, c.Params("studentId"))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"document": d, "record": rec, "period": p})
}
func (s *Server) reportSaveDetails(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	if err = s.canManageKelas(c, k.ID); err != nil {
		return err
	}
	var in struct {
		Revision        int           `json:"revision"`
		Details         ReportDetails `json:"details"`
		UpdatePromotion bool          `json:"updatePromotion"`
	}
	if c.BodyParser(&in) != nil {
		return fiber.ErrBadRequest
	}
	if in.Details.Promotion != "" && in.Details.Promotion != "naik" && in.Details.Promotion != "tinggal" && in.Details.Promotion != "lulus" && in.Details.Promotion != "belum_lulus" {
		return fiber.ErrBadRequest
	}
	if in.Details.HistoricalAttendance != nil {
		return fiber.NewError(400, "Rekap historis hanya dapat dibuat melalui impor")
	}
	if len(in.Details.Extras) > 10 || len([]rune(in.Details.Note)) > 2000 {
		return fiber.ErrBadRequest
	}
	if err := reportValidateExtras(in.Details.Extras); err != nil {
		return err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if e := reportLock(tx, &p, in.Revision); e != nil {
			return e
		}
		document, rec, e := s.buildReport(tx, k, p, c.Params("studentId"))
		if e != nil {
			return e
		}
		if e = reportUnlocked(tx, p.ID, rec.StudentID); e != nil {
			return e
		}
		var prev ReportDetails
		reportDecode(rec.Details, &prev)
		for key, value := range in.Details.Identity {
			if _, ok := reportIdentityLabels[key]; !ok {
				return fiber.NewError(400, "Kolom identitas tidak dikenal.")
			}
			if value == document.Details.Identity[key] {
				continue
			}
			valid, e := validateReportIdentityField(key, value)
			if e != nil {
				return e
			}
			if prev.Identity == nil {
				prev.Identity = map[string]string{}
			}
			prev.Identity[key] = valid
		}
		in.Details.Identity = prev.Identity
		if e = reportPreparePromotion(k.Jenjang, p.Semester, prev, &in.Details, in.UpdatePromotion); e != nil {
			return e
		}
		if !reportExtrasEnabled(document.Config) && !reportExtrasEqual(prev.Extras, in.Details.Extras) {
			return fiber.NewError(400, "Aktifkan ekstrakurikuler pada pengaturan kelas sebelum mengubah kegiatannya")
		}
		in.Details.HistoricalAttendance = prev.HistoricalAttendance
		// A note/identity save, including from older clients, must not erase the recap.
		in.Details.ManualAttendance = prev.ManualAttendance
		in.Details.AttendanceFromExcel = prev.AttendanceFromExcel
		rec.Details = reportJSON(in.Details)
		rec.Status = "draft"
		return tx.Save(&rec).Error
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "catatan", p.ID)
	return c.JSON(p)
}
func (s *Server) reportSetStatus(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	if err = s.canManageKelas(c, k.ID); err != nil {
		return err
	}
	var in struct {
		Revision int    `json:"revision"`
		Status   string `json:"status"`
		Reason   string `json:"reason"`
	}
	if c.BodyParser(&in) != nil {
		return fiber.ErrBadRequest
	}
	if len(in.Reason) > 1000 {
		return fiber.NewError(400, "Alasan revisi terlalu panjang")
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if e := lockReportCPGrade(tx, k.TahunAjaranID, k.Jenjang); e != nil {
			return e
		}
		if e := reportLock(tx, &p, in.Revision); e != nil {
			return e
		}
		d, rec, e := s.buildReport(tx, k, p, c.Params("studentId"))
		if e != nil {
			return e
		}
		switch in.Status {
		case "ready":
			if rec.Status != "draft" && rec.Status != "ready" {
				return fiber.ErrConflict
			}
		case "final":
			if rec.Status != "draft" && rec.Status != "ready" {
				return fiber.NewError(409, "Rapor sudah final atau terbit")
			}
			if len(d.Issues) > 0 {
				return fiber.NewError(409, strings.Join(d.Issues, "; "))
			}
			rec.Version++
			rec.Snapshot = reportJSON(d)
		case "published":
			if rec.Status != "final" {
				return fiber.NewError(409, "Finalkan rapor terlebih dahulu")
			}
		case "draft":
			if (rec.Status == "final" || rec.Status == "published") && strings.TrimSpace(in.Reason) == "" {
				return fiber.NewError(400, "Alasan revisi wajib diisi")
			}
			rec.Snapshot = ""
		default:
			return fiber.ErrBadRequest
		}
		rec.Status = in.Status
		if e := tx.Save(&rec).Error; e != nil {
			return e
		}
		if in.Status == "final" {
			return tx.Create(&ReportRevision{RecordID: rec.ID, Version: rec.Version, Snapshot: rec.Snapshot}).Error
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "status:"+in.Status+":"+in.Reason, p.ID+"/"+c.Params("studentId"))
	return c.JSON(p)
}

func (s *Server) reportParent(c *fiber.Ctx) error {
	if _, err := s.verifyOrangTuaAnak(c, c.Params("id")); err != nil {
		return err
	}
	records := []ReportRecord{}
	if err := s.db.Where("student_id = ? AND status = ?", c.Params("id"), "published").Order("created_at desc").Find(&records).Error; err != nil {
		return err
	}
	out := []fiber.Map{}
	for _, rec := range records {
		var d ReportDocument
		if err := json.Unmarshal([]byte(rec.Snapshot), &d); err != nil {
			return err
		}
		out = append(out, fiber.Map{"id": rec.ID, "version": rec.Version, "document": d})
	}
	return c.JSON(out)
}
func (s *Server) reportParentPrint(c *fiber.Ctx) error {
	if _, err := s.verifyOrangTuaAnak(c, c.Params("id")); err != nil {
		return err
	}
	var rec ReportRecord
	if err := s.db.Where("id = ? AND student_id = ? AND status = ?", c.Params("reportId"), c.Params("id"), "published").First(&rec).Error; err != nil {
		return fiber.ErrNotFound
	}
	var d ReportDocument
	if err := json.Unmarshal([]byte(rec.Snapshot), &d); err != nil {
		return err
	}
	var period ReportPeriod
	if err := s.db.Select("config").Limit(1).Find(&period, "id = ?", rec.PeriodID).Error; err != nil {
		return err
	}
	return reportSendPDF(c, []ReportDocument{d}, "rapor", "", period.savedSubjectOrder())
}

func reportRoman(n int) string {
	v := []string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}
	if n >= 1 && n <= 12 {
		return v[n]
	}
	return fmt.Sprint(n)
}
