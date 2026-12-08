// Package imports реализует расширяемый двухэтапный импорт данных (проверка → применение).
// Поддерживает Excel (.xlsx), Word (.docx) и CSV для студентов, групп и пользователей (§4.6).
package imports

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/big"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind — вид импортируемых данных (§4.6: студенты, группы, пользователи).
type Kind string

const (
	KindStudents Kind = "students"
	KindGroups   Kind = "groups"
	KindUsers    Kind = "users"
)

var (
	leadingListNumberRe = regexp.MustCompile(`^\s*(?:№\s*)?\d+\s*[\.\)\-:]\s*`)
	keywordRoomRe       = regexp.MustCompile(`(?i)(?:^|[\s_\-.,№()\/])(?:otag|комната|комн\.?|room|к\.?|№)\s*[:#№\-_ ]*\s*(\d{1,4}(?:[-/]?[a-zA-Zа-яА-ЯёЁäöüňşýžçÄÖÜŇŞÝŽÇ])?)\b`)
	standaloneRoomRe    = regexp.MustCompile(`^\d{1,4}(?:[-/][a-zA-Zа-яА-ЯёЁäöüňşýžçÄÖÜŇŞÝŽÇ\d]{1,2}|[a-zA-Zа-яА-ЯёЁäöüňşýžçÄÖÜŇŞÝŽÇ]{1,2})?$`)
	turkmenPhoneRe      = regexp.MustCompile(`(?:\+993|8)\s*6\d[\d\s\-]{6,10}`)
)

// StudentParseOptions настраивает контекст по умолчанию для разбора таблицы/списка студентов.
type StudentParseOptions struct {
	DefaultGroupName     string
	DefaultDormitoryName string
	DefaultRoom          string
	AllowDormitoryMatch  bool
	SourceFilename       string
	KnownGroups          map[string]string
	KnownDormitories     map[string]string
}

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
	AutoCard          bool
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

// UserRow — нормализованная строка импорта пользователя с опциональным временным паролем.
type UserRow struct {
	RowNumber    int
	Username     string
	FullName     string
	Role         string
	FacultyCode  string
	Password     string
	AutoPassword bool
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

// Source — единый интерфейс источника импорта (CSV/Excel/Word, ручной ввод, будущий Moodle).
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

// ParseTable автоматически определяет формат (.docx, .xlsx по ZIP-сигнатуре PK или UTF-8 CSV).
func ParseTable(data []byte) ([][]string, error) {
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4 {
		if IsDOCX(data) {
			return ReadDOCX(data)
		}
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
		key := strings.ToLower(clean)
		colIdx[key] = i
		if alias := normalizeStudentHeader(key); alias != "" {
			if _, exists := colIdx[alias]; !exists {
				colIdx[alias] = i
			}
		}
	}
	return colIdx
}

func normalizeStudentHeader(h string) string {
	switch h {
	case "full_name", "fullname", "fio", "фио", "ф.и.о.", "ф.и.о", "ф. и. о.",
		"фамилия имя отчество", "фамилия, имя, отчество", "фамилия и имя", "имя фамилия",
		"f.a.a.", "f.a.a", "f. a. a.", "faa", "talyp", "talybyň f.a.a.",
		"familiýasy ady atasynyň ady", "familiýasy, ady, atasynyň ady",
		"ady", "ady familýasy", "студент", "student", "name":
		return "full_name"
	case "student_card_number", "card", "student_card", "card_number", "студенческий",
		"номер студенческого", "студ. билет", "şahadatnama", "sahadatnama", "talyp şahadatnamasy", "belgi":
		return "student_card_number"
	case "group_name", "group", "группа", "учебная группа", "topar", "okuw topary":
		return "group_name"
	case "dormitory_name", "dormitory", "общежитие", "общежитие №", "ýatakhana", "ýatakhana №",
		"yatakhana", "umumy ýaşaýyş jaýy", "корпус", "building":
		return "dormitory_name"
	case "dormitory_room", "room", "room_number", "room number", "комната", "комната №",
		"номер комнаты", "комн.", "комн", "otag", "otag belgisi", "otag №":
		return "dormitory_room"
	case "phone", "tel", "телефон", "номер телефона", "telefon":
		return "phone"
	default:
		return ""
	}
}

// IsIgnoredImportFilename отфильтровывает временные/системные файлы и неподдерживаемые расширения из папок.
func IsIgnoredImportFilename(name string) bool {
	normalized := strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	if normalized == "" {
		return true
	}
	base := path.Base(normalized)
	if base == "" || base == "." || base == ".." {
		return true
	}
	if strings.HasPrefix(base, "~$") || strings.HasPrefix(base, ".") || strings.EqualFold(base, "thumbs.db") {
		return true
	}
	ext := strings.ToLower(path.Ext(base))
	if ext != "" && ext != ".xlsx" && ext != ".docx" && ext != ".csv" {
		return true
	}
	return false
}

// PathSegmentsWithoutExt разбивает относительный путь файла на сегменты и убирает расширение последнего файла.
func PathSegmentsWithoutExt(relPath string) []string {
	normalized := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	parts := strings.Split(normalized, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" && trimmed != "." {
			out = append(out, trimmed)
		}
	}
	if len(out) > 0 {
		last := out[len(out)-1]
		if ext := path.Ext(last); ext != "" {
			last = strings.TrimSpace(strings.TrimSuffix(last, ext))
		}
		if last != "" {
			out[len(out)-1] = last
		} else {
			out = out[:len(out)-1]
		}
	}
	return out
}

