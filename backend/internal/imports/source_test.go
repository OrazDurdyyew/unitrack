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
