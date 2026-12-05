package imports_test

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/OrazDurdyyew/unitrack/backend/internal/imports"
)

func buildTestDOCX(t *testing.T, documentXML string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fw, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatalf("create word/document.xml: %v", err)
	}
	if _, err := fw.Write([]byte(documentXML)); err != nil {
		t.Fatalf("write word/document.xml: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestParseTable_DOCXTableWithTurkmenHeaders(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:tbl>
      <w:tr>
        <w:tc><w:p><w:r><w:t>№</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>F.A.A.</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Telefon</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>1</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Amanow Myrat</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>+99361000001</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>2</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Berdiýewa Aýna</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>+99362000002</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
  </w:body>
</w:document>`

	data := buildTestDOCX(t, doc)
	if !imports.IsDOCX(data) {
		t.Fatalf("expected IsDOCX=true")
	}
	rows, err := imports.ParseTable(data)
	if err != nil {
		t.Fatalf("ParseTable docx: %v", err)
	}
	res := imports.ParseStudentRowsWithDefault(rows, "YK-101")
	if res.ValidRows != 2 || len(res.Errors) != 0 {
		t.Fatalf("expected 2 valid rows and 0 errors, got %+v", res)
	}
	if !res.Students[0].AutoCard || res.Students[0].GroupName != "YK-101" || res.Students[0].FullName != "Amanow Myrat" {
		t.Fatalf("unexpected first student: %+v", res.Students[0])
	}
}

func TestParseTable_DOCXNumberedParagraphList(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>1. Amanow Myrat</w:t></w:r></w:p>
    <w:p><w:r><w:t>2) Berdiýewa Aýna</w:t></w:r></w:p>
  </w:body>
</w:document>`

	rows, err := imports.ParseTable(buildTestDOCX(t, doc))
	if err != nil {
		t.Fatalf("ParseTable docx paragraphs: %v", err)
	}
	res := imports.ParseStudentRowsWithDefault(rows, "YK-101")
	if res.ValidRows != 2 || len(res.Errors) != 0 {
		t.Fatalf("expected 2 valid rows from numbered Word list, got %+v", res)
	}
	if res.Students[0].FullName != "Amanow Myrat" || res.Students[1].FullName != "Berdiýewa Aýna" {
		t.Fatalf("expected stripped numbering, got %+v", res.Students)
	}
}
