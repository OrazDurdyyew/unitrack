package imports

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	maxXLSXEntryBytes = 32 << 20
	maxXLSXColumns    = 256
	maxXLSXRows       = 50000
)

// WriteXLSX формирует корректный файл Excel (.xlsx, Office Open XML) без внешних зависимостей.
// Первая строка оформляется полужирным шрифтом; все значения записываются как UTF-8 inlineStr.
func WriteXLSX(sheetName string, rows [][]string) ([]byte, error) {
	if strings.TrimSpace(sheetName) == "" {
		sheetName = "Sheet1"
	}
	if len(sheetName) > 31 {
		sheetName = sheetName[:31]
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
		"xl/workbook.xml": fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="%s" sheetId="1" r:id="rId1"/>
  </sheets>
</workbook>`, escapeXMLAttr(sheetName)),
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <fonts count="2">
    <font><sz val="11"/><name val="Calibri"/></font>
    <font><b/><sz val="11"/><name val="Calibri"/></font>
  </fonts>
  <fills count="2">
    <fill><patternFill patternType="none"/></fill>
    <fill><patternFill patternType="solid"><fgColor rgb="FFE8F5E9"/></patternFill></fill>
  </fills>
  <borders count="1">
    <border><left/><right/><top/><bottom/><diagonal/></border>
  </borders>
  <cellStyleXfs count="1">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>
  </cellStyleXfs>
  <cellXfs count="2">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
    <xf numFmtId="0" fontId="1" fillId="1" borderId="0" xfId="0" applyFont="1" applyFill="1"/>
  </cellXfs>
</styleSheet>`,
		"xl/worksheets/sheet1.xml": buildSheetXML(rows),
	}

	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			return nil, fmt.Errorf("создание записи zip %s: %w", name, err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			return nil, fmt.Errorf("запись %s: %w", name, err)
		}
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("закрытие архива xlsx: %w", err)
	}
	return buf.Bytes(), nil
}

func buildSheetXML(rows [][]string) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for rIdx, row := range rows {
		rowNum := rIdx + 1
		sb.WriteString(`<row r="`)
		sb.WriteString(strconv.Itoa(rowNum))
		sb.WriteString(`">`)
		for cIdx, val := range row {
			ref := colIndexToLetters(cIdx) + strconv.Itoa(rowNum)
			styleAttr := ""
			if rIdx == 0 {
				styleAttr = ` s="1"`
			}
			sb.WriteString(`<c r="`)
			sb.WriteString(ref)
			sb.WriteString(`" t="inlineStr"`)
			sb.WriteString(styleAttr)
			sb.WriteString(`><is><t>`)
			sb.WriteString(escapeXMLText(val))
			sb.WriteString(`</t></is></c>`)
		}
		sb.WriteString(`</row>`)
	}
	sb.WriteString(`</sheetData></worksheet>`)
	return sb.String()
}

func colIndexToLetters(idx int) string {
	var chars []byte
	n := idx + 1
	for n > 0 {
		rem := (n - 1) % 26
		chars = append([]byte{byte('A' + rem)}, chars...)
		n = (n - 1) / 26
	}
	return string(chars)
}

func colLettersToIndex(ref string) int {
	idx := 0
	letters := 0
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		switch {
		case c >= 'A' && c <= 'Z':
			letters++
			if letters > 3 {
				return -1
			}
			idx = idx*26 + int(c-'A'+1)
		case c >= 'a' && c <= 'z':
			letters++
			if letters > 3 {
				return -1
			}
			idx = idx*26 + int(c-'a'+1)
		default:
			if idx == 0 {
				return -1
			}
			return idx - 1
		}
	}
	if idx == 0 {
		return -1
	}
	return idx - 1
}

func escapeXMLText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func escapeXMLAttr(s string) string {
	return strings.ReplaceAll(escapeXMLText(s), `"`, "&quot;")
}