// ExtractRoomFromText пытается извлечь номер комнаты из имени файла или папки (не путая годы 2000–2099).
func ExtractRoomFromText(segment string) string {
	trimmed := strings.TrimSpace(segment)
	if trimmed == "" {
		return ""
	}
	if m := keywordRoomRe.FindStringSubmatch(trimmed); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	if standaloneRoomRe.MatchString(trimmed) {
		if year, err := strconv.Atoi(trimmed); err == nil && year >= 2000 && year <= 2099 {
			return ""
		}
		return trimmed
	}
	return ""
}

func isRoomToken(val string) bool {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" || len([]rune(trimmed)) > 12 {
		return false
	}
	return standaloneRoomRe.MatchString(trimmed) && ExtractRoomFromText(trimmed) != ""
}

// ParseStudentRows валидирует табличные строки импорта студентов без целевой группы по умолчанию.
func ParseStudentRows(rows [][]string) PreviewResult {
	return ParseStudentRowsWithOptions(rows, StudentParseOptions{})
}

// ParseStudentRowsWithDefault разбирает студентов из таблицы Excel/Word/CSV или простого списка ФИО (когда задана целевая группа).
func ParseStudentRowsWithDefault(rows [][]string, defaultGroupName string) PreviewResult {
	return ParseStudentRowsWithOptions(rows, StudentParseOptions{DefaultGroupName: defaultGroupName})
}

// CleanPersonFilename заменяет разделители в имени файла студента (например, Agahanowa_Narmina_Eldarowna) на пробелы.
func CleanPersonFilename(stem string) string {
	s := strings.NewReplacer("_", " ", ".", " ").Replace(strings.TrimSpace(stem))
	return strings.Join(strings.Fields(s), " ")
}

