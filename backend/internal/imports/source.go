// Package imports реализует расширяемый двухэтапный импорт данных (проверка → применение).
// Интерфейс Source позволяет подключить Moodle или Excel без изменения сервисного слоя (§4.6).
package imports

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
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
	Phone             string
}

// PreviewResult — результат шага проверки (до записи в базу).
type PreviewResult struct {
	Kind      Kind         `json:"kind"`
	TotalRows int          `json:"total_rows"`
	ValidRows int          `json:"valid_rows"`
	Errors    []RowError   `json:"errors"`
	Students  []StudentRow `json:"-"`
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
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return PreviewResult{Kind: KindStudents}, nil
	}
	if err != nil {
		return PreviewResult{}, fmt.Errorf("чтение заголовка CSV: %w", err)
	}

	colIdx := make(map[string]int, len(header))
	for i, raw := range header {
		clean := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
		colIdx[strings.ToLower(clean)] = i
	}

	res := PreviewResult{Kind: KindStudents}
	for _, req := range []string{"full_name", "student_card_number", "group_name"} {
		if _, ok := colIdx[req]; !ok {
			res.Errors = append(res.Errors, RowError{
				Row:     1,
				Field:   req,
				Message: "отсутствует обязательный столбец",
			})
		}
	}
	if len(res.Errors) > 0 {
		return res, nil
	}

	rowNum := 1
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return PreviewResult{}, fmt.Errorf("чтение строки %d CSV: %w", rowNum+1, err)
		}
		rowNum++
		res.TotalRows++

		fullName := cell(rec, colIdx["full_name"])
		card := cell(rec, colIdx["student_card_number"])
		group := cell(rec, colIdx["group_name"])
		phone := ""
		if idx, ok := colIdx["phone"]; ok {
			phone = cell(rec, idx)
		}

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
				Phone:             phone,
			})
		}
	}

	return res, nil
}

func cell(rec []string, idx int) string {
	if idx < 0 || idx >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[idx])
}
