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
	return writeReportExcelScoreSheet(f, reportExcelSheet, k, subject, manifest)
}

func writeReportExcelScoreSheet(f *excelize.File, sheet string, k Kelas, subject string, manifest reportExcelManifest) error {
	headers := make([]string, len(manifest.Labels))
	for i, label := range manifest.Labels {
		headers[i] = reportExcelHeaderLabel(i, label)
	}
	return writeReportExcelTable(f, sheet, k, manifest.Scope, subject,
		"Isi angka 0–100 pada kolom CP. Sel kosong mempertahankan nilai di LMS.", headers, manifest.Students,
		func(i int) []any {
			row := make([]any, len(headers))
			for j, value := range manifest.Students[i].Values {
				if value != nil {
					row[j] = *value
				}
			}
			return row
		}, 32, 100, excelize.DataValidationTypeDecimal)
}

func writeReportExcelTable(f *excelize.File, sheet string, k Kelas, scope ReportScope, title, instruction string, fields []string, students []reportExcelRow, inputs func(int) []any, width float64, limit int, validationType excelize.DataValidationType) error {
	const font = "Helvetica Neue"
	if err := f.SetDefaultFont(font); err != nil {
		return err
	}
	showGrid := false
	if err := f.SetSheetView(sheet, 0, &excelize.ViewOptions{ShowGridLines: &showGrid}); err != nil {
		return err
	}
	values := []struct{ cell, text string }{
		{"B2", "Input Nilai Rapor"},
		{"B3", sheet},
		{"B5", title},
		{"B6", fmt.Sprintf("Kelas %d %s, Semester %s, %s", k.Jenjang, k.NamaRombel, scope.Semester, k.TahunAjaran.NamaTahunAjaran)},
		{"B7", instruction},
	}
	for _, value := range values {
		if err := f.SetCellStr(sheet, value.cell, value.text); err != nil {
			return err
		}
	}
	headers := []interface{}{"Nama peserta didik", "NIS"}
	headerLines := 2
	for _, label := range fields {
		headers = append(headers, label)
		lines := 0
		for _, line := range strings.Split(label, "\n") {
			lines += max(1, (len([]rune(line))+24)/25)
		}
		headerLines = max(headerLines, lines)
	}
	headers = append(headers, "ID siswa")
	if err := f.SetSheetRow(sheet, "B8", &headers); err != nil {
		return err
	}
	for i, student := range students {
		row := []interface{}{student.Name, student.NIS}
		row = append(row, inputs(i)...)
		row = append(row, student.ID)
		if err := f.SetSheetRow(sheet, reportExcelCell(2, reportExcelHeader+i+1), &row); err != nil {
			return err
		}
	}

	lastCP := reportExcelFirstCP + len(fields) - 1
	lastLetter, _ := excelize.ColumnNumberToName(lastCP)
	idLetter, _ := excelize.ColumnNumberToName(lastCP + 1)
	instructionEnd := reportExcelCell(min(lastCP, 6), 7)
	if err := f.MergeCell(sheet, "B7", instructionEnd); err != nil {
		return err
	}
	if err := f.SetRowHeight(sheet, 7, 32); err != nil {
		return err
	}
	for _, columns := range []struct {
		start, end string
		width      float64
	}{{"A", "A", 2}, {"B", "B", 35}, {"C", "C", 16}, {"D", lastLetter, width}} {
		if err := f.SetColWidth(sheet, columns.start, columns.end, columns.width); err != nil {
			return err
		}
	}
	if err := f.SetColVisible(sheet, idLetter, false); err != nil {
		return err
	}
	if err := f.SetRowHeight(sheet, 2, 23); err != nil {
		return err
	}
	if err := f.SetRowHeight(sheet, reportExcelHeader, float64(min(409, 8+headerLines*14))); err != nil {
		return err
	}
	lastRow := reportExcelHeader + len(students)
	vertical := &excelize.Alignment{Vertical: "center"}
	inputAlignment := &excelize.Alignment{Horizontal: "right", Vertical: "center"}
	if limit == 0 {
		inputAlignment = &excelize.Alignment{Horizontal: "left", Vertical: "center"}
	}
	for _, band := range []struct {
		start, end string
		style      excelize.Style
	}{
		{"B2", reportExcelCell(lastCP, 2), excelize.Style{Font: &excelize.Font{Family: font, Size: 14, Bold: true, Color: "233B50"}, Alignment: vertical, Border: []excelize.Border{{Type: "bottom", Color: "B2C7D4", Style: 1}}}},
		{"B3", reportExcelCell(lastCP, 6), excelize.Style{Font: &excelize.Font{Family: font, Size: 10, Color: "233B50"}, Alignment: vertical}},
		{"B7", instructionEnd, excelize.Style{Font: &excelize.Font{Family: font, Size: 10, Color: "233B50"}, Alignment: &excelize.Alignment{Vertical: "center", WrapText: true}}},
		{"B8", reportExcelCell(lastCP, 8), excelize.Style{Font: &excelize.Font{Family: font, Size: 10, Bold: true, Color: "233B50"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E9F0F4"}}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}}},
		{"B9", reportExcelCell(3, lastRow), excelize.Style{Font: &excelize.Font{Family: font, Size: 10}, Alignment: vertical}},
		{"D9", reportExcelCell(lastCP, lastRow), excelize.Style{Font: &excelize.Font{Family: font, Size: 10}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF4D9"}}, Alignment: inputAlignment}},
	} {
		if len(students) == 0 && (band.start == "B9" || band.start == "D9") {
			continue
		}
		style, err := f.NewStyle(&band.style)
		if err != nil {
			return err
		}
		if err = f.SetCellStyle(sheet, band.start, band.end, style); err != nil {
			return err
		}
	}
	if err := f.SetPanes(sheet, &excelize.Panes{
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
	if limit == 0 || len(students) == 0 {
		return nil
	}
	validation := excelize.NewDataValidation(true)
	validation.SetSqref("D9:" + reportExcelCell(lastCP, lastRow))
	if err := validation.SetRange(0, limit, validationType, excelize.DataValidationOperatorBetween); err != nil {
		return err
	}
	validation.SetError(excelize.DataValidationErrorStyleStop, "Angka di luar rentang", fmt.Sprintf("Masukkan angka antara 0 dan %d.", limit))
	return f.AddDataValidation(sheet, validation)
}

func (s *Server) writeReportExcelManifest(f *excelize.File, manifest any) error {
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
	err := s.decodeReportExcelManifest(f, &manifest)
	return manifest, err
}

func (s *Server) decodeReportExcelManifest(f *excelize.File, manifest any) error {
	invalid := fiber.NewError(400, "Template Excel tidak dikenali. Unduh template dari LMS.")
	rows, err := f.Rows(reportExcelMetadata)
	if err != nil {
		return invalid
	}
	defer rows.Close()
	var signature []byte
	var encoded strings.Builder
	for index := 0; rows.Next(); index++ {
		cols, err := rows.Columns()
		if err != nil || len(cols) != 1 || len(cols[0]) > reportExcelChunk || encoded.Len()+len(cols[0]) > reportExcelFileLimit*2 {
			return invalid
		}
		if index == 0 {
			signature, err = hex.DecodeString(cols[0])
			if err != nil {
				return invalid
			}
		} else {
			encoded.WriteString(cols[0])
		}
	}
	raw, err := base64.StdEncoding.DecodeString(encoded.String())
	if rows.Error() != nil || err != nil || !hmac.Equal(signature, s.reportExcelSignature(raw)) || json.Unmarshal(raw, manifest) != nil {
		return invalid
	}
	return nil
}

func readReportExcelChanges(f *excelize.File, manifest reportExcelManifest) ([]reportExcelChange, error) {
	return readReportExcelScoreChanges(f, reportExcelSheet, manifest)
}

func readReportExcelScoreChanges(f *excelize.File, sheet string, manifest reportExcelManifest) ([]reportExcelChange, error) {
	headers := make([]string, len(manifest.Labels))
	for i, label := range manifest.Labels {
		headers[i] = reportExcelHeaderLabel(i, label)
	}
	var changes []reportExcelChange
	err := readReportExcelTable(f, sheet, headers, manifest.Students, func(student reportExcelRow, index int, values []string) error {
		for i, text := range values {
			if text == "" {
				continue
			}
			cell := sheet + "!" + reportExcelCell(reportExcelFirstCP+i, index)
			value, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", "."), 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100 {
				return fiber.NewError(400, cell+": masukkan nilai antara 0 dan 100")
			}
			if !reportExcelScoreEqual(student.Values[i], &value) {
				changes = append(changes, reportExcelChange{StudentID: student.ID, Column: i, Base: student.Values[i], Value: &value, Cell: cell})
			}
		}
		return nil
	})
	return changes, err
}

func readReportExcelTable(f *excelize.File, sheet string, fields []string, roster []reportExcelRow, readRow func(reportExcelRow, int, []string) error) error {
	layoutError := fiber.NewError(400, sheet+": susunan siswa atau kolom berubah. Gunakan template asli dan isi hanya kolom isian.")
	rows, err := f.Rows(sheet)
	if err != nil {
		return layoutError
	}
	defer rows.Close()
	identityColumn := reportExcelFirstCP + len(fields)
	students := make(map[string]reportExcelRow, len(roster))
	for _, student := range roster {
		students[student.ID] = student
	}
	headerFound := false
	for index := 1; rows.Next(); index++ {
		if index < reportExcelHeader {
			continue
		}
		values, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil || len(values) > identityColumn {
			return layoutError
		}
		if index == reportExcelHeader {
			if len(values) != identityColumn || values[1] != "Nama peserta didik" || values[2] != "NIS" || values[identityColumn-1] != "ID siswa" {
				return layoutError
			}
			for i, label := range fields {
				if values[reportExcelFirstCP+i-1] != label {
					return layoutError
				}
			}
			headerFound = true
			continue
		}
		if len(values) == 0 && len(students) == 0 {
			continue
		}
		if len(values) != identityColumn {
			return layoutError
		}
		id := values[identityColumn-1]
		student, exists := students[id]
		if !exists || values[1] != student.Name || values[2] != student.NIS {
			return layoutError
		}
		delete(students, id)
		for i := range fields {
			column := reportExcelFirstCP + i
			cell := reportExcelCell(column, index)
			formula, err := f.GetCellFormula(sheet, cell)
			if err != nil || formula != "" {
				return fiber.NewError(400, sheet+"!"+cell+": isi nilai langsung tanpa rumus Excel.")
			}
			values[column-1] = strings.TrimSpace(values[column-1])
		}
		if err := readRow(student, index, values[reportExcelFirstCP-1:identityColumn-1]); err != nil {
			return err
		}
	}
	if rows.Error() != nil || len(students) > 0 || !headerFound {
		return layoutError
	}
	return nil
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

func openReportExcelUpload(c *fiber.Ctx) (*excelize.File, error) {
	file, err := c.FormFile("file")
	if err != nil || !strings.EqualFold(filepath.Ext(file.Filename), ".xlsx") {
		return nil, fiber.NewError(400, "Pilih template nilai berformat .xlsx")
	}
	if file.Size > reportExcelFileLimit {
		return nil, fiber.NewError(413, "Ukuran berkas Excel maksimal 8 MB")
	}
	source, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer source.Close()
	f, err := excelize.OpenReader(source, excelize.Options{UnzipSizeLimit: 32 << 20, UnzipXMLSizeLimit: 8 << 20})
	if err != nil {
		return nil, fiber.NewError(400, "Berkas Excel tidak dapat dibaca")
	}
	return f, nil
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
	f, err := openReportExcelUpload(c)
	if err != nil {
		return err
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
	locked := false
	return applyReportExcelGridChanges(tx, grid, changes, valid, func(cp *ReportCP, change reportExcelChange) error {
		if !locked {
			if err := reportLock(tx, &p, p.Revision); err != nil {
				return err
			}
			locked = true
		}
		return reportUnlocked(tx, p.ID, change.StudentID)
	})
}

func applyReportExcelGridChanges(tx *gorm.DB, grid reportCPGrid, changes []reportExcelChange, valid map[string]bool, beforeWrite func(*ReportCP, reportExcelChange) error) (int, error) {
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
		if err = beforeWrite(cp, change); err != nil {
			return 0, err
		}
		if err = reportStoreScore(tx, cp, old, change.StudentID, change.Value); err != nil {
			return 0, err
		}
		saved++
	}
	return saved, nil
}
