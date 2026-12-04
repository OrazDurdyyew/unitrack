// Package imports реализует расширяемый двухэтапный импорт данных (проверка → применение).
// Поддерживает CSV и Excel (.xlsx) для студентов, групп и пользователей (§4.6).
package imports

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Kind — вид импортируемых данных (§4.6: студенты, группы, пользователи).
type Kind string

const (
	KindStudents Kind = "students"
	KindGroups   Kind = "groups"
	KindUsers    Kind = "users"
)

// RowError описывает ошибку валидации конкретной строки файла.
type RowError struct {
	Row     int    `json:"row"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

// StudentRow — нормализованная строка импорта студента.
type StudentRow struct {
	RowNumber         int
	FullName          string
	StudentCardNumber string
	GroupName         string
	DormitoryName     string
	DormitoryRoom     string
	Phone             string
}

// GroupRow — нормализованная строка импорта учебной группы с куратором.
type GroupRow struct {
	RowNumber       int
	FacultyCode     string
	Name            string
	AdmissionYear   int
	Shift           string
	CuratorUsername string
}

// UserRow — нормализованная строка импорта пользователя с временным паролем.
type UserRow struct {
	RowNumber   int
	Username    string
	FullName    string
	Role        string
	FacultyCode string
	Password    string
}

// PreviewResult — результат шага проверки (до записи в базу).
type PreviewResult struct {
	Kind      Kind         `json:"kind"`
	TotalRows int          `json:"total_rows"`
	ValidRows int          `json:"valid_rows"`
	Errors    []RowError   `json:"errors"`
	Students  []StudentRow `json:"-"`
	Groups    []GroupRow   `json:"-"`
	Users     []UserRow    `json:"-"`
}

// Source — единый интерфейс источника импорта (CSV/Excel, ручной ввод, будущий Moodle).
type Source interface {
	Name() string
	ParseStudents(ctx context.Context, r io.Reader) (PreviewResult, error)
}

// CSVSource разбирает UTF-8 CSV (в том числе выгруженный из Excel с BOM и `;` или `,`).
type CSVSource struct{}

func (CSVSource) Name() string { return "csv" }

func (CSVSource) ParseStudents(_ context.Context, r io.Reader) (PreviewResult, error) {
	rows, err := readCSVRows(r)
	if err != nil {
		return PreviewResult{}, err
	}
	return ParseStudentRows(rows), nil
}

// ParseTable автоматическим образом определяет формат (.xlsx по ZIP-сигнатуре PK или UTF-8 CSV).
func ParseTable(data []byte) ([][]string, error) {
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4 {
		return ReadXLSX(data)
	}
	return readCSVRows(bytes.NewReader(data))
}

func readCSVRows(r io.Reader) ([][]string, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("чтение CSV: %w", err)
	}
	text := strings.TrimPrefix(string(raw), "\uFEFF")
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	// Автоопределение разделителя по первой строке (Excel в RU/TK часто сохраняет `;`).
	firstLine := text
	if idx := strings.IndexAny(text, "\r\n"); idx >= 0 {
		firstLine = text[:idx]
	}
	cr := csv.NewReader(strings.NewReader(text))
	cr.FieldsPerRecord = -1
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		cr.Comma = ';'
	}

	var rows [][]string
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("чтение строки CSV: %w", err)
		}
		rows = append(rows, rec)
	}
	return rows, nil
}

func buildColIdx(header []string) map[string]int {
	colIdx := make(map[string]int, len(header))
	for i, raw := range header {
		clean := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
		colIdx[strings.ToLower(clean)] = i
	}
	return colIdx
}

// ParseStudentRows валидирует табличные строки импорта студентов.
func ParseStudentRows(rows [][]string) PreviewResult {
	res := PreviewResult{Kind: KindStudents, Errors: []RowError{}}
	if len(rows) == 0 {
		return res
	}
	colIdx := buildColIdx(rows[0])
	for _, req := range []string{"full_name", "student_card_number", "group_name"} {
		if _, ok := colIdx[req]; !ok {
			res.Errors = append(res.Errors, RowError{Row: 1, Field: req, Message: "отсутствует обязательный столбец"})
		}
	}
	if len(res.Errors) > 0 {
		return res
	}

	for i := 1; i < len(rows); i++ {
		rec := rows[i]
		if isEmptyRow(rec) {
			continue
		}
		rowNum := i + 1
		res.TotalRows++

		fullName := cell(rec, colIdx["full_name"])
		card := cell(rec, colIdx["student_card_number"])
		group := cell(rec, colIdx["group_name"])
		phone := optionalCell(rec, colIdx, "phone")
		dormName := optionalCell(rec, colIdx, "dormitory_name")
		dormRoom := optionalCell(rec, colIdx, "dormitory_room")

		rowValid := true
		if fullName == "" {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "full_name", Message: "ФИО обязательно"})
			rowValid = false
		}
		if card == "" {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "student_card_number", Message: "номер студенческого обязателен"})
			rowValid = false
		}
		if group == "" {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "group_name", Message: "название группы обязательно"})
			rowValid = false
		}
		if rowValid {
			res.ValidRows++
			res.Students = append(res.Students, StudentRow{
				RowNumber:         rowNum,
				FullName:          fullName,
				StudentCardNumber: card,
				GroupName:         group,
				DormitoryName:     dormName,
				DormitoryRoom:     dormRoom,
				Phone:             phone,
			})
		}
	}
	return res
}

// ParseGroupRows валидирует табличные строки импорта учебных групп с кураторами (§4.6).
func ParseGroupRows(rows [][]string) PreviewResult {
	res := PreviewResult{Kind: KindGroups, Errors: []RowError{}}
	if len(rows) == 0 {
		return res
	}
	colIdx := buildColIdx(rows[0])
	for _, req := range []string{"faculty_code", "name", "admission_year"} {
		if _, ok := colIdx[req]; !ok {
			res.Errors = append(res.Errors, RowError{Row: 1, Field: req, Message: "отсутствует обязательный столбец"})
		}
	}
	if len(res.Errors) > 0 {
		return res
	}

	for i := 1; i < len(rows); i++ {
		rec := rows[i]
		if isEmptyRow(rec) {
			continue
		}
		rowNum := i + 1
		res.TotalRows++

		facCode := cell(rec, colIdx["faculty_code"])
		name := cell(rec, colIdx["name"])
		yearStr := cell(rec, colIdx["admission_year"])
		shift := optionalCell(rec, colIdx, "shift")
		if shift == "" {
			shift = "morning"
		}
		curator := optionalCell(rec, colIdx, "curator_username")

		rowValid := true
		if facCode == "" {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "faculty_code", Message: "код факультета обязателен"})
			rowValid = false
		}
		if name == "" {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "name", Message: "название группы обязательно"})
			rowValid = false
		}
		year, err := strconv.Atoi(yearStr)
		if err != nil || year < 2000 || year > 2100 {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "admission_year", Message: "некорректный год набора"})
			rowValid = false
		}
		if rowValid {
			res.ValidRows++
			res.Groups = append(res.Groups, GroupRow{
				RowNumber:       rowNum,
				FacultyCode:     facCode,
				Name:            name,
				AdmissionYear:   year,
				Shift:           shift,
				CuratorUsername: curator,
			})
		}
	}
	return res
}

// ParseUserRows валидирует табличные строки импорта пользователей с временными паролями (§4.6).
func ParseUserRows(rows [][]string) PreviewResult {
	res := PreviewResult{Kind: KindUsers, Errors: []RowError{}}
	if len(rows) == 0 {
		return res
	}
	colIdx := buildColIdx(rows[0])
	for _, req := range []string{"username", "full_name", "role", "password"} {
		if _, ok := colIdx[req]; !ok {
			res.Errors = append(res.Errors, RowError{Row: 1, Field: req, Message: "отсутствует обязательный столбец"})
		}
	}
	if len(res.Errors) > 0 {
		return res
	}

	validRoles := map[string]bool{
		"admin":           true,
		"rector":          true,
		"prorector":       true,
		"rectorate_staff": true,
		"dean":            true,
		"vice_dean":       true,
		"teacher":         true,
	}

	for i := 1; i < len(rows); i++ {
		rec := rows[i]
		if isEmptyRow(rec) {
			continue
		}
		rowNum := i + 1
		res.TotalRows++

		username := cell(rec, colIdx["username"])
		fullName := cell(rec, colIdx["full_name"])
		role := strings.ToLower(cell(rec, colIdx["role"]))
		facCode := optionalCell(rec, colIdx, "faculty_code")
		password := cell(rec, colIdx["password"])

		rowValid := true
		if len(username) < 3 {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "username", Message: "логин не короче 3 символов"})
			rowValid = false
		}
		if len(fullName) < 2 {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "full_name", Message: "ФИО обязательно"})
			rowValid = false
		}
		if !validRoles[role] {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "role", Message: "неизвестная роль: " + role})
			rowValid = false
		}
		if len(password) < 10 {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "password", Message: "пароль не короче 10 символов"})
			rowValid = false
		}
		if rowValid {
			res.ValidRows++
			res.Users = append(res.Users, UserRow{
				RowNumber:   rowNum,
				Username:    username,
				FullName:    fullName,
				Role:        role,
				FacultyCode: facCode,
				Password:    password,
			})
		}
	}
	return res
}

// TemplateXLSX возвращает готовый Excel-шаблон с примером строки для указанного вида импорта.
func TemplateXLSX(kind Kind) ([]byte, error) {
	switch kind {
	case KindStudents:
		return WriteXLSX("Students", [][]string{
			{"full_name", "student_card_number", "group_name", "dormitory_name", "dormitory_room", "phone"},
			{"Amanow Myrat", "ST-2026-101", "YK-101", "Ýatakhana №1", "204", "+99361000001"},
		})
	case KindGroups:
		return WriteXLSX("Groups", [][]string{
			{"faculty_code", "name", "admission_year", "shift", "curator_username"},
			{"ECON", "YK-102", "2026", "morning", "teacher"},
		})
	case KindUsers:
		return WriteXLSX("Users", [][]string{
			{"username", "full_name", "role", "faculty_code", "password"},
			{"teacher2", "Berdiýew Serdar", "teacher", "ECON", "Teacher2026!"},
		})
	default:
		return nil, fmt.Errorf("неизвестный шаблон импорта: %s", kind)
	}
}

func isEmptyRow(rec []string) bool {
	for _, v := range rec {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

func optionalCell(rec []string, colIdx map[string]int, key string) string {
	idx, ok := colIdx[key]
	if !ok {
		return ""
	}
	return cell(rec, idx)
}

func cell(rec []string, idx int) string {
	if idx < 0 || idx >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[idx])
}
