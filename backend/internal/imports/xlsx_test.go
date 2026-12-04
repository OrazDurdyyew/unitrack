package imports

import (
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
