package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const (
	reportClassExcelKind       = "rapor-rombel-v1"
	reportExcelAttendanceSheet = "Presensi"
	reportExcelExtrasSheet     = "Ekstrakurikuler"
	reportClassExcelStale      = "Data sudah berubah di LMS. Unduh template rapor terbaru sebelum mengimpor."
	maxReportStudentExtras     = 10
)

var reportExcelAttendanceHeaders = []string{"Sakit (hari)", "Izin (hari)", "Alpa (hari)"}

type reportClassExcelSubject struct {
	MapelID, Sheet, Name string
	Labels               []string
	Scores               [][]*float64
}

type reportClassExcelDetails struct {
	Attendance *ReportAttendanceCounts
	Historical bool
	Extras     []ReportExtra
}

type reportClassExcelManifest struct {
	Kind, CPDigest, AttendanceMode string
	Scope                          ReportScope
	Students                       []reportExcelRow
	Subjects                       []reportClassExcelSubject
	Details                        map[string]reportClassExcelDetails
	ExtrasEnabled                  bool
}

type reportClassExcelResult struct {
	Scores     int `json:"scores"`
	Attendance int `json:"attendance"`
	Extras     int `json:"extras"`
	periodID   string
}

func (s *Server) reportClassExcelContext(db *gorm.DB, k Kelas, p ReportPeriod) (ReportConfig, map[string]reportCPGrid, string, error) {
	cfg, err := s.reportConfig(db, k, p)
	if err != nil {
		return cfg, nil, "", err
	}
	var linked []string
	if err = db.Model(&KelasMapel{}).Where("kelas_id = ?", k.ID).Pluck("mapel_id", &linked).Error; err != nil {
		return cfg, nil, "", err
	}
	cfg.Subjects = slices.DeleteFunc(cfg.Subjects, func(subject ReportSubjectConfig) bool {
		return !slices.Contains(linked, subject.MapelID)
	})
	grids, err := reportCPGrids(db, k, p, cfg.Subjects)
	if err != nil {
		return cfg, nil, "", err
	}
	_, digest := reportExcelLockState(p, cfg.Subjects, grids)
	return cfg, grids, digest, nil
}

func (s *Server) reportClassExcelScope(c *fiber.Ctx) (Kelas, ReportPeriod, error) {
	if c.Locals("role") != "guru" {
		return Kelas{}, ReportPeriod{}, fiber.ErrForbidden
	}
	k, p, err := s.reportScope(c, true)
	if err == nil {
		err = s.canManageKelas(c, k.ID)
	}
	return k, p, err
}

func reportClassExcelRecords(db *gorm.DB, p ReportPeriod) (map[string]ReportRecord, error) {
	records := map[string]ReportRecord{}
	if p.ID == "" {
		return records, nil
	}
	var stored []ReportRecord
	if err := db.Where("period_id = ?", p.ID).Find(&stored).Error; err != nil {
		return nil, err
	}
	for _, rec := range stored {
		records[rec.StudentID] = rec
	}
	return records, nil
}

func reportClassExcelAttendance(cfg ReportConfig, details ReportDetails) *ReportAttendanceCounts {
	if reportAttendanceMode(cfg) == "excel" {
		return details.excelCounts()
	}
	return nil
}

func (s *Server) reportDownloadClassExcel(c *fiber.Ctx) error {
	k, p, err := s.reportClassExcelScope(c)
	if err != nil {
		return err
	}
	cfg, grids, digest, err := s.reportClassExcelContext(s.db, k, p)
	if err != nil {
		return err
	}
	c.Set("Cache-Control", "private, no-store")
	if digest == "" {
		missing := []fiber.Map{}
		for _, subject := range cfg.Subjects {
			grid := grids[subject.MapelID]
			if reportExcelCPComplete(grid) {
				continue
			}
			teacher, err := reportCPTeacherName(s.db, k, subject.MapelID, grid)
			if err != nil {
				return err
			}
			missing = append(missing, fiber.Map{"name": subject.Name, "teacher": teacher})
		}
		message := "Lengkapi CP mata pelajaran berikut sebelum mengunduh template."
		if len(cfg.Subjects) == 0 {
			message = "Tetapkan mata pelajaran untuk rombel ini sebelum mengunduh template."
		}
		return c.Status(409).JSON(fiber.Map{"error": message, "missing": missing})
	}
	manifest, err := s.reportBuildClassExcelManifest(k, p, cfg, grids, digest)
	if err != nil {
		return err
	}
	f, err := s.reportClassExcelWorkbook(k, manifest)
	if err != nil {
		return err
	}
	defer f.Close()
	c.Attachment(fmt.Sprintf("template-rapor-kelas-%d-%s-%s.xlsx", k.Jenjang, sanitizeFilename(k.NamaRombel), p.Semester))
	return f.Write(c.Response().BodyWriter())
}

