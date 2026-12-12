package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type StudentReportIdentity struct {
	StudentID string `gorm:"primaryKey"`
	Revision  int
	Fields    string `gorm:"type:text"`
}

type ReportIdentitySettings struct {
	ID   int    `gorm:"primaryKey;autoIncrement:false"`
	Date string `gorm:"not null"`
}

const reportIdentitySettingsID = 1

func (s *Server) reportIdentityDate() (string, error) {
	var settings ReportIdentitySettings
	err := s.db.Limit(1).Find(&settings, "id = ?", reportIdentitySettingsID).Error
	return settings.Date, err
}

func (s *Server) reportIdentitySettings(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	c.Set("Cache-Control", "no-store")
	if c.Method() == fiber.MethodGet {
		date, err := s.reportIdentityDate()
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"date": date})
	}
	var input struct {
		Date string `json:"date"`
	}
	if c.BodyParser(&input) != nil {
		return fiber.ErrBadRequest
	}
	date, err := time.Parse("2006-01-02", input.Date)
	if err != nil || date.Year() == 0 || date.Format("2006-01-02") != input.Date {
		return fiber.NewError(400, "Pilih tanggal identitas yang valid.")
	}
	settings := ReportIdentitySettings{ID: reportIdentitySettingsID, Date: input.Date}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"date"}),
	}).Create(&settings).Error; err != nil {
		return err
	}
	s.reportAudit(c, "identity_date", strconv.Itoa(settings.ID))
	return c.JSON(input)
}

var reportIdentityLabels = map[string]string{
	"birthPlace": "Tempat lahir", "birthDate": "Tanggal lahir", "gender": "Jenis kelamin", "religion": "Agama", "phone": "Telepon",
	"address": "Alamat peserta didik", "father": "Nama ayah", "mother": "Nama ibu",
	"fatherJob": "Pekerjaan ayah", "motherJob": "Pekerjaan ibu", "guardian": "Nama wali", "guardianJob": "Pekerjaan wali",
	"admissionClass": "Kelas saat diterima", "admissionStatus": "Sebagai", "admissionYear": "Tahun masuk",
}

var reportPhoneNumber = regexp.MustCompile(`^[0-9]{8,15}$`)
var reportAdmissionYear = regexp.MustCompile(`^[1-9][0-9]{3}$`)

