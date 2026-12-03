package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const (
	reportExcelSheet     = "Nilai"
	reportExcelMetadata  = "_Template"
	reportExcelHeader    = 8
	reportExcelFirstCP   = 4
	reportExcelChunk     = 24000
	reportExcelFileLimit = 8 << 20
	reportExcelOldFile   = "Template sudah tidak berlaku. Unduh template terbaru setelah admin mengunci CP."
)

type reportExcelRow struct {
	ID, Name, NIS string
	Values        []*float64
}

type reportExcelManifest struct {
	Scope    ReportScope
	MapelID  string
	Lock     string
	Labels   []string
	Students []reportExcelRow
}

type reportExcelChange struct {
	StudentID   string
	Column      int
	Base, Value *float64
	Cell        string
}

type reportExcelScoreKey struct {
	StudentID, CPID string
}

func reportExcelCell(column, row int) string {
	cell, _ := excelize.CoordinatesToCellName(column, row)
	return cell
}

func reportExcelScoreEqual(a, b *float64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func (s *Server) reportExcelSignature(data []byte) []byte {
	mac := hmac.New(sha256.New, []byte(s.cfg.AccessSecret))
	mac.Write([]byte("rapor-excel-v1\x00"))
	mac.Write(data)
	return mac.Sum(nil)
}

func reportExcelHeaderLabel(index int, label string) string {
	return fmt.Sprintf("CP %d\n%s", index+1, label)
}

func (s *Server) reportExcelWorkbook(k Kelas, subject string, manifest reportExcelManifest) (*excelize.File, error) {
	f := excelize.NewFile()
	if err := writeReportExcelSheet(f, k, subject, manifest); err != nil {
		f.Close()
		return nil, err
	}
	if _, err := f.NewSheet(reportExcelMetadata); err != nil {
		f.Close()
		return nil, err
	}
	if err := s.writeReportExcelManifest(f, manifest); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func writeReportExcelSheet(f *excelize.File, k Kelas, subject string, manifest reportExcelManifest) error {
	if err := f.SetSheetName("Sheet1", reportExcelSheet); err != nil {
		return err
	}
	const font = "Helvetica Neue"
	if err := f.SetDefaultFont(font); err != nil {
		return err
	}
	showGrid := false
	if err := f.SetSheetView(reportExcelSheet, 0, &excelize.ViewOptions{ShowGridLines: &showGrid}); err != nil {
		return err
	}
	values := []struct{ cell, text string }{
		{"B2", "Input Nilai Rapor"},
		{"B3", reportExcelSheet},
		{"B5", subject},
		{"B6", fmt.Sprintf("Kelas %d %s, Semester %s, %s", k.Jenjang, k.NamaRombel, manifest.Scope.Semester, k.TahunAjaran.NamaTahunAjaran)},
		{"B7", "Isi angka 0–100 pada kolom CP. Sel kosong mempertahankan nilai di LMS."},
	}
	for _, value := range values {
		if err := f.SetCellStr(reportExcelSheet, value.cell, value.text); err != nil {
			return err
		}
	}
	headers := []interface{}{"Nama peserta didik", "NIS"}
	headerLines := 2
	for i, label := range manifest.Labels {
		text := reportExcelHeaderLabel(i, label)
		headers = append(headers, text)
		lines := 0
		for _, line := range strings.Split(text, "\n") {
			lines += max(1, (len([]rune(line))+24)/25)
		}
		headerLines = max(headerLines, lines)
	}
	headers = append(headers, "ID siswa")
	if err := f.SetSheetRow(reportExcelSheet, "B8", &headers); err != nil {
		return err
	}
	for i, student := range manifest.Students {
		row := []interface{}{student.Name, student.NIS}
		for _, value := range student.Values {
			if value == nil {
				row = append(row, nil)
			} else {
				row = append(row, *value)
			}
		}
		row = append(row, student.ID)
		if err := f.SetSheetRow(reportExcelSheet, reportExcelCell(2, reportExcelHeader+i+1), &row); err != nil {
			return err
		}
	}

	lastCP := reportExcelFirstCP + len(manifest.Labels) - 1
	lastLetter, _ := excelize.ColumnNumberToName(lastCP)
	idLetter, _ := excelize.ColumnNumberToName(lastCP + 1)
	for _, columns := range []struct {
		start, end string
		width      float64
	}{{"A", "A", 2}, {"B", "B", 35}, {"C", "C", 16}, {"D", lastLetter, 32}} {
		if err := f.SetColWidth(reportExcelSheet, columns.start, columns.end, columns.width); err != nil {
			return err
		}
	}
	if err := f.SetColVisible(reportExcelSheet, idLetter, false); err != nil {
		return err
	}
	if err := f.SetRowHeight(reportExcelSheet, 2, 23); err != nil {
		return err
	}
	if err := f.SetRowHeight(reportExcelSheet, reportExcelHeader, float64(8+headerLines*14)); err != nil {
		return err
	}
	lastRow := reportExcelHeader + len(manifest.Students)
	vertical := &excelize.Alignment{Vertical: "center"}
	for _, band := range []struct {
		start, end string
		style      excelize.Style
	}{
		{"B2", reportExcelCell(lastCP, 2), excelize.Style{Font: &excelize.Font{Family: font, Size: 14, Bold: true, Color: "233B50"}, Alignment: vertical, Border: []excelize.Border{{Type: "bottom", Color: "B2C7D4", Style: 1}}}},
		{"B3", reportExcelCell(lastCP, 7), excelize.Style{Font: &excelize.Font{Family: font, Size: 10, Color: "233B50"}, Alignment: vertical}},
		{"B8", reportExcelCell(lastCP, 8), excelize.Style{Font: &excelize.Font{Family: font, Size: 10, Bold: true, Color: "233B50"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E9F0F4"}}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}}},
		{"B9", reportExcelCell(3, lastRow), excelize.Style{Font: &excelize.Font{Family: font, Size: 10}, Alignment: vertical}},
		{"D9", reportExcelCell(lastCP, lastRow), excelize.Style{Font: &excelize.Font{Family: font, Size: 10}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF4D9"}}, Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"}}},
	} {
		style, err := f.NewStyle(&band.style)
		if err != nil {
			return err
		}
		if err = f.SetCellStyle(reportExcelSheet, band.start, band.end, style); err != nil {
			return err
		}
	}
	if err := f.SetPanes(reportExcelSheet, &excelize.Panes{
		Freeze: true, XSplit: 3, YSplit: reportExcelHeader, TopLeftCell: "D9", ActivePane: "bottomRight",
		Selection: []excelize.Selection{{SQRef: "D9", ActiveCell: "D9", Pane: "bottomRight"}},
	}); err != nil {
		return err
	}
	mode, iterate, iterations := "autoNoTable", true, uint(100)
	// Omit the delta to use Excel's default of 0.001. Excelize v2.9.1
	// cannot write the optional floating-point field through SetCalcProps.
	if err := f.SetCalcProps(&excelize.CalcPropsOptions{CalcMode: &mode, Iterate: &iterate, IterateCount: &iterations}); err != nil {
		return err
	}
	validation := excelize.NewDataValidation(true)
	validation.SetSqref("D9:" + reportExcelCell(lastCP, lastRow))
	if err := validation.SetRange(0, 100, excelize.DataValidationTypeDecimal, excelize.DataValidationOperatorBetween); err != nil {
		return err
	}
	validation.SetError(excelize.DataValidationErrorStyleStop, "Nilai di luar rentang", "Masukkan angka antara 0 dan 100.")
	return f.AddDataValidation(reportExcelSheet, validation)
}

func (s *Server) writeReportExcelManifest(f *excelize.File, manifest reportExcelManifest) error {
	raw, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if err = f.SetCellStr(reportExcelMetadata, "A1", hex.EncodeToString(s.reportExcelSignature(raw))); err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	for i, row := 0, 2; i < len(encoded); i, row = i+reportExcelChunk, row+1 {
		if err = f.SetCellStr(reportExcelMetadata, reportExcelCell(1, row), encoded[i:min(i+reportExcelChunk, len(encoded))]); err != nil {
			return err
		}
	}
	return f.SetSheetVisible(reportExcelMetadata, false, true)
}

func (s *Server) readReportExcelManifest(f *excelize.File) (reportExcelManifest, error) {
	var manifest reportExcelManifest
	invalid := fiber.NewError(400, "Template Excel tidak dikenali. Unduh template dari LMS.")
	rows, err := f.Rows(reportExcelMetadata)
	if err != nil {
		return manifest, invalid
	}
	defer rows.Close()
	var signature []byte
	var encoded strings.Builder
	for index := 0; rows.Next(); index++ {
		cols, err := rows.Columns()
		if err != nil || len(cols) != 1 || len(cols[0]) > reportExcelChunk || encoded.Len()+len(cols[0]) > reportExcelFileLimit*2 {
			return manifest, invalid
		}
		if index == 0 {
			signature, err = hex.DecodeString(cols[0])
			if err != nil {
				return manifest, invalid
			}
		} else {
			encoded.WriteString(cols[0])
		}
	}
	raw, err := base64.StdEncoding.DecodeString(encoded.String())
	if rows.Error() != nil || err != nil || !hmac.Equal(signature, s.reportExcelSignature(raw)) || json.Unmarshal(raw, &manifest) != nil {
		return manifest, invalid
	}
	return manifest, nil
}

func readReportExcelChanges(f *excelize.File, manifest reportExcelManifest) ([]reportExcelChange, error) {
	layoutError := fiber.NewError(400, "Susunan siswa atau kolom CP berubah. Gunakan template asli dan isi hanya sel nilai.")
	rows, err := f.Rows(reportExcelSheet)
	if err != nil {
		return nil, layoutError
	}
	defer rows.Close()
	identityColumn := reportExcelFirstCP + len(manifest.Labels)
	students := make(map[string]reportExcelRow, len(manifest.Students))
	for _, student := range manifest.Students {
		students[student.ID] = student
	}
	var changes []reportExcelChange
	seen := 0
	for index := 1; rows.Next(); index++ {
		if index < reportExcelHeader {
			continue
		}
		values, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil || len(values) > identityColumn {
			return nil, layoutError
		}
		if index == reportExcelHeader {
			if len(values) != identityColumn || values[1] != "Nama peserta didik" || values[2] != "NIS" || values[identityColumn-1] != "ID siswa" {
				return nil, layoutError
			}
			for i, label := range manifest.Labels {
				if values[reportExcelFirstCP+i-1] != reportExcelHeaderLabel(i, label) {
					return nil, layoutError
				}
			}
			continue
		}
		if len(values) == 0 && seen == len(manifest.Students) {
			continue
		}
		if len(values) != identityColumn {
			return nil, layoutError
		}
		id := values[identityColumn-1]
		student, exists := students[id]
		if !exists || values[1] != student.Name || values[2] != student.NIS {
			return nil, layoutError
		}
		delete(students, id)
		seen++
		for i := range manifest.Labels {
			column := reportExcelFirstCP + i
			cell := reportExcelCell(column, index)
			formula, err := f.GetCellFormula(reportExcelSheet, cell)
			if err != nil || formula != "" {
				return nil, fiber.NewError(400, cell+": isi angka langsung. Rumus Excel tidak bisa diunggah.")
			}
			text := strings.TrimSpace(values[column-1])
			if text == "" {
				continue
			}
			value, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", "."), 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100 {
				return nil, fiber.NewError(400, cell+": masukkan nilai antara 0 dan 100")
			}
			if !reportExcelScoreEqual(student.Values[i], &value) {
				changes = append(changes, reportExcelChange{StudentID: id, Column: i, Base: student.Values[i], Value: &value, Cell: cell})
			}
		}
	}
	if rows.Error() != nil || len(students) > 0 {
		return nil, layoutError
	}
	return changes, nil
}

func (s *Server) reportApprovedExcelGrid(db *gorm.DB, k Kelas, p ReportPeriod, mapelID string) (reportCPGrid, string, error) {
	cfg, err := s.reportConfig(db, k, p)
	if err != nil {
		return reportCPGrid{}, "", err
	}
	grids, err := reportCPGrids(db, k, p, cfg.Subjects)
	if err != nil {
		return reportCPGrid{}, "", err
	}
	state, _ := reportExcelLockState(p, cfg.Subjects, grids)
	if !state.Locked {
		return reportCPGrid{}, "", fiber.NewError(409, "Template Excel tersedia setelah CP semua mapel lengkap dan dikunci admin")
	}
	for _, subject := range cfg.Subjects {
		if subject.MapelID == mapelID {
			return grids[mapelID], subject.Name, nil
		}
	}
	return reportCPGrid{}, "", fiber.ErrForbidden
}

func reportExcelScores(db *gorm.DB, grid reportCPGrid) (map[reportExcelScoreKey]ReportScore, error) {
	var rows []ReportScore
	err := db.Where("cp_id IN ?", reportCPIDs(grid.CPs)).Find(&rows).Error
	scores := make(map[reportExcelScoreKey]ReportScore, len(rows))
	for _, row := range rows {
		scores[reportExcelScoreKey{row.StudentID, row.CPID}] = row
	}
	return scores, err
}

func (s *Server) reportDownloadExcel(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	mapelID := c.Query("mapelId")
	if err = s.reportAccessMapel(c, k.ID, mapelID, true); err != nil {
		return err
	}
	grid, subject, err := s.reportApprovedExcelGrid(s.db, k, p, mapelID)
	if err != nil {
		return err
	}
	roster, err := s.reportRoster(s.db, k)
	if err != nil {
		return err
	}
	var finalIDs []string
	if err = s.db.Model(&ReportRecord{}).Where("period_id = ? AND status IN ?", p.ID, []string{"final", "published"}).Pluck("student_id", &finalIDs).Error; err != nil {
		return err
	}
	final := make(map[string]bool, len(finalIDs))
	for _, id := range finalIDs {
		final[id] = true
	}
	scores, err := reportExcelScores(s.db, grid)
	if err != nil {
		return err
	}
	manifest := reportExcelManifest{Scope: p.ReportScope, MapelID: mapelID, Lock: p.CPExcelLock}
	for _, cp := range grid.CPs {
		manifest.Labels = append(manifest.Labels, cp.Label)
	}
	for _, student := range roster {
		if final[student.ID] {
			continue
		}
		row := reportExcelRow{ID: student.ID, Name: student.Nama, NIS: student.NIS}
		for _, cp := range grid.CPs {
			row.Values = append(row.Values, scores[reportExcelScoreKey{student.ID, cp.ID}].Value)
		}
		manifest.Students = append(manifest.Students, row)
	}
	if len(manifest.Students) == 0 {
		return fiber.NewError(409, "Tidak ada siswa dengan rapor yang bisa diedit")
	}
	f, err := s.reportExcelWorkbook(k, subject, manifest)
	if err != nil {
		return err
	}
	defer f.Close()
	c.Attachment(fmt.Sprintf("nilai-kelas-%d-%s-%s-%s.xlsx", k.Jenjang, sanitizeFilename(k.NamaRombel), sanitizeFilename(subject), p.Semester))
	c.Set("Cache-Control", "private, no-store")
	return f.Write(c.Response().BodyWriter())
}

func (s *Server) reportUploadExcel(c *fiber.Ctx) error {
	k, p, err := s.reportScope(c, true)
	if err != nil {
		return err
	}
	mapelID := c.Query("mapelId")
	if err = s.reportAccessMapel(c, k.ID, mapelID, true); err != nil {
		return err
	}
	file, err := c.FormFile("file")
	if err != nil || !strings.EqualFold(filepath.Ext(file.Filename), ".xlsx") {
		return fiber.NewError(400, "Pilih template nilai berformat .xlsx")
	}
	if file.Size > reportExcelFileLimit {
		return fiber.NewError(413, "Ukuran berkas Excel maksimal 8 MB")
	}
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	f, err := excelize.OpenReader(source, excelize.Options{UnzipSizeLimit: 32 << 20, UnzipXMLSizeLimit: 8 << 20})
	if err != nil {
		return fiber.NewError(400, "Berkas Excel tidak dapat dibaca")
	}
	defer f.Close()
	manifest, err := s.readReportExcelManifest(f)
	if err != nil {
		return err
	}
	if manifest.Scope != p.ReportScope || manifest.MapelID != mapelID {
		return fiber.NewError(400, "Template berasal dari rombel, semester, atau mapel lain")
	}
	if manifest.Lock != p.CPExcelLock {
		return fiber.NewError(409, reportExcelOldFile)
	}
	changes, err := readReportExcelChanges(f, manifest)
	if err != nil {
		return err
	}
	saved := 0
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if e := lockReportCPGrade(tx, k.TahunAjaranID, k.Jenjang); e != nil {
			return e
		}
		var e error
		p, e = reportReadPeriod(tx, p.ReportScope)
		if e != nil {
			return e
		}
		if manifest.Lock != p.CPExcelLock {
			return fiber.NewError(409, reportExcelOldFile)
		}
		grid, _, e := s.reportApprovedExcelGrid(tx, k, p, mapelID)
		if e != nil {
			return e
		}
		if len(grid.CPs) != len(manifest.Labels) {
			return fiber.NewError(409, reportExcelOldFile)
		}
		if len(changes) == 0 {
			return nil
		}
		saved, e = s.applyReportExcelChanges(tx, k, p, grid, changes)
		return e
	})
	if err != nil {
		return err
	}
	if saved > 0 {
		s.reportAudit(c, "nilai_excel", p.ID)
	}
	return c.JSON(fiber.Map{"saved": saved})
}

func (s *Server) applyReportExcelChanges(tx *gorm.DB, k Kelas, p ReportPeriod, grid reportCPGrid, changes []reportExcelChange) (int, error) {
	roster, err := s.reportRoster(tx, k)
	if err != nil {
		return 0, err
	}
	valid := make(map[string]bool, len(roster))
	for _, student := range roster {
		valid[student.ID] = true
	}
	scores, err := reportExcelScores(tx, grid)
	if err != nil {
		return 0, err
	}
	cpIDs := reportCPIDs(grid.CPs)
	saved := 0
	for _, change := range changes {
		cp := &grid.CPs[change.Column]
		old := scores[reportExcelScoreKey{change.StudentID, cpIDs[change.Column]}]
		if !valid[change.StudentID] {
			return 0, fiber.NewError(409, change.Cell+": daftar siswa berubah. Unduh template terbaru.")
		}
		if reportExcelScoreEqual(old.Value, change.Value) {
			continue
		}
		if !reportExcelScoreEqual(old.Value, change.Base) {
			return 0, fiber.NewError(409, change.Cell+": nilai sudah diubah di LMS. Unduh template terbaru sebelum mengoreksi.")
		}
		if saved == 0 {
			if err = reportLock(tx, &p, p.Revision); err != nil {
				return 0, err
			}
		}
		if err = reportUnlocked(tx, p.ID, change.StudentID); err != nil {
			return 0, err
		}
		if err = reportStoreScore(tx, cp, old, change.StudentID, change.Value); err != nil {
			return 0, err
		}
		saved++
	}
	return saved, nil
}
