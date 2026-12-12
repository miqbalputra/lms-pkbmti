package main

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func (s *Server) reportFinalizeClass(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	if err = s.canManageKelas(c, k.ID); err != nil {
		return err
	}
	var in struct {
		Revision int `json:"revision"`
	}
	if c.BodyParser(&in) != nil {
		return fiber.ErrBadRequest
	}
	finalized := 0
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockReportCPGrade(tx, k.TahunAjaranID, k.Jenjang); err != nil {
			return err
		}
		if err := reportLock(tx, &p, in.Revision); err != nil {
			return err
		}
		roster, err := s.reportRoster(tx, k)
		if err != nil {
			return err
		}
		if len(roster) == 0 {
			return fiber.NewError(400, "Belum ada siswa di rombel ini")
		}
		var issues []string
		for _, student := range roster {
			d, rec, err := s.buildReport(tx, k, p, student.ID)
			if err != nil {
				return err
			}
			if rec.Status == "final" || rec.Status == "published" {
				continue
			}
			if len(d.Issues) > 0 {
				issues = append(issues, student.Nama+": "+strings.Join(d.Issues, "; "))
				continue
			}
			rec.Version++
			rec.Status = "final"
			rec.Snapshot = reportJSON(d)
			if err := tx.Save(&rec).Error; err != nil {
				return err
			}
			if err := tx.Create(&ReportRevision{RecordID: rec.ID, Version: rec.Version, Snapshot: rec.Snapshot}).Error; err != nil {
				return err
			}
			finalized++
		}
		if len(issues) > 0 {
			return fiber.NewError(409, "Lengkapi rapor berikut sebelum finalisasi rombel. "+strings.Join(issues, " | "))
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.reportAudit(c, "finalize_class", p.ID)
	return c.JSON(fiber.Map{"finalized": finalized, "period": p})
}