func validateReportIdentityField(key, value string) (string, error) {
	label, known := reportIdentityLabels[key]
	if !known {
		return "", fiber.NewError(400, "Kolom identitas tidak dikenal.")
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	switch key {
	case "gender":
		if value != "Laki-laki" && value != "Perempuan" {
			return "", fiber.NewError(400, "Pilih Laki-laki atau Perempuan.")
		}
		return value, nil
	case "birthDate":
		date, err := time.Parse("2006-01-02", value)
		if err != nil || date.Year() == 0 || value > time.Now().In(wibLocation).Format("2006-01-02") {
			return "", fiber.NewError(400, "Pilih tanggal lahir yang valid dan tidak melebihi hari ini.")
		}
		return value, nil
	case "phone":
		numbers := strings.Split(value, "/")
		if len(numbers) <= 2 {
			for i, number := range numbers {
				numbers[i] = strings.TrimSpace(number)
				if !reportPhoneNumber.MatchString(numbers[i]) {
					return "", fiber.NewError(400, "Telepon berisi 8–15 angka per nomor. Pisahkan dua nomor dengan garis miring (/).")
				}
			}
			return strings.Join(numbers, " / "), nil
		}
		return "", fiber.NewError(400, "Isi paling banyak dua nomor telepon.")
	case "admissionClass":
		grade, err := strconv.Atoi(value)
		if err != nil || grade < 1 || grade > 12 || value != strconv.Itoa(grade) {
			return "", fiber.NewError(400, "Pilih kelas saat diterima dari kelas 1 sampai 12.")
		}
		return value, nil
	case "admissionStatus":
		if value != "Peserta Didik Baru" && value != "Pindahan" {
			return "", fiber.NewError(400, "Pilih Peserta Didik Baru atau Pindahan.")
		}
		return value, nil
	case "admissionYear":
		if !reportAdmissionYear.MatchString(value) {
			return "", fiber.NewError(400, "Tahun masuk harus berisi empat angka, misalnya 2025.")
		}
		return value, nil
	}
	if key == "address" {
		value = strings.Join(strings.Fields(value), " ")
	}
	limit := 60
	if key == "address" {
		limit = 180
	}
	if value == "0" || strings.ContainsFunc(value, unicode.IsControl) {
		return "", fiber.NewError(400, label+" harus diisi sesuai data peserta didik.")
	}
	if utf8.RuneCountInString(value) > limit {
		return "", fiber.NewError(400, label+" maksimal "+strconv.Itoa(limit)+" karakter.")
	}
	return value, nil
}

func identityClassLabel(grade int) string {
	return strconv.Itoa(grade) + strings.TrimPrefix(reportClassName(grade), reportRoman(grade))
}

func legacyIdentityValue(key, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "0" || value == "-" {
		return ""
	}
	if key == "admissionClass" {
		for grade := 1; grade <= 12; grade++ {
			if strings.EqualFold(value, reportClassName(grade)) || strings.EqualFold(value, identityClassLabel(grade)) || strings.EqualFold(value, reportRoman(grade)) {
				return strconv.Itoa(grade)
			}
		}
	}
	if key == "admissionStatus" {
		for _, status := range []string{"Peserta Didik Baru", "Pindahan"} {
			if strings.EqualFold(value, status) {
				return status
			}
		}
	}
	if valid, err := validateReportIdentityField(key, value); err == nil {
		return valid
	}
	// Keep historical free-text values visible so staff can review or correct them.
	return value
}

func loadStudentReportIdentity(db *gorm.DB, student PesertaDidik, periodFields map[string]string) (map[string]string, int, error) {
	values := map[string]string{}
	addLegacy := func(fields map[string]string) {
		for key := range reportIdentityLabels {
			if value := legacyIdentityValue(key, fields[key]); values[key] == "" && value != "" {
				values[key] = value
			}
		}
	}
	addLegacy(periodFields)
	var records []ReportRecord
	if err := db.Select("details").Where("student_id = ? AND details <> ''", student.ID).Order("updated_at DESC, id DESC").Find(&records).Error; err != nil {
		return nil, 0, err
	}
	for _, record := range records {
		var details ReportDetails
		reportDecode(record.Details, &details)
		addLegacy(details.Identity)
	}
	if student.TanggalLahir != nil && values["birthDate"] == "" {
		values["birthDate"] = student.TanggalLahir.Format("2006-01-02")
	}
	if values["gender"] == "" {
		values["gender"] = reportIdentityGender(student.JenisKelamin)
	}
	if student.OrangTuaID != "" && (values["father"] == "" || values["mother"] == "") {
		var parent OrangTua
		if err := db.First(&parent, "id = ?", student.OrangTuaID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, err
		}
		addLegacy(map[string]string{"father": parent.NamaBapak, "mother": parent.NamaIbu})
	}
	var stored StudentReportIdentity
	if err := db.Limit(1).Find(&stored, "student_id = ?", student.ID).Error; err != nil {
		return nil, 0, err
	}
	var overrides map[string]string
	reportDecode(stored.Fields, &overrides)
	for key, value := range overrides {
		values[key] = value
	}
	return values, stored.Revision, nil
}

func (s *Server) studentReportIdentity(c *fiber.Ctx) error {
	var student PesertaDidik
	if err := s.db.Preload("Kelas").First(&student, "id = ?", c.Params("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fiber.NewError(404, "Peserta didik tidak ditemukan.")
		}
		return err
	}
	if err := s.scopeKelas(c, student.KelasID); err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	canEdit := s.canManageKelas(c, student.KelasID) == nil
	if c.Method() == fiber.MethodPut {
		if !canEdit {
			return fiber.ErrForbidden
		}
		return s.saveStudentReportIdentity(c, student)
	}
	values, revision, err := loadStudentReportIdentity(s.db, student, nil)
	if err != nil {
		return err
	}
	var period ReportPeriod
	err = s.db.Where("kelas_id = ? AND config <> ''", student.KelasID).Order("updated_at DESC, id DESC").Limit(1).Find(&period).Error
	if err != nil {
		return err
	}
	cfg, err := s.reportConfig(s.db, student.Kelas, period)
	if err != nil {
		return err
	}
	identityDate, err := s.reportIdentityDate()
	if err != nil {
		return err
	}
	if c.Query("format") == "pdf" {
		if _, ok := values["admissionClass"]; !ok {
			values["admissionClass"] = ""
		}
		doc := ReportDocument{Student: student, Class: student.Kelas, Config: cfg, Details: ReportDetails{Identity: values}}
		return reportSendPDF(c, []ReportDocument{doc}, "identitas", identityDate, nil)
	}
	return c.JSON(fiber.Map{
		"name": student.Nama, "nis": student.NIS, "nisn": student.NISN,
		"fields": values, "revision": revision, "canEdit": canEdit, "canEditAdmission": canEdit,
		"city": cfg.City, "date": reportDate(identityDate), "principal": cfg.Principal,
		"principalSignature": reportIdentitySignature(cfg), "principalStampHeightMm": reportIdentityStampHeight(cfg),
	})
}

func (s *Server) saveStudentReportIdentity(c *fiber.Ctx, student PesertaDidik) error {
	var input struct {
		Revision int               `json:"revision"`
		Fields   map[string]string `json:"fields"`
	}
	if err := c.BodyParser(&input); err != nil || len(input.Fields) == 0 || len(input.Fields) > len(reportIdentityLabels) {
		return fiber.NewError(400, "Isian identitas tidak valid.")
	}
	for key, value := range input.Fields {
		valid, err := validateReportIdentityField(key, value)
		if err != nil {
			return err
		}
		input.Fields[key] = valid
	}
	conflict := fiber.NewError(409, "Data identitas telah berubah. Muat ulang lembar sebelum menyimpan.")
	next := input.Revision + 1
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var current PesertaDidik
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&current, "id = ? AND kelas_id = ?", student.ID, student.KelasID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return conflict
		}
		if err != nil {
			return err
		}
		var stored StudentReportIdentity
		err = tx.Limit(1).Find(&stored, "student_id = ?", student.ID).Error
		if err != nil {
			return err
		}
		if stored.Revision != input.Revision {
			return conflict
		}
		fields := map[string]string{}
		reportDecode(stored.Fields, &fields)
		for key, value := range input.Fields {
			fields[key] = value
		}
		return tx.Save(&StudentReportIdentity{StudentID: student.ID, Revision: next, Fields: reportJSON(fields)}).Error
	})
	if err != nil {
		return err
	}
	uid, _ := c.Locals("userID").(string)
	s.audit(&uid, "update", "identitas_rapor", student.ID)
	return c.JSON(fiber.Map{"revision": next, "fields": input.Fields})
}

func reportIdentityGender(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "l", "laki-laki", "laki laki":
		return "Laki-laki"
	case "p", "perempuan":
		return "Perempuan"
	default:
		return value
	}
}