// ReadXLSX читает первый лист книги .xlsx и возвращает таблицу строковых значений.
func ReadXLSX(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("некорректный файл xlsx: %w", err)
	}

	var sharedStringsFile *zip.File
	var sheetFile *zip.File
	for _, f := range zr.File {
		switch {
		case f.Name == "xl/sharedStrings.xml":
			sharedStringsFile = f
		case f.Name == "xl/worksheets/sheet1.xml":
			sheetFile = f
		case sheetFile == nil && strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml"):
			sheetFile = f
		}
	}
	if sheetFile == nil {
		return nil, fmt.Errorf("в файле xlsx не найден лист данных")
	}

	var shared []string
	if sharedStringsFile != nil {
		var err error
		shared, err = parseSharedStrings(sharedStringsFile)
		if err != nil {
			return nil, err
		}
	}

	rc, err := sheetFile.Open()
	if err != nil {
		return nil, fmt.Errorf("открытие листа xlsx: %w", err)
	}
	defer func() { _ = rc.Close() }()

	type inlineStr struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	}
	type xmlCell struct {
		Ref  string    `xml:"r,attr"`
		Type string    `xml:"t,attr"`
		V    string    `xml:"v"`
		IS   inlineStr `xml:"is"`
	}
	type xmlRow struct {
		Cells []xmlCell `xml:"c"`
	}
	type xmlWorksheet struct {
		Rows []xmlRow `xml:"sheetData>row"`
	}

	var ws xmlWorksheet
	if err := xml.NewDecoder(io.LimitReader(rc, maxXLSXEntryBytes)).Decode(&ws); err != nil {
		return nil, fmt.Errorf("разбор листа xlsx: %w", err)
	}
	if len(ws.Rows) > maxXLSXRows {
		return nil, fmt.Errorf("превышено максимальное число строк в xlsx (%d)", maxXLSXRows)
	}

	out := make([][]string, 0, len(ws.Rows))
	for _, r := range ws.Rows {
		maxCol := -1
		for i, c := range r.Cells {
			col := colLettersToIndex(c.Ref)
			if c.Ref != "" && col < 0 {
				return nil, fmt.Errorf("некорректная ссылка на ячейку xlsx: %q", c.Ref)
			}
			if col < 0 {
				col = i
			}
			if col >= maxXLSXColumns {
				return nil, fmt.Errorf("превышено максимальное число столбцов в xlsx (%d)", maxXLSXColumns)
			}
			if col > maxCol {
				maxCol = col
			}
		}
		if maxCol < 0 {
			continue
		}
		rowVals := make([]string, maxCol+1)
		for i, c := range r.Cells {
			col := colLettersToIndex(c.Ref)
			if col < 0 {
				col = i
			}
			if col >= maxXLSXColumns {
				return nil, fmt.Errorf("превышено максимальное число столбцов в xlsx (%d)", maxXLSXColumns)
			}
			var val string
			switch c.Type {
			case "s":
				if idx, err := strconv.Atoi(strings.TrimSpace(c.V)); err == nil && idx >= 0 && idx < len(shared) {
					val = shared[idx]
				}
			case "inlineStr":
				if c.IS.T != "" {
					val = c.IS.T
				} else if len(c.IS.R) > 0 {
					var sb strings.Builder
					for _, run := range c.IS.R {
						sb.WriteString(run.T)
					}
					val = sb.String()
				}
			default:
				val = c.V
			}
			rowVals[col] = strings.TrimSpace(val)
		}
		out = append(out, rowVals)
	}
	return out, nil
}

func parseSharedStrings(f *zip.File) ([]string, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("открытие sharedStrings.xml: %w", err)
	}
	defer func() { _ = rc.Close() }()

	type xmlSI struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	}
	type xmlSST struct {
		Items []xmlSI `xml:"si"`
	}
	var sst xmlSST
	if err := xml.NewDecoder(io.LimitReader(rc, maxXLSXEntryBytes)).Decode(&sst); err != nil {
		return nil, fmt.Errorf("разбор sharedStrings.xml: %w", err)
	}
	out := make([]string, 0, len(sst.Items))
	for _, si := range sst.Items {
		if si.T != "" {
			out = append(out, si.T)
		} else {
			var sb strings.Builder
			for _, run := range si.R {
				sb.WriteString(run.T)
			}
			out = append(out, sb.String())
		}
	}
	return out, nil
}
