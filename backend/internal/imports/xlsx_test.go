package imports

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestWriteAndReadXLSX_RoundTrip(t *testing.T) {
	input := [][]string{
		{"full_name", "student_card_number", "group_name"},
		{"Amanow Myrat", "ST-01", "YK-101"},
		{"Иванова Анна", "ST-02", "ЭК-201"},
		{"Gurbanowa Gözel", "ST-03", "ÝK-301"},
	}

	raw, err := WriteXLSX("Students", input)
	if err != nil {
		t.Fatalf("WriteXLSX: %v", err)
	}
	if !bytes.HasPrefix(raw, []byte("PK")) {
		t.Fatalf("expected ZIP magic bytes")
	}

	got, err := ReadXLSX(raw)
	if err != nil {
		t.Fatalf("ReadXLSX: %v", err)
	}
	if len(got) != len(input) {
		t.Fatalf("rows len = %d, want %d", len(got), len(input))
	}
	for r := range input {
		for c := range input[r] {
			if got[r][c] != input[r][c] {
				t.Fatalf("cell[%d][%d] = %q, want %q", r, c, got[r][c], input[r][c])
			}
		}
	}
}

func TestParseTable_SemicolonCSVAndValidators(t *testing.T) {
	csvGroups := "\uFEFFfaculty_code;name;admission_year;shift;curator_username\n" +
		"ECON;YK-101;2026;morning;teacher\n" +
		";YK-BAD;1990;;\n"
	rows, err := ParseTable([]byte(csvGroups))
	if err != nil {
		t.Fatalf("ParseTable CSV: %v", err)
	}
	res := ParseGroupRows(rows)
	if res.TotalRows != 2 || res.ValidRows != 1 || len(res.Errors) == 0 {
		t.Fatalf("unexpected group parse result: %+v", res)
	}

	usersRes := ParseUserRows([][]string{
		{"username", "full_name", "role", "faculty_code", "password"},
		{"t2", "Berdiýew A.", "teacher", "ECON", "Password2026!"},
		{"ab", "Short", "invalid_role", "ECON", "123"},
	})
	if usersRes.TotalRows != 2 || usersRes.ValidRows != 0 {
		t.Fatalf("expected 0 valid rows due to short username/invalid row, got: %+v", usersRes)
	}
	usersOK := ParseUserRows([][]string{
		{"username", "full_name", "role", "faculty_code", "password"},
		{"teacher2", "Berdiýew A.", "teacher", "ECON", "Password2026!"},
	})
	if usersOK.ValidRows != 1 || len(usersOK.Errors) != 0 {
		t.Fatalf("expected 1 valid user row, got: %+v", usersOK)
	}
}

func TestTemplateXLSX_AllKinds(t *testing.T) {
	for _, kind := range []Kind{KindStudents, KindGroups, KindUsers} {
		data, err := TemplateXLSX(kind)
		if err != nil {
			t.Fatalf("TemplateXLSX(%s): %v", kind, err)
		}
		if !bytes.HasPrefix(data, []byte("PK")) {
			t.Fatalf("TemplateXLSX(%s) is not xlsx", kind)
		}
		rows, err := ReadXLSX(data)
		if err != nil || len(rows) < 2 {
			t.Fatalf("ReadXLSX template %s failed: len=%d err=%v", kind, len(rows), err)
		}
	}
}

func TestReadXLSX_RejectsOversizedColumnRef(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatalf("Create sheet1: %v", err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData><row><c r="ZZZZ1" t="inlineStr"><is><t>bomb</t></is></c></row></sheetData>
</worksheet>`))
	_ = zw.Close()

	if _, err := ReadXLSX(buf.Bytes()); err == nil {
		t.Fatalf("expected error for oversized column ref ZZZZ1")
	}
}