func (s *Server) reportBuildClassExcelManifest(k Kelas, p ReportPeriod, cfg ReportConfig, grids map[string]reportCPGrid, digest string) (reportClassExcelManifest, error) {
	manifest := reportClassExcelManifest{
		Kind: reportClassExcelKind, Scope: p.ReportScope, CPDigest: digest,
		AttendanceMode: reportAttendanceMode(cfg), ExtrasEnabled: reportExtrasEnabled(cfg),
		Details: map[string]reportClassExcelDetails{},
	}
	students, err := s.reportRoster(s.db, k)
	if err != nil {
		return manifest, err
	}
	records, err := reportClassExcelRecords(s.db, p)
	if err != nil {
		return manifest, err
	}
	for _, student := range students {
		rec := records[student.ID]
		if rec.Status == "final" || rec.Status == "published" {
			continue
		}
		manifest.Students = append(manifest.Students, reportExcelRow{ID: student.ID, Name: student.Nama, NIS: student.NIS})
		var details ReportDetails
		reportDecode(rec.Details, &details)
		manifest.Details[student.ID] = reportClassExcelDetails{
			Attendance: reportClassExcelAttendance(cfg, details), Historical: details.HistoricalAttendance != nil, Extras: details.Extras,
		}
	}
	if len(manifest.Students) == 0 {
		return manifest, fiber.NewError(409, "Tidak ada peserta didik dengan rapor yang bisa diedit.")
	}
	for i, subject := range cfg.Subjects {
		grid := grids[subject.MapelID]
		scores, err := reportExcelScores(s.db, grid)
		if err != nil {
			return manifest, err
		}
		tab := reportClassExcelSubject{MapelID: subject.MapelID, Name: subject.Name, Sheet: reportClassExcelSheetName(i, subject.Name)}
		for _, cp := range grid.CPs {
			tab.Labels = append(tab.Labels, cp.Label)
		}
		for _, student := range manifest.Students {
			row := make([]*float64, len(grid.CPs))
			for j, cp := range grid.CPs {
				row[j] = scores[reportExcelScoreKey{student.ID, cp.ID}].Value
			}
			tab.Scores = append(tab.Scores, row)
		}
		manifest.Subjects = append(manifest.Subjects, tab)
	}
	return manifest, nil
}

func reportClassExcelSheetName(index int, name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune("[]:*?/\\'", r) || r < 32 {
			return ' '
		}
		return r
	}, name)
	title := []rune(fmt.Sprintf("%02d %s", index+1, strings.TrimSpace(name)))
	return strings.TrimSpace(string(title[:min(len(title), 31)]))
}

func (manifest reportClassExcelManifest) scoreManifest(tab reportClassExcelSubject) reportExcelManifest {
	students := slices.Clone(manifest.Students)
	for i := range students {
		students[i].Values = tab.Scores[i]
	}
	return reportExcelManifest{Scope: manifest.Scope, Labels: tab.Labels, Students: students}
}

func (manifest reportClassExcelManifest) attendanceStudents() []reportExcelRow {
	return slices.DeleteFunc(slices.Clone(manifest.Students), func(student reportExcelRow) bool {
		return manifest.Details[student.ID].Historical
	})
}

