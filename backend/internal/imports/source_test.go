package imports

import (
	"context"
	"strings"
	"testing"
)

func TestCSVSourceParseStudents(t *testing.T) {
	input := "\uFEFFfull_name,student_card_number,group_name,phone\n" +
		"Амангельдыев Сердар,ST-1001,ЭК-21,+99361000001\n" +
		",ST-1002,ЭК-21,\n"

	res, err := (CSVSource{}).ParseStudents(context.Background(), strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseStudents: %v", err)
	}
	if res.TotalRows != 2 || res.ValidRows != 1 || len(res.Errors) != 1 {
		t.Fatalf("неожиданный результат разбора: %+v", res)
	}
	if res.Errors[0].Row != 3 || res.Errors[0].Field != "full_name" {
		t.Fatalf("неожиданная ошибка строки: %+v", res.Errors[0])
	}
}

func TestParseUserRows_OptionalPasswordAndGenerateTemporaryPassword(t *testing.T) {
	rows := [][]string{
		{"username", "full_name", "role", "faculty_code"},
		{"t101", "Teacher One", "teacher", "ECON"},
	}
	res := ParseUserRows(rows)
	if res.ValidRows != 1 || len(res.Errors) != 0 || !res.Users[0].AutoPassword {
		t.Fatalf("expected AutoPassword=true when password column omitted, got %+v", res)
	}

	shortRows := [][]string{
		{"username", "full_name", "role", "faculty_code", "password"},
		{"t102", "Teacher Two", "teacher", "ECON", "short"},
		{"t103", "Teacher Three", "teacher", "ECON", ""},
	}
	res2 := ParseUserRows(shortRows)
	if res2.ValidRows != 1 || len(res2.Errors) != 1 || !res2.Users[0].AutoPassword {
		t.Fatalf("expected 1 valid auto-password user and 1 short password error, got %+v", res2)
	}

	p1, err := GenerateTemporaryPassword()
	if err != nil {
		t.Fatalf("GenerateTemporaryPassword: %v", err)
	}
	p2, err := GenerateTemporaryPassword()
	if err != nil {
		t.Fatalf("GenerateTemporaryPassword 2: %v", err)
	}
	if len(p1) != 12 || p1 == p2 {
		t.Fatalf("unexpected generated passwords: p1=%q p2=%q", p1, p2)
	}
	if strings.ContainsAny(p1, "0O1lI") {
		t.Fatalf("temporary password %q contains ambiguous characters", p1)
	}
}