// IsPersonFilename проверяет, похоже ли имя файла на ФИО отдельного студента (2–5 слов из букв без цифр и служебных слов).
func IsPersonFilename(stem string) bool {
	cleaned := CleanPersonFilename(stem)
	if cleaned == "" {
		return false
	}
	words := strings.Fields(cleaned)
	if len(words) < 2 || len(words) > 5 {
		return false
	}
	nonPerson := map[string]bool{
		"spisok": true, "список": true, "sanaw": true, "list": true,
		"students": true, "студенты": true, "студент": true, "talyplar": true, "talyp": true,
		"topar": true, "topary": true, "group": true, "группа": true,
		"otag": true, "комната": true, "room": true,
		"общежитие": true, "ýatakhana": true, "yatakhana": true,
		"факультет": true, "fakultet": true, "fakulteti": true,
		"курс": true, "kurs": true, "шаблон": true, "template": true,
		"report": true, "otchet": true, "отчет": true, "отчёт": true, "hasabat": true,
		"umumy": true, "общий": true, "общая": true,
	}
	for _, w := range words {
		if utf8.RuneCountInString(w) < 2 {
			return false
		}
		if nonPerson[strings.ToLower(w)] {
			return false
		}
		for _, r := range w {
			if unicode.IsLetter(r) || r == '-' || r == '\'' || r == '’' {
				continue
			}
			return false
		}
	}
	return true
}

// IsPersonalDossierRows определяет, является ли документ анкетой / Maglumatnama одного студента.
func IsPersonalDossierRows(rows [][]string) bool {
	markers := []string{
		"maglumatnama", "маглуматнама", "анкета", "резюме", "личное дело",
		"şahsy maglumat", "doglan senesi", "doglan ýyly", "дата рождения",
		"milleti", "национальность", "ýaşaýan ýeri", "ýaşaýan salgysy",
		"место жительства", "pasport", "паспорт",
	}
	limit := len(rows)
	if limit > 30 {
		limit = 30
	}
	for i := 0; i < limit; i++ {
		joined := strings.ToLower(strings.Join(rows[i], " "))
		for _, m := range markers {
			if strings.Contains(joined, m) {
				return true
			}
		}
	}
	return false
}

func isVerticalKeyValueRow(rec []string) bool {
	if len(rec) != 2 {
		return false
	}
	left := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rec[0]), ":"))
	right := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rec[1]), ":"))
	if left == "" || right == "" {
		return false
	}
	leftNorm := normalizeStudentHeader(strings.ToLower(left))
	rightNorm := normalizeStudentHeader(strings.ToLower(right))
	return leftNorm != "" && rightNorm == ""
}

func findStudentHeaderRow(rows [][]string) (int, map[string]int, bool) {
	checked := 0
	for i, rec := range rows {
		if isEmptyRow(rec) {
			continue
		}
		if !isVerticalKeyValueRow(rec) {
			colIdx := buildColIdx(rec)
			if _, ok := colIdx["full_name"]; ok {
				return i, colIdx, true
			}
		}
		checked++
		if checked >= 5 {
			break
		}
	}
	return 0, nil, false
}

func normalizeDossierFieldKey(k string) string {
	clean := strings.TrimSpace(strings.TrimRight(strings.ToLower(k), ":"))
	if alias := normalizeStudentHeader(clean); alias != "" {
		return alias
	}
	switch clean {
	case "el telefony", "mobil", "mobil telefony", "telefon belgisi", "öý telefony", "мобильный телефон":
		return "phone"
	case "topary", "hünäri we topary", "fakulteti we topary", "kursy we topary":
		return "group_name"
	case "otagy", "ýaşaýan otagy":
		return "dormitory_room"
	case "ýatakhanasy":
		return "dormitory_name"
	case "doly ady", "familiýasy, ady, atasynyň ady", "familiýasy ady atasynyň ady":
		return "full_name"
	default:
		return ""
	}
}

