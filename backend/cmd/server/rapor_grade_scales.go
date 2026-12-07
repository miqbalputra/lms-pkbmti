package main

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type reportGradeScales struct {
	Math  ReportGradeScale `json:"mathGradeScale"`
	Other ReportGradeScale `json:"otherGradeScale"`
}

func (p ReportPeriod) effectiveGradeScales(legacy ReportConfig) reportGradeScales {
	var saved reportGradeScales
	reportDecode(p.GradeScales, &saved)
	if saved.Math.valid() && saved.Other.valid() {
		return saved
	}
	scales := reportGradeScales{Math: reportDefaultMathScale, Other: reportDefaultOtherScale}
	if legacy.MathGradeScale != nil && legacy.MathGradeScale.valid() {
		scales.Math = *legacy.MathGradeScale
	}
	if legacy.OtherGradeScale != nil && legacy.OtherGradeScale.valid() {
		scales.Other = *legacy.OtherGradeScale
	}
	return scales
}

type reportGradeScaleTarget struct {
	KelasID    string `json:"kelasId"`
	Revision   int    `json:"revision"`
	Jenjang    int    `json:"jenjang"`
	NamaRombel string `json:"namaRombel"`
	Pokjar     string `json:"pokjar"`
	reportGradeScales
}

func reportGradeScalePeriods(db *gorm.DB, year, semester string) (map[string]ReportPeriod, error) {
	var periods []ReportPeriod
	if err := db.Where("tahun_ajaran_id = ? AND semester = ?", year, semester).Find(&periods).Error; err != nil {
		return nil, err
	}
	byClass := make(map[string]ReportPeriod, len(periods))
	for _, period := range periods {
		byClass[period.KelasID] = period
	}
	return byClass, nil
}

func (s *Server) reportReadGradeScales(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	year, semester := c.Query("tahunAjaranId"), c.Query("semester")
	if year == "" || !reportSemester(semester) {
		return fiber.NewError(400, "Pilih tahun ajaran dan semester")
	}
	var classes []Kelas
	if err := s.db.Preload("Pokjar").Where("tahun_ajaran_id = ?", year).Order("jenjang, nama_rombel, id").Find(&classes).Error; err != nil {
		return err
	}
	periods, err := reportGradeScalePeriods(s.db, year, semester)
	if err != nil {
		return err
	}
	targets := make([]reportGradeScaleTarget, 0, len(classes))
	for _, class := range classes {
		p := periods[class.ID]
		var legacy ReportConfig
		reportDecode(p.Config, &legacy)
		targets = append(targets, reportGradeScaleTarget{
			KelasID: class.ID, Revision: p.Revision, Jenjang: class.Jenjang,
			NamaRombel: class.NamaRombel, Pokjar: class.Pokjar.NamaPokjar,
			reportGradeScales: p.effectiveGradeScales(legacy),
		})
	}
	return c.JSON(targets)
}

type reportGradeScaleInput struct {
	KKM            *int   `json:"kkm"`
	BMin           int    `json:"bMin"`
	AMin           int    `json:"aMin"`
	GrowthCategory string `json:"growthCategory"`
}

func (in reportGradeScaleInput) scale() ReportGradeScale {
	if in.KKM == nil {
		return ReportGradeScale{}
	}
	return ReportGradeScale{KKM: *in.KKM, BMin: in.BMin, AMin: in.AMin, GrowthCategory: in.GrowthCategory}
}

func (s *Server) reportSaveGradeScales(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	year, semester := c.Query("tahunAjaranId"), c.Query("semester")
	if year == "" || !reportSemester(semester) {
		return fiber.NewError(400, "Pilih tahun ajaran dan semester")
	}
	var in struct {
		Scope   string `json:"scope"`
		Targets []struct {
			KelasID  string `json:"kelasId"`
			Revision *int   `json:"revision"`
		} `json:"targets"`
		Math  reportGradeScaleInput `json:"mathGradeScale"`
		Other reportGradeScaleInput `json:"otherGradeScale"`
	}
	if c.BodyParser(&in) != nil || len(in.Targets) == 0 ||
		(in.Scope != "all" && in.Scope != "selected" && (in.Scope != "single" || len(in.Targets) != 1)) {
		return fiber.NewError(400, "Pilih rombel tujuan yang valid")
	}
	scales := reportGradeScales{Math: in.Math.scale(), Other: in.Other.scale()}
	if !scales.Math.valid() || !scales.Other.valid() {
		return fiber.NewError(400, "Rentang nilai harus memenuhi 0 ≤ KKM < batas B < batas A ≤ 100 dan kategori peningkatan harus valid")
	}
	expected := make(map[string]int, len(in.Targets))
	for _, target := range in.Targets {
		_, duplicate := expected[target.KelasID]
		if target.KelasID == "" || target.Revision == nil || *target.Revision < 0 || duplicate {
			return fiber.NewError(400, "Rombel atau versi pengaturan tidak valid")
		}
		expected[target.KelasID] = *target.Revision
	}
	var updated []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Keep the selected year and its archive status stable during the batch.
		var schoolYear TahunAjaran
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&schoolYear, "id = ?", year).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fiber.NewError(404, "Tahun ajaran tidak ditemukan")
			}
			return err
		}
		if !schoolYear.IsAktif {
			return fiber.NewError(409, "Tahun ajaran diarsipkan")
		}
		var sem Semester
		err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("tahun_ajaran_id = ? AND nama_semester = ?", year, semester).First(&sem).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if sem.IsArchived {
			return fiber.NewError(409, "Semester diarsipkan")
		}
		var classIDs []string
		if err = tx.Model(&Kelas{}).Where("tahun_ajaran_id = ?", year).Order("id").Pluck("id", &classIDs).Error; err != nil {
			return err
		}
		targetIDs := make([]string, 0, len(expected))
		for _, id := range classIDs {
			if _, ok := expected[id]; ok {
				targetIDs = append(targetIDs, id)
			}
		}
		if in.Scope == "all" && (len(targetIDs) != len(classIDs) || len(targetIDs) != len(expected)) {
			return fiber.NewError(409, "Daftar rombel berubah. Muat ulang sebelum menerapkan ke semua rombel")
		}
		if len(targetIDs) != len(expected) {
			return fiber.NewError(400, "Ada rombel yang tidak terdaftar pada tahun ajaran ini")
		}
		periods, err := reportGradeScalePeriods(tx, year, semester)
		if err != nil {
			return err
		}
		for _, id := range targetIDs {
			p := periods[id]
			if p.ID == "" {
				p.ReportScope = ReportScope{KelasID: id, TahunAjaranID: year, Semester: semester}
			}
			if err := reportLock(tx, &p, expected[id]); err != nil {
				return err
			}
			var missing int64
			if err := tx.Model(&ReportRecord{}).Where("period_id = ? AND status IN ? AND (snapshot IS NULL OR snapshot = '')", p.ID, []string{"final", "published"}).Count(&missing).Error; err != nil {
				return err
			}
			if missing > 0 {
				return fiber.NewError(409, "Ada rapor final tanpa salinan tersimpan. Pengaturan rombel tujuan belum diubah")
			}
			if err := tx.Model(&p).Update("grade_scales", reportJSON(scales)).Error; err != nil {
				return err
			}
			updated = append(updated, p.ID)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range updated {
		s.reportAudit(c, "rentang_nilai:"+in.Scope, id)
	}
	return c.JSON(fiber.Map{"updated": len(updated)})
}
