package imports

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// IsDOCX проверяет, содержит ли ZIP-архив основной документ Word (word/document.xml).
func IsDOCX(data []byte) bool {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			return true
		}
	}
	return false
}

// ReadDOCX извлекает таблицу строк (или список непустых абзацев) из файла Microsoft Word (.docx).
func ReadDOCX(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("некорректный файл docx: %w", err)
	}

	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return nil, fmt.Errorf("в файле docx не найден word/document.xml")
	}

	rc, err := docFile.Open()
	if err != nil {
		return nil, fmt.Errorf("открытие word/document.xml: %w", err)
	}
	defer func() { _ = rc.Close() }()

	dec := xml.NewDecoder(io.LimitReader(rc, maxXLSXEntryBytes))

	var tableRows [][]string
	var paragraphs []string

	tblDepth := 0
	inRow := false
	cellDepth := 0
	var curRow []string
	var cellParts []string
	var curPara strings.Builder
	inPara := false

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("разбор word/document.xml: %w", err)
		}

		switch se := tok.(type) {
		case xml.StartElement:
			switch se.Name.Local {
			case "tbl":
				tblDepth++
			case "tr":
				if tblDepth == 1 {
					inRow = true
					curRow = nil
				}
			case "tc":
				if tblDepth == 1 && inRow {
					if cellDepth == 0 {
						cellParts = nil
					}
					cellDepth++
				}
			case "p":
				inPara = true
				curPara.Reset()
			case "tab":
				if inPara {
					curPara.WriteByte('\t')
				}
			case "t":
				var txt string
				if err := dec.DecodeElement(&txt, &se); err != nil {
					return nil, fmt.Errorf("чтение текста docx: %w", err)
				}
				if inPara {
					curPara.WriteString(txt)
				}
			}
		case xml.EndElement:
			switch se.Name.Local {
			case "p":
				if inPara {
					text := strings.TrimSpace(curPara.String())
					if tblDepth > 0 && cellDepth > 0 {
						if text != "" {
							cellParts = append(cellParts, text)
						}
					} else if tblDepth == 0 && text != "" {
						paragraphs = append(paragraphs, text)
					}
					inPara = false
				}
			case "tc":
				if tblDepth == 1 && inRow && cellDepth > 0 {
					cellDepth--
					if cellDepth == 0 {
						curRow = append(curRow, strings.TrimSpace(strings.Join(cellParts, " ")))
					}
				}
			case "tr":
				if tblDepth == 1 && inRow {
					if !isEmptyRow(curRow) {
						tableRows = append(tableRows, curRow)
					}
					inRow = false
				}
			case "tbl":
				if tblDepth > 0 {
					tblDepth--
				}
			}
		}
	}

	if len(tableRows) > 0 {
		return tableRows, nil
	}
	out := make([][]string, 0, len(paragraphs))
	for _, p := range paragraphs {
		if strings.Contains(p, "\t") {
			parts := strings.Split(p, "\t")
			for i := range parts {
				parts[i] = strings.TrimSpace(parts[i])
			}
			if !isEmptyRow(parts) {
				out = append(out, parts)
			}
		} else {
			out = append(out, []string{p})
		}
	}
	return out, nil
}