func parseSingleStudentDossier(rows [][]string, opts StudentParseOptions) PreviewResult {
	res := PreviewResult{Kind: KindStudents, TotalRows: 1, Errors: []RowError{}}
	var fullName, card, group, dormName, dormRoom, phone string

	assignField := func(field, val string) {
		v := strings.TrimSpace(val)
		if v == "" {
			return
		}
		switch field {
		case "full_name":
			if fullName == "" {
				fullName = stripListPrefix(v)
			}
		case "student_card_number":
			if card == "" {
				card = v
			}
		case "group_name":
			if group == "" {
				group = v
			}
		case "dormitory_name":
			if dormName == "" {
				dormName = v
			}
		case "dormitory_room":
			if dormRoom == "" {
				dormRoom = v
			}
		case "phone":
			if phone == "" {
				phone = v
			}
		}
	}

	for _, rec := range rows {
		if isEmptyRow(rec) {
			continue
		}
		if len(rec) >= 2 {
			var parts []string
			for _, c := range rec[1:] {
				if trimmed := strings.TrimSpace(c); trimmed != "" {
					parts = append(parts, trimmed)
				}
			}
			if field := normalizeDossierFieldKey(rec[0]); field != "" {
				assignField(field, strings.Join(parts, " "))
			}
		} else if len(rec) == 1 {
			line := strings.TrimSpace(rec[0])
			if colonIdx := strings.Index(line, ":"); colonIdx > 0 {
				if field := normalizeDossierFieldKey(line[:colonIdx]); field != "" {
					assignField(field, line[colonIdx+1:])
				}
			}
		}

		for _, c := range rec {
			val := strings.TrimSpace(c)
			if val == "" {
				continue
			}
			if phone == "" {
				if m := turkmenPhoneRe.FindString(val); m != "" {
					phone = strings.Join(strings.Fields(m), " ")
				}
			}
			if group == "" && len(opts.KnownGroups) > 0 {
				if canon, ok := opts.KnownGroups[strings.ToLower(val)]; ok {
					group = canon
				} else {
					tokens := strings.FieldsFunc(val, func(r rune) bool {
						return unicode.IsSpace(r) || r == ',' || r == ';' || r == '(' || r == ')'
					})
					for _, tok := range tokens {
						if canon, ok := opts.KnownGroups[strings.ToLower(tok)]; ok {
							group = canon
							break
						}
					}
				}
			}
			if dormName == "" && len(opts.KnownDormitories) > 0 {
				lowerVal := strings.ToLower(val)
				if canon, ok := opts.KnownDormitories[lowerVal]; ok {
					dormName = canon
				} else {
					for k, canon := range opts.KnownDormitories {
						if strings.Contains(lowerVal, k) {
							dormName = canon
							break
						}
					}
				}
			}
		}
	}

	if fullName == "" && IsPersonFilename(opts.SourceFilename) {
		fullName = CleanPersonFilename(opts.SourceFilename)
	}
	if group == "" {
		group = strings.TrimSpace(opts.DefaultGroupName)
	}
	if dormName == "" {
		dormName = strings.TrimSpace(opts.DefaultDormitoryName)
	}
	if dormRoom == "" {
		dormRoom = strings.TrimSpace(opts.DefaultRoom)
	}
	autoCard := false
	if card == "" {
		card = "AUTO-001"
		autoCard = true
	}

	if fullName == "" {
		res.Errors = append(res.Errors, RowError{Row: 1, Field: "full_name", Message: "ФИО обязательно"})
		return res
	}
	if !opts.AllowDormitoryMatch && group == "" {
		res.Errors = append(res.Errors, RowError{Row: 1, Field: "group_name", Message: "укажите учебную группу (выберите группу в окне импорта)"})
		return res
	}

	res.ValidRows = 1
	res.Students = []StudentRow{{
		RowNumber:         1,
		FullName:          fullName,
		StudentCardNumber: card,
		AutoCard:          autoCard,
		GroupName:         group,
		DormitoryName:     dormName,
		DormitoryRoom:     dormRoom,
		Phone:             phone,
	}}
	return res
}

