package main

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ReportSemesterDate struct {
	TahunAjaranID string `gorm:"primaryKey"`
	Semester      string `gorm:"primaryKey"`
	Date          string `json:"date" gorm:"not null"`
}

func (cfg *ReportConfig) applySemesterDate(db *gorm.DB, year, semester string) error {
	cfg.GlobalDate = false
	if year == "" || !reportSemester(semester) {
		return nil
	}
	var setting ReportSemesterDate
	if err := db.Where("tahun_ajaran_id = ? AND semester = ?", year, semester).Limit(1).Find(&setting).Error; err != nil {
		return err
	}
	if setting.Date != "" {
		cfg.Date, cfg.GlobalDate = setting.Date, true
	}
	return nil
}

func (s *Server) reportSemesterDate(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	year, semester := c.Query("tahunAjaranId"), c.Query("semester")
	if year == "" || year != s.activeYearID() || !reportSemester(semester) {
		return fiber.NewError(400, "Pilih tahun ajaran aktif dan semester yang valid.")
	}
	c.Set("Cache-Control", "no-store")
	if c.Method() == fiber.MethodGet {
		var cfg ReportConfig
		if err := cfg.applySemesterDate(s.db, year, semester); err != nil {
			return err
		}
		return c.JSON(fiber.Map{"date": cfg.Date})
	}
	var input struct {
		Date string `json:"date"`
	}
	if c.BodyParser(&input) != nil {
		return fiber.ErrBadRequest
	}
	date, err := time.Parse("2006-01-02", input.Date)
	if err != nil || date.Year() == 0 {
		return fiber.NewError(400, "Pilih tanggal rapor yang valid.")
	}
	var sem Semester
	if err := s.db.Where("tahun_ajaran_id = ? AND nama_semester = ?", year, semester).Limit(1).Find(&sem).Error; err != nil {
		return err
	}
	if sem.IsArchived {
		return fiber.NewError(409, "Semester diarsipkan")
	}
	setting := ReportSemesterDate{TahunAjaranID: year, Semester: semester, Date: input.Date}
	if err := s.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "tahun_ajaran_id"}, {Name: "semester"}}, DoUpdates: clause.AssignmentColumns([]string{"date"})}).Create(&setting).Error; err != nil {
		return err
	}
	s.reportAudit(c, "semester_date", year+"/"+semester)
	return c.JSON(input)
}
