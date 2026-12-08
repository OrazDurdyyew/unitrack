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

func TestFolderImportHelpersAndStudentParseOptions(t *testing.T) {
	if !IsIgnoredImportFilename("~$spisok.docx") || !IsIgnoredImportFilename("folder/.DS_Store") || !IsIgnoredImportFilename("photo.jpg") {
		t.Fatal("expected lock/hidden/non-table files to be ignored")
	}
	if IsIgnoredImportFilename("Dorm1/Otag 204.xlsx") || IsIgnoredImportFilename("YK-101.docx") || IsIgnoredImportFilename("list.CSV") {
		t.Fatal("expected .xlsx/.docx/.csv files not to be ignored")
	}

	segs := PathSegmentsWithoutExt(`Dorm1\YK-101\Otag 204.docx`)
	if len(segs) != 3 || segs[0] != "Dorm1" || segs[1] != "YK-101" || segs[2] != "Otag 204" {
		t.Fatalf("unexpected path segments: %+v", segs)
	}

	cases := []struct {
		in   string
		want string
	}{
		{"204", "204"},
		{"Otag 204", "204"},
		{"Комната 305A", "305A"},
		{"room_12-B", "12-B"},
		{"2026", ""},
		{"YK-101", ""},
		{"Dorm 2026", ""},
	}
	for _, tc := range cases {
		if got := ExtractRoomFromText(tc.in); got != tc.want {
			t.Errorf("ExtractRoomFromText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// Таблица с титульной строкой над шапкой и заселением по умолчанию.
	rowsWithTitle := [][]string{
		{"Ýatakhana №1 — Spisok"},
		{"№", "F.A.A.", "Otag belgisi"},
		{"1", "Amanow Aman", "204"},
		{"2", "Berdiýew Serdar", ""},
	}
	res := ParseStudentRowsWithOptions(rowsWithTitle, StudentParseOptions{
		DefaultDormitoryName: "Ýatakhana №1",
		DefaultRoom:          "205",
		AllowDormitoryMatch:  true,
	})
	if res.TotalRows != 2 || res.ValidRows != 2 || len(res.Errors) != 0 {
		t.Fatalf("unexpected titled table parse result: %+v", res)
	}
	if res.Students[0].DormitoryName != "Ýatakhana №1" || res.Students[0].DormitoryRoom != "204" {
		t.Fatalf("unexpected row 0: %+v", res.Students[0])
	}
	if res.Students[1].DormitoryRoom != "205" || !res.Students[1].AutoCard {
		t.Fatalf("unexpected row 1: %+v", res.Students[1])
	}

	// Список без шапки из Word: ФИО + комната в следующей колонке.
	headerless := [][]string{
		{"1.", "Mämmedowa Aýgül", "310"},
		{"2.", "Durdyýew Nazar", "+99361001122"},
	}
	res2 := ParseStudentRowsWithOptions(headerless, StudentParseOptions{
		DefaultDormitoryName: "Ýatakhana №1",
		DefaultRoom:          "101",
		AllowDormitoryMatch:  true,
	})
	if res2.ValidRows != 2 || res2.Students[0].DormitoryRoom != "310" || res2.Students[1].DormitoryRoom != "101" || res2.Students[1].Phone != "+99361001122" {
		t.Fatalf("unexpected headerless dorm parse result: %+v", res2)
	}
}

func TestPersonalDossierFilenameAndVerticalTableParsing(t *testing.T) {
	if !IsPersonFilename("Agahanowa_Narmina_Eldarowna") {
		t.Fatal("expected Agahanowa_Narmina_Eldarowna to be detected as person filename")
	}
	if !IsPersonFilename("Aripjanowa_Çynar_Aripjan_gyzy") {
		t.Fatal("expected Aripjanowa_Çynar_Aripjan_gyzy to be detected as person filename")
	}
	for _, bad := range []string{"YK-101", "Otag 204", "Spisok_studentov", "Talyp"} {
		if IsPersonFilename(bad) {
			t.Errorf("did not expect %q to be treated as person filename", bad)
		}
	}

	// Вертикальная таблица Maglumatnama (2 колонки: ключ/значение) должна разбираться как 1 студент, а не таблица заголовков.
	maglumatnama := [][]string{
		{"MAGLUMATNAMA"},
		{"F.A.A.", "Agahanowa Narmina Eldarowna"},
		{"Doglan ýyly", "2005"},
		{"El telefony", "+993 61 001122"},
	}
	res := ParseStudentRowsWithOptions(maglumatnama, StudentParseOptions{
		SourceFilename:   "Agahanowa_Narmina_Eldarowna",
		KnownGroups:      map[string]string{"yk-101": "YK-101"},
		DefaultGroupName: "YK-101",
	})
	if res.TotalRows != 1 || res.ValidRows != 1 || len(res.Errors) != 0 {
		t.Fatalf("unexpected maglumatnama result: %+v", res)
	}
	st := res.Students[0]
	if st.FullName != "Agahanowa Narmina Eldarowna" || st.GroupName != "YK-101" || st.Phone != "+993 61 001122" {
		t.Fatalf("unexpected parsed dossier student: %+v", st)
	}

	// Пустой или нестандартный docx без таблицы, но названный именем студента и с выбранной группой.
	emptyDoc := ParseStudentRowsWithOptions(nil, StudentParseOptions{
		SourceFilename:   "Aripjanowa_Çynar_Aripjan_gyzy",
		DefaultGroupName: "YK-101",
	})
	if emptyDoc.TotalRows != 1 || emptyDoc.ValidRows != 1 || emptyDoc.Students[0].FullName != "Aripjanowa Çynar Aripjan gyzy" {
		t.Fatalf("unexpected fallback filename dossier result: %+v", emptyDoc)
	}
}