// ParseStudentRowsWithOptions разбирает студентов из таблицы, списка или анкеты одного студента с контекстом по умолчанию.
func ParseStudentRowsWithOptions(rows [][]string, opts StudentParseOptions) PreviewResult {
	res := PreviewResult{Kind: KindStudents, Errors: []RowError{}}
	if len(rows) == 0 {
		if IsPersonFilename(opts.SourceFilename) {
			return parseSingleStudentDossier(rows, opts)
		}
		return res
	}
	defaultGroup := strings.TrimSpace(opts.DefaultGroupName)
	defaultDorm := strings.TrimSpace(opts.DefaultDormitoryName)
	defaultRoom := strings.TrimSpace(opts.DefaultRoom)

	headerIdx, colIdx, hasFullNameHeader := findStudentHeaderRow(rows)
	if !hasFullNameHeader {
		if IsPersonFilename(opts.SourceFilename) || IsPersonalDossierRows(rows) {
			return parseSingleStudentDossier(rows, opts)
		}
		if defaultGroup != "" || opts.AllowDormitoryMatch {
			return parseHeaderlessStudentRowsWithOptions(rows, opts)
		}
		colIdx = buildColIdx(rows[0])
	}

	requiredCols := []string{"full_name"}
	if defaultGroup == "" && !opts.AllowDormitoryMatch {
		requiredCols = append(requiredCols, "student_card_number", "group_name")
	}
	for _, req := range requiredCols {
		if _, ok := colIdx[req]; !ok {
			res.Errors = append(res.Errors, RowError{Row: headerIdx + 1, Field: req, Message: "отсутствует обязательный столбец"})
		}
	}
	if len(res.Errors) > 0 {
		return res
	}

	for i := headerIdx + 1; i < len(rows); i++ {
		rec := rows[i]
		if isEmptyRow(rec) {
			continue
		}
		rowNum := i + 1
		res.TotalRows++

		fullName := stripListPrefix(cell(rec, colIdx["full_name"]))
		card := optionalCell(rec, colIdx, "student_card_number")
		group := optionalCell(rec, colIdx, "group_name")
		if group == "" && defaultGroup != "" {
			group = defaultGroup
		}
		phone := optionalCell(rec, colIdx, "phone")
		dormName := optionalCell(rec, colIdx, "dormitory_name")
		if dormName == "" && defaultDorm != "" {
			dormName = defaultDorm
		}
		dormRoom := optionalCell(rec, colIdx, "dormitory_room")
		if dormRoom == "" && defaultRoom != "" {
			dormRoom = defaultRoom
		}

		autoCard := false
		if card == "" && (defaultGroup != "" || opts.AllowDormitoryMatch) {
			card = fmt.Sprintf("AUTO-%03d", rowNum)
			autoCard = true
		}

		rowValid := true
		if fullName == "" {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "full_name", Message: "ФИО обязательно"})
			rowValid = false
		}
		if !opts.AllowDormitoryMatch {
			if card == "" {
				res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "student_card_number", Message: "номер студенческого обязателен"})
				rowValid = false
			}
			if group == "" {
				res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "group_name", Message: "название группы обязательно"})
				rowValid = false
			}
		}
		if rowValid {
			res.ValidRows++
			res.Students = append(res.Students, StudentRow{
				RowNumber:         rowNum,
				FullName:          fullName,
				StudentCardNumber: card,
				AutoCard:          autoCard,
				GroupName:         group,
				DormitoryName:     dormName,
				DormitoryRoom:     dormRoom,
				Phone:             phone,
			})
		}
	}
	return res
}

