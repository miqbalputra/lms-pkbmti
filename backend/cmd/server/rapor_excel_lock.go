package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const reportExcelUnlocked = "unlocked"
const reportExcelLockIssue = "Admin perlu mengunci ulang CP semua mapel sebelum rapor bisa difinalkan"

type reportExcelState struct {
	Complete    bool     `json:"complete"`
	Locked      bool     `json:"locked"`
	HasLock     bool     `json:"hasLock"`
	NeedsRelock bool     `json:"needsRelock"`
	Missing     []string `json:"missing"`
}

type reportExcelSubjectCPs struct {
	MapelID string
	CPs     []reportCPDefinition
}

func reportExcelCPKey(cp ReportCP) string {
	if cp.SharedCPID != "" {
		return cp.SharedCPID
	}
	return cp.ID
}

func reportExcelLockState(p ReportPeriod, subjects []ReportSubjectConfig, grids map[string]reportCPGrid) (reportExcelState, string) {
	state := reportExcelState{
		Missing:     []string{},
		HasLock:     p.CPExcelLock != "" && p.CPExcelLock != reportExcelUnlocked,
		NeedsRelock: p.CPExcelLock != "",
	}
	definitions := make([]reportExcelSubjectCPs, 0, len(subjects))
	for _, subject := range subjects {
		row := reportExcelSubjectCPs{MapelID: subject.MapelID}
		grid := grids[subject.MapelID]
		complete := reportExcelCPComplete(grid)
		for _, cp := range grid.CPs {
			row.CPs = append(row.CPs, reportCPDefinition{ID: reportExcelCPKey(cp), Label: cp.Label})
		}
		if !complete {
			state.Missing = append(state.Missing, subject.Name)
		}
		definitions = append(definitions, row)
	}
	if len(subjects) == 0 || len(state.Missing) > 0 {
		return state, ""
	}
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].MapelID < definitions[j].MapelID })
	sum := sha256.Sum256([]byte(reportJSON(definitions)))
	digest := hex.EncodeToString(sum[:])
	version, stored, _ := strings.Cut(p.CPExcelLock, ":")
	state.Complete = true
	state.Locked = version != "" && stored == digest
	state.NeedsRelock = state.NeedsRelock && !state.Locked
	return state, digest
}

func reportExcelCPComplete(grid reportCPGrid) bool {
	if len(grid.CPs) == 0 {
		return false
	}
	for _, cp := range grid.CPs {
		if strings.TrimSpace(cp.Label) == "" {
			return false
		}
	}
	return true
}

func reportCPTeacherName(db *gorm.DB, k Kelas, subject string, grid reportCPGrid) (string, error) {
	classes := reportCPGradeClasses(db, k.TahunAjaranID, k.Jenjang)
	teachers := reportCPTeachers(db, classes)
	var owner string
	switch {
	case grid.Rombel.ID != "":
		owner = grid.Rombel.UserID
		teachers = reportCPRombelTeachers(db, k.ID, subject)
	case grid.Pokjar.ID != "":
		owner = grid.Pokjar.UserID
		teachers = reportCPTeachers(db, classes.Where("pokjar_id = ?", grid.Pokjar.PokjarID))
	default:
		owners, err := loadReportCPSubjectOwners(db, k.TahunAjaranID, k.Jenjang)
		if err != nil {
			return "", err
		}
		owner = owners.userID(subject)
	}
	if owner == "" {
		return "", nil
	}
	var names []string
	err := teachers.Where("users.id = ?", owner).Pluck("tutors.nama", &names).Error
	if len(names) == 0 {
		return "", err
	}
	return names[0], err
}

func reportCPGrids(db *gorm.DB, k Kelas, p ReportPeriod, subjects []ReportSubjectConfig) (map[string]reportCPGrid, error) {
	grids := make(map[string]reportCPGrid, len(subjects))
	for _, subject := range subjects {
		grid, err := reportEffectiveCPs(db, k, p, subject.MapelID)
		if err != nil {
			return nil, err
		}
		grids[subject.MapelID] = grid
	}
	return grids, nil
}

func reportReadPeriod(db *gorm.DB, scope ReportScope) (ReportPeriod, error) {
	p := ReportPeriod{ReportScope: scope}
	err := db.Where("kelas_id = ? AND tahun_ajaran_id = ? AND semester = ?", scope.KelasID, scope.TahunAjaranID, scope.Semester).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return p, err
}

func (s *Server) reportSetExcelLock(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	var in struct {
		Revision int   `json:"revision"`
		Locked   *bool `json:"locked"`
	}
	if c.BodyParser(&in) != nil || in.Locked == nil {
		return fiber.ErrBadRequest
	}
	changed := false
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if e := lockReportCPGrade(tx, k.TahunAjaranID, k.Jenjang); e != nil {
			return e
		}
		var e error
		p, e = reportReadPeriod(tx, p.ReportScope)
		if e != nil {
			return e
		}
		cfg, e := s.reportConfig(tx, k, p)
		if e != nil {
			return e
		}
		grids, e := reportCPGrids(tx, k, p, cfg.Subjects)
		if e != nil {
			return e
		}
		state, digest := reportExcelLockState(p, cfg.Subjects, grids)
		if *in.Locked && !state.Complete {
			return fiber.NewError(409, "Lengkapi CP semua mapel sebelum mengunci")
		}
		if *in.Locked && state.Locked || !*in.Locked && (p.CPExcelLock == "" || p.CPExcelLock == reportExcelUnlocked) {
			return nil
		}
		if e = reportLock(tx, &p, in.Revision); e != nil {
			return e
		}
		p.CPExcelLock = reportExcelUnlocked
		if *in.Locked {
			for subject, grid := range grids {
				if e = reportBindCPPokjar(tx, p.ID, subject, grid.Pokjar.ID); e != nil {
					return e
				}
			}
			p.CPExcelLock = uuid.NewString() + ":" + digest
		}
		changed = true
		return tx.Model(&ReportPeriod{}).Where("id = ?", p.ID).Update("cp_excel_lock", p.CPExcelLock).Error
	})
	if err != nil {
		return err
	}
	if changed {
		action := "buka_kunci_cp_excel"
		if *in.Locked {
			action = "kunci_cp_excel"
		}
		s.reportAudit(c, action, p.ID)
	}
	return c.JSON(p)
}

func reportExcelLockedClasses(db *gorm.DB, periods *gorm.DB) ([]string, error) {
	locked := periods.Session(&gorm.Session{}).Select("kelas_id").Where("cp_excel_lock <> '' AND cp_excel_lock <> ?", reportExcelUnlocked)
	var classes []Kelas
	err := db.Where("id IN (?)", locked).
		Order("nama_rombel, id").Find(&classes).Error
	names := make([]string, 0, len(classes))
	for _, k := range classes {
		names = append(names, fmt.Sprintf("Kelas %d %s", k.Jenjang, k.NamaRombel))
	}
	return names, err
}