func (manifest reportClassExcelManifest) extrasStudents() []reportExcelRow {
	if manifest.ExtrasEnabled {
		return manifest.Students
	}
	return nil
}

func reportExcelExtrasHeaders() []string {
	headers := make([]string, 0, 2*maxReportStudentExtras)
	for i := 1; i <= maxReportStudentExtras; i++ {
		headers = append(headers, fmt.Sprintf("Kegiatan %d", i), fmt.Sprintf("Keterangan %d", i))
	}
	return headers
}

func (s *Server) reportClassExcelWorkbook(k Kelas, manifest reportClassExcelManifest) (*excelize.File, error) {
	f := excelize.NewFile()
	if err := s.writeReportClassExcelWorkbook(f, k, manifest); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (s *Server) writeReportClassExcelWorkbook(f *excelize.File, k Kelas, manifest reportClassExcelManifest) error {
	for i, tab := range manifest.Subjects {
		if i == 0 {
			if err := f.SetSheetName("Sheet1", tab.Sheet); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(tab.Sheet); err != nil {
			return err
		}
		if err := writeReportExcelScoreSheet(f, tab.Sheet, k, tab.Name, manifest.scoreManifest(tab)); err != nil {
			return err
		}
	}
	attendance := manifest.attendanceStudents()
	if _, err := f.NewSheet(reportExcelAttendanceSheet); err != nil {
		return err
	}
	hint := "Kosongkan sheet ini. Untuk mengisi presensi, minta admin memilih Template Excel lalu unduh ulang."
	if manifest.AttendanceMode == "excel" {
		hint = "Isi Sakit, Izin, dan Alpa sekaligus (0–366 hari, total maks. 366). Baris kosong mempertahankan rekap. Rekap historis tidak ditampilkan."
	}
	if err := writeReportExcelTable(f, reportExcelAttendanceSheet, k, manifest.Scope, "Rekap presensi rapor",
		hint,
		reportExcelAttendanceHeaders, attendance, func(i int) []any {
			if counts := manifest.Details[attendance[i].ID].Attendance; counts != nil {
				return []any{counts.Sakit, counts.Izin, counts.Alpa}
			}
			return make([]any, 3)
		}, 17, 366, excelize.DataValidationTypeWhole); err != nil {
		return err
	}
	if _, err := f.NewSheet(reportExcelExtrasSheet); err != nil {
		return err
	}
	extraInstructions := "Isi nama kegiatan dan keterangannya, hingga 10 kegiatan per siswa. Sel kosong mempertahankan isian. Hapus kegiatan melalui LMS."
	if !manifest.ExtrasEnabled {
		extraInstructions = "Ekstrakurikuler dinonaktifkan di pengaturan rapor kelas ini."
	}
	if err := writeReportExcelTable(f, reportExcelExtrasSheet, k, manifest.Scope, "Kegiatan ekstrakurikuler",
		extraInstructions, reportExcelExtrasHeaders(), manifest.extrasStudents(), func(i int) []any {
			row := make([]any, 2*maxReportStudentExtras)
			details := manifest.Details[manifest.Students[i].ID]
			for j, extra := range details.Extras[:min(len(details.Extras), maxReportStudentExtras)] {
				row[2*j], row[2*j+1] = extra.Name, extra.Description
			}
			return row
		}, 25, 0, 0); err != nil {
		return err
	}
	if _, err := f.NewSheet(reportExcelMetadata); err != nil {
		return err
	}
	return s.writeReportExcelManifest(f, manifest)
}

type reportClassExcelDetailChange struct {
	Attendance     *ReportAttendanceCounts
	AttendanceCell string
	Extras         []ReportExtra
	ExtrasCell     string
}

func readReportClassExcelDetails(f *excelize.File, manifest reportClassExcelManifest) (map[string]reportClassExcelDetailChange, error) {
	changes := map[string]reportClassExcelDetailChange{}
	err := readReportExcelTable(f, reportExcelAttendanceSheet, reportExcelAttendanceHeaders, manifest.attendanceStudents(), func(student reportExcelRow, index int, values []string) error {
		if values[0] == "" && values[1] == "" && values[2] == "" {
			return nil
		}
		var counts [3]int
		for i, value := range values {
			var err error
			counts[i], err = strconv.Atoi(value)
			if err != nil || counts[i] < 0 || counts[i] > 366 {
				cell := reportExcelAttendanceSheet + "!" + reportExcelCell(reportExcelFirstCP+i, index)
				return fiber.NewError(400, cell+": isi ketiga kolom dengan bilangan bulat 0–366 hari.")
			}
		}
		cell := reportExcelAttendanceSheet + "!" + reportExcelCell(reportExcelFirstCP, index)
		if counts[0]+counts[1]+counts[2] > 366 {
			return fiber.NewError(400, cell+": total Sakit, Izin, dan Alpa maksimal 366 hari.")
		}
		next := ReportAttendanceCounts{Sakit: counts[0], Izin: counts[1], Alpa: counts[2]}
		if !reportExcelAttendanceEqual(manifest.Details[student.ID].Attendance, &next) {
			changes[student.ID] = reportClassExcelDetailChange{Attendance: &next, AttendanceCell: cell}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = readReportExcelTable(f, reportExcelExtrasSheet, reportExcelExtrasHeaders(), manifest.extrasStudents(), func(student reportExcelRow, index int, values []string) error {
		base := manifest.Details[student.ID].Extras
		next := make([]ReportExtra, 0, maxReportStudentExtras)
		for i := 0; i < maxReportStudentExtras; i++ {
			var extra ReportExtra
			if i < len(base) {
				extra = base[i]
			}
			name, description := values[2*i], values[2*i+1]
			if name != "" && name != strings.TrimSpace(extra.Name) {
				extra.Name = name
			}
			if description != "" && description != strings.TrimSpace(extra.Description) {
				extra.Description = description
			}
			if extra.Name != "" || extra.Description != "" {
				next = append(next, extra)
			}
		}
		if len(base) > maxReportStudentExtras {
			next = append(next, base[maxReportStudentExtras:]...)
		}
		if reportExtrasEqual(base, next) {
			return nil
		}
		cell := reportExcelExtrasSheet + "!" + reportExcelCell(reportExcelFirstCP, index)
		if err := reportValidateExtras(next); err != nil {
			return fiber.NewError(400, cell+": "+err.Error())
		}
		change := changes[student.ID]
		change.Extras, change.ExtrasCell = next, cell
		changes[student.ID] = change
		return nil
	})
	return changes, err
}

func reportExcelAttendanceEqual(a, b *ReportAttendanceCounts) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func (s *Server) reportUploadClassExcel(c *fiber.Ctx) error {
	k, p, err := s.reportClassExcelScope(c)
	if err != nil {
		return err
	}
	f, err := openReportExcelUpload(c)
	if err != nil {
		return err
	}
	defer f.Close()
	var manifest reportClassExcelManifest
	if err = s.decodeReportExcelManifest(f, &manifest); err != nil {
		return err
	}
	if manifest.Kind != reportClassExcelKind || manifest.Scope != p.ReportScope {
		return fiber.NewError(400, "Gunakan template rapor gabungan dari rombel dan semester ini.")
	}
	scores := make(map[string][]reportExcelChange, len(manifest.Subjects))
	for _, tab := range manifest.Subjects {
		scores[tab.MapelID], err = readReportExcelScoreChanges(f, tab.Sheet, manifest.scoreManifest(tab))
		if err != nil {
			return err
		}
	}
	details, err := readReportClassExcelDetails(f, manifest)
	if err != nil {
		return err
	}
	result, err := s.applyReportClassExcel(k, manifest, scores, details)
	if err != nil {
		return err
	}
	if result.Scores+result.Attendance+result.Extras > 0 {
		s.reportAudit(c, "impor_excel_rombel", result.periodID)
	}
	return c.JSON(result)
}

func (s *Server) applyReportClassExcel(k Kelas, manifest reportClassExcelManifest, scores map[string][]reportExcelChange, details map[string]reportClassExcelDetailChange) (reportClassExcelResult, error) {
	var result reportClassExcelResult
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockReportCPGrade(tx, k.TahunAjaranID, k.Jenjang); err != nil {
			return err
		}
		p, err := reportReadPeriod(tx, manifest.Scope)
		if err != nil {
			return err
		}
		cfg, grids, digest, err := s.reportClassExcelContext(tx, k, p)
		if err != nil {
			return err
		}
		if digest == "" || digest != manifest.CPDigest {
			return fiber.NewError(409, "Daftar CP atau mata pelajaran berubah. Unduh template rapor terbaru.")
		}
		roster, err := s.reportRoster(tx, k)
		if err != nil {
			return err
		}
		valid := make(map[string]bool, len(roster))
		for _, student := range roster {
			valid[student.ID] = true
		}
		locked := false
		lock := func() error {
			if locked {
				return nil
			}
			if err := reportLock(tx, &p, p.Revision); err != nil {
				return err
			}
			locked = true
			result.periodID = p.ID
			return nil
		}
		for _, tab := range manifest.Subjects {
			changes := scores[tab.MapelID]
			if len(changes) == 0 {
				continue
			}
			grid := grids[tab.MapelID]
			bound := false
			saved, err := applyReportExcelGridChanges(tx, grid, changes, valid, func(cp *ReportCP, change reportExcelChange) error {
				if err := lock(); err != nil {
					return err
				}
				if err := reportUnlocked(tx, p.ID, change.StudentID); err != nil {
					return err
				}
				if !bound {
					if err := reportBindCPPokjar(tx, p.ID, tab.MapelID, grid.Pokjar.ID); err != nil {
						return err
					}
					bound = true
				}
				cp.PeriodID = p.ID
				return nil
			})
			if err != nil {
				return err
			}
			result.Scores += saved
		}
		if len(details) == 0 {
			return nil
		}
		records, err := reportClassExcelRecords(tx, p)
		if err != nil {
			return err
		}
		for _, student := range manifest.Students {
			change, exists := details[student.ID]
			if !exists {
				continue
			}
			if !valid[student.ID] {
				return fiber.NewError(409, "Daftar siswa berubah. Unduh template rapor terbaru.")
			}
			rec := records[student.ID]
			var current ReportDetails
			reportDecode(rec.Details, &current)
			base := manifest.Details[student.ID]
			attendanceChanged := change.Attendance != nil && !reportExcelAttendanceEqual(reportClassExcelAttendance(cfg, current), change.Attendance)
			extrasChanged := change.Extras != nil && !reportExtrasEqual(current.Extras, change.Extras)
			if !attendanceChanged && !extrasChanged {
				continue
			}
			if attendanceChanged {
				if current.HistoricalAttendance != nil {
					return fiber.NewError(409, change.AttendanceCell+": rekap presensi historis tetap dipertahankan.")
				}
				if manifest.AttendanceMode != "excel" || reportAttendanceMode(cfg) != "excel" {
					return fiber.NewError(409, change.AttendanceCell+": pilih Template Excel di Presensi rapor lalu unduh ulang template. Untuk mengimpor nilai saja, kosongkan isian presensi.")
				}
				if !reportExcelAttendanceEqual(reportClassExcelAttendance(cfg, current), base.Attendance) {
					return fiber.NewError(409, change.AttendanceCell+": "+reportClassExcelStale)
				}
				current.ManualAttendance = current.manualCounts()
				current.ExcelAttendance = change.Attendance
				current.AttendanceFromExcel = false
				result.Attendance++
			}
			if extrasChanged {
				if !reportExtrasEnabled(cfg) || !reportExtrasEqual(current.Extras, base.Extras) {
					return fiber.NewError(409, change.ExtrasCell+": "+reportClassExcelStale)
				}
				current.Extras = change.Extras
				result.Extras++
			}
			if err := lock(); err != nil {
				return err
			}
			if err := reportUnlocked(tx, p.ID, student.ID); err != nil {
				return err
			}
			rec.PeriodID, rec.StudentID, rec.Status, rec.Details = p.ID, student.ID, "draft", reportJSON(current)
			if err := tx.Save(&rec).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}
