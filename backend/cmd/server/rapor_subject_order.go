package main

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const reportSubjectOrderID = 1

type ReportSubjectOrderSettings struct {
	ID       int `gorm:"primaryKey;autoIncrement:false"`
	Revision int
	Subjects string `gorm:"type:text;not null"`
}

func defaultReportSubjectGroup(name string) string {
	if strings.Contains(strings.ToLower(name), "pemberdayaan") || strings.EqualFold(name, "Keterampilan") {
		return "pemberdayaan"
	}
	return "umum"
}

func (s *Server) readReportSubjectOrder() (int, []ReportSubjectConfig, error) {
	var settings ReportSubjectOrderSettings
	if err := s.db.Limit(1).Find(&settings, "id = ?", reportSubjectOrderID).Error; err != nil {
		return 0, nil, err
	}
	if settings.ID == 0 {
		return 0, nil, nil
	}
	var order []ReportSubjectConfig
	if err := json.Unmarshal([]byte(settings.Subjects), &order); err != nil {
		return 0, nil, err
	}
	return settings.Revision, order, nil
}

func (s *Server) reportPrintSubjectOrder(period ReportPeriod) ([]ReportSubjectConfig, error) {
	_, order, err := s.readReportSubjectOrder()
	if err != nil || len(order) > 0 {
		return order, err
	}
	var config ReportConfig
	reportDecode(period.Config, &config)
	return config.Subjects, nil
}

func (s *Server) reportGlobalSubjectOrder(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	c.Set("Cache-Control", "no-store")
	var catalog []MataPelajaran
	if err := s.db.Select("id", "nama_mapel").Order("LOWER(nama_mapel), id").Find(&catalog).Error; err != nil {
		return err
	}
	names := make(map[string]string, len(catalog))
	for _, subject := range catalog {
		names[subject.ID] = subject.NamaMapel
	}
	if c.Method() == fiber.MethodGet {
		revision, saved, err := s.readReportSubjectOrder()
		if err != nil {
			return err
		}
		subjects := make([]ReportSubjectConfig, 0, len(catalog))
		for _, subject := range saved {
			if name, ok := names[subject.MapelID]; ok {
				subject.Name = name
				subjects = append(subjects, subject)
				delete(names, subject.MapelID)
			}
		}
		for _, subject := range catalog {
			if _, ok := names[subject.ID]; ok {
				subjects = append(subjects, ReportSubjectConfig{MapelID: subject.ID, Name: subject.NamaMapel, Group: defaultReportSubjectGroup(subject.NamaMapel)})
			}
		}
		sort.SliceStable(subjects, func(i, j int) bool {
			return subjects[i].Group != "pemberdayaan" && subjects[j].Group == "pemberdayaan"
		})
		return c.JSON(fiber.Map{"revision": revision, "subjects": subjects})
	}

	var input struct {
		Revision int                   `json:"revision"`
		Subjects []ReportSubjectConfig `json:"subjects"`
	}
	if c.BodyParser(&input) != nil || input.Revision < 0 || len(input.Subjects) == 0 {
		return fiber.NewError(400, "Daftar mapel tidak valid.")
	}
	if len(input.Subjects) != len(names) {
		return fiber.NewError(409, "Daftar mapel berubah. Muat ulang sebelum menyimpan.")
	}
	for i, subject := range input.Subjects {
		name, ok := names[subject.MapelID]
		if !ok || (subject.Group != "umum" && subject.Group != "pemberdayaan") {
			return fiber.NewError(400, "Daftar mapel tidak valid.")
		}
		input.Subjects[i].Name = name
		delete(names, subject.MapelID)
	}
	settings := ReportSubjectOrderSettings{ID: reportSubjectOrderID, Revision: input.Revision + 1, Subjects: reportJSON(input.Subjects)}
	var result *gorm.DB
	if input.Revision == 0 {
		result = s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&settings)
	} else {
		result = s.db.Model(&ReportSubjectOrderSettings{}).Where("id = ? AND revision = ?", settings.ID, input.Revision).
			Updates(map[string]interface{}{"revision": settings.Revision, "subjects": settings.Subjects})
	}
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fiber.NewError(409, "Urutan mapel sudah diubah. Muat ulang sebelum menyimpan.")
	}
	s.reportAudit(c, "global_subject_order", "all")
	return c.JSON(fiber.Map{"revision": settings.Revision, "subjects": input.Subjects})
}