func parseHeaderlessStudentRowsWithOptions(rows [][]string, opts StudentParseOptions) PreviewResult {
	res := PreviewResult{Kind: KindStudents, Errors: []RowError{}}
	defaultGroup := strings.TrimSpace(opts.DefaultGroupName)
	defaultDorm := strings.TrimSpace(opts.DefaultDormitoryName)
	defaultRoom := strings.TrimSpace(opts.DefaultRoom)

	for i, rec := range rows {
		if isEmptyRow(rec) {
			continue
		}
		rowNum := i + 1
		res.TotalRows++

		var fullName, card, phone, dormRoom string
		if len(rec) == 1 {
			fullName = stripListPrefix(rec[0])
		} else {
			startIdx := 0
			first := strings.TrimRight(strings.TrimSpace(rec[0]), ".)")
			if _, err := strconv.Atoi(first); err == nil && len(rec) >= 2 {
				startIdx = 1
			}
			fullName = stripListPrefix(cell(rec, startIdx))
			for j := startIdx + 1; j < len(rec); j++ {
				val := cell(rec, j)
				if val == "" {
					continue
				}
				switch {
				case strings.HasPrefix(val, "+") && phone == "":
					phone = val
				case opts.AllowDormitoryMatch && dormRoom == "" && isRoomToken(val):
					dormRoom = val
				case card == "":
					card = val
				case phone == "":
					phone = val
				}
			}
		}

		if len([]rune(fullName)) < 2 {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "full_name", Message: "ФИО обязательно"})
			continue
		}
		if dormRoom == "" && defaultRoom != "" {
			dormRoom = defaultRoom
		}
		autoCard := false
		if card == "" {
			card = fmt.Sprintf("AUTO-%03d", rowNum)
			autoCard = true
		}
		res.ValidRows++
		res.Students = append(res.Students, StudentRow{
			RowNumber:         rowNum,
			FullName:          fullName,
			StudentCardNumber: card,
			AutoCard:          autoCard,
			GroupName:         defaultGroup,
			DormitoryName:     defaultDorm,
			DormitoryRoom:     dormRoom,
			Phone:             phone,
		})
	}
	return res
}

func stripListPrefix(s string) string {
	trimmed := strings.TrimSpace(s)
	trimmed = leadingListNumberRe.ReplaceAllString(trimmed, "")
	trimmed = strings.TrimLeft(trimmed, "•-*–— \t")
	return strings.TrimSpace(trimmed)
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

// GenerateTemporaryPassword генерирует читаемый временный пароль длиной 12 символов без похожих символов (0/O/1/l/I).
func GenerateTemporaryPassword() (string, error) {
	const (
		upper  = "ABCDEFGHJKLMNPQRSTUVWXYZ"
		lower  = "abcdefghijkmnpqrstuvwxyz"
		digits = "23456789"
		syms   = "!@#$%&*?"
		all    = upper + lower + digits + syms
	)
	pick := func(charset string) (byte, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return 0, err
		}
		return charset[n.Int64()], nil
	}

	buf := make([]byte, 12)
	required := []string{upper, upper, lower, lower, digits, digits, syms, syms}
	for i, cs := range required {
		ch, err := pick(cs)
		if err != nil {
			return "", fmt.Errorf("генерация временного пароля: %w", err)
		}
		buf[i] = ch
	}
	for i := len(required); i < len(buf); i++ {
		ch, err := pick(all)
		if err != nil {
			return "", fmt.Errorf("генерация временного пароля: %w", err)
		}
		buf[i] = ch
	}
	for i := len(buf) - 1; i > 0; i-- {
		jBig, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", fmt.Errorf("перемешивание временного пароля: %w", err)
		}
		j := int(jBig.Int64())
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf), nil
}

// ParseUserRows валидирует табличные строки импорта пользователей (§4.6).
// Столбец password необязателен: при пустом значении сервер сгенерирует временный пароль при применении.
func ParseUserRows(rows [][]string) PreviewResult {
	res := PreviewResult{Kind: KindUsers, Errors: []RowError{}}
	if len(rows) == 0 {
		return res
	}
	colIdx := buildColIdx(rows[0])
	for _, req := range []string{"username", "full_name", "role"} {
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
		password := optionalCell(rec, colIdx, "password")
		autoPass := password == ""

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
		if !autoPass && len(password) < 10 {
			res.Errors = append(res.Errors, RowError{Row: rowNum, Field: "password", Message: "пароль не короче 10 символов"})
			rowValid = false
		}
		if rowValid {
			res.ValidRows++
			res.Users = append(res.Users, UserRow{
				RowNumber:    rowNum,
				Username:     username,
				FullName:     fullName,
				Role:         role,
				FacultyCode:  facCode,
				Password:     password,
				AutoPassword: autoPass,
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
			{"teacher2", "Berdiýew Serdar", "teacher", "ECON", ""},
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
