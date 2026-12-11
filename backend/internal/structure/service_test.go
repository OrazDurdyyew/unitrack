package structure_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
)

func TestStructure_FacultiesGroupsCuratorClearAndHistory(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := structure.NewService(pool)

	fac, err := svc.CreateFaculty(ctx, "ECON", "Факультет экономики")
	if err != nil {
		t.Fatalf("CreateFaculty: %v", err)
	}
	updatedFac, err := svc.UpdateFaculty(ctx, fac.ID, nil, new("Факультет цифровой экономики"), nil)
	if err != nil {
		t.Fatalf("UpdateFaculty: %v", err)
	}
	if updatedFac.Name != "Факультет цифровой экономики" {
		t.Fatalf("unexpected faculty name: %s", updatedFac.Name)
	}

	_, err = svc.CreateAcademicYear(ctx, "2026/2027", 2026, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 6, 30, 0, 0, 0, 0, time.UTC), true)
	if err != nil {
		t.Fatalf("CreateAcademicYear: %v", err)
	}

	curatorID := fac.ID
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (username, full_name, password_hash, role, faculty_id)
		VALUES ('teacher1', 'Преподаватель 1', 'hash', 'teacher', $1)
		RETURNING id
	`, fac.ID).Scan(&curatorID); err != nil {
		t.Fatalf("insert teacher: %v", err)
	}

	g, err := svc.CreateStudyGroupWithCustomFields(ctx, fac.ID, "YK-101", 2025, "morning", &curatorID, map[string]any{"specialization": "Финансы"})
	if err != nil {
		t.Fatalf("CreateStudyGroup: %v", err)
	}
	if g.Course != 2 || g.CuratorID == nil || *g.CuratorID != curatorID || g.CustomFields["specialization"] != "Финансы" {
		t.Fatalf("unexpected group after create: %+v", g)
	}

	// Переименование и снятие куратора (clearCurator = true) + сохранение custom_fields.
	renamed, err := svc.UpdateStudyGroupWithCustomFields(ctx, g.ID, new("YK-101-A"), nil, nil, nil, true, nil, false)
	if err != nil {
		t.Fatalf("UpdateStudyGroup: %v", err)
	}
	if renamed.Name != "YK-101-A" || renamed.CuratorID != nil || renamed.CustomFields["specialization"] != "Финансы" {
		t.Fatalf("expected renamed group with nil curator and preserved custom_fields, got %+v", renamed)
	}

	var histCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM group_name_history WHERE group_id = $1`, g.ID).Scan(&histCount); err != nil {
		t.Fatalf("count group_name_history: %v", err)
	}
	if histCount != 2 {
		t.Fatalf("histCount = %d, want 2", histCount)
	}

	if _, err := svc.CreateStudyGroup(ctx, fac.ID, "YK-101-A", 2026, "morning", nil); !errors.Is(err, structure.ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate group name, got %v", err)
	}

	allowed, err := svc.ListAllowedGroupIDs(ctx, &fac.ID, nil)
	if err != nil || len(allowed) != 1 || allowed[0] != g.ID {
		t.Fatalf("unexpected ListAllowedGroupIDs: %v err=%v", allowed, err)
	}

	g2, err := svc.CreateStudyGroup(ctx, fac.ID, "YK-102", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("CreateStudyGroup g2: %v", err)
	}
	p1, more1, err := svc.ListStudyGroupsPaginated(ctx, &fac.ID, nil, 1, 0)
	if err != nil || len(p1) != 1 || !more1 {
		t.Fatalf("expected page 1 len=1 hasMore=true, got len=%d more=%v err=%v", len(p1), more1, err)
	}
	p2, more2, err := svc.ListStudyGroupsPaginated(ctx, &fac.ID, nil, 1, 1)
	if err != nil || len(p2) != 1 || more2 || p2[0].ID != g2.ID {
		t.Fatalf("expected page 2 len=1 hasMore=false id=%s, got %+v more=%v err=%v", g2.ID, p2, more2, err)
	}
}

func TestStructure_RolloverAcademicYear(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := structure.NewService(pool)

	fac, err := svc.CreateFaculty(ctx, "RLV", "Rollover Fac")
	if err != nil {
		t.Fatalf("CreateFaculty: %v", err)
	}
	y1, err := svc.CreateAcademicYear(ctx, "2026/2027", 2026, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 6, 30, 0, 0, 0, 0, time.UTC), true)
	if err != nil {
		t.Fatalf("create y1: %v", err)
	}
	y2, err := svc.CreateAcademicYear(ctx, "2027/2028", 2027, time.Date(2027, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 6, 30, 0, 0, 0, 0, time.UTC), false)
	if err != nil {
		t.Fatalf("create y2: %v", err)
	}

	gFirst, err := svc.CreateStudyGroup(ctx, fac.ID, "YK-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("create gFirst: %v", err)
	}
	gFifth, err := svc.CreateStudyGroup(ctx, fac.ID, "YK-501", 2022, "morning", nil)
	if err != nil {
		t.Fatalf("create gFifth: %v", err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id, status) VALUES ('Студент Выпуск', 'RLV-1', $1, 'studying')`, gFifth.ID); err != nil {
		t.Fatalf("insert studying student: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id, status) VALUES ('Студент Академ', 'RLV-2', $1, 'academic_leave')`, gFifth.ID); err != nil {
		t.Fatalf("insert academic_leave student: %v", err)
	}

	res, err := svc.RolloverAcademicYear(ctx, y2.ID, 5)
	if err != nil {
		t.Fatalf("RolloverAcademicYear: %v", err)
	}
	if res.AcademicYearID != y2.ID || res.GroupsPromoted != 1 || res.GroupsGraduated != 1 || res.StudentsGraduated != 1 {
		t.Fatalf("unexpected rollover result: %+v", res)
	}

	afterFirst, err := svc.GetStudyGroup(ctx, gFirst.ID)
	if err != nil || afterFirst.Name != "YK-201" || afterFirst.Course != 2 || afterFirst.Status != "active" {
		t.Fatalf("expected YK-201 course 2 active, got %+v err=%v", afterFirst, err)
	}
	afterFifth, err := svc.GetStudyGroup(ctx, gFifth.ID)
	if err != nil || afterFifth.Status != "graduated" {
		t.Fatalf("expected YK-501 graduated, got %+v err=%v", afterFifth, err)
	}

	var histCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM group_name_history WHERE group_id = $1`, gFirst.ID).Scan(&histCount); err != nil || histCount != 2 {
		t.Fatalf("expected 2 name history entries for YK-101 -> YK-201, got %d err=%v", histCount, err)
	}

	var acadStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM students WHERE student_card_number = 'RLV-2'`).Scan(&acadStatus); err != nil || acadStatus != "academic_leave" {
		t.Fatalf("academic_leave student must remain academic_leave, got %q err=%v", acadStatus, err)
	}

	var y1Current, y2Current bool
	if err := pool.QueryRow(ctx, `SELECT is_current FROM academic_years WHERE id = $1`, y1.ID).Scan(&y1Current); err != nil {
		t.Fatalf("check y1: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT is_current FROM academic_years WHERE id = $1`, y2.ID).Scan(&y2Current); err != nil {
		t.Fatalf("check y2: %v", err)
	}
	if y1Current || !y2Current {
		t.Fatalf("expected y1Current=false y2Current=true, got y1=%v y2=%v", y1Current, y2Current)
	}

	hist, err := svc.ListStudyGroupNameHistory(ctx, gFirst.ID)
	if err != nil || len(hist) != 2 || hist[0].Name != "YK-201" {
		t.Fatalf("ListStudyGroupNameHistory: got %+v err=%v", hist, err)
	}

	// Третий год с конфликтом имени и ручным override.
	y3, err := svc.CreateAcademicYear(ctx, "2028/2029", 2028, time.Date(2028, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2029, 6, 30, 0, 0, 0, 0, time.UTC), false)
	if err != nil {
		t.Fatalf("create y3: %v", err)
	}
	if _, err := svc.CreateStudyGroup(ctx, fac.ID, "YK-301", 2026, "morning", nil); err != nil {
		t.Fatalf("create blocking YK-301: %v", err)
	}
	prev, err := svc.PreviewRolloverAcademicYear(ctx, y3.ID, 5)
	if err != nil {
		t.Fatalf("PreviewRolloverAcademicYear: %v", err)
	}
	if len(prev.Items) < 2 {
		t.Fatalf("expected >= 2 preview items, got %+v", prev)
	}
	var foundConflict bool
	for _, it := range prev.Items {
		if it.GroupID == gFirst.ID {
			if it.Action != "promote" || it.CurrentName != "YK-201" || it.ProposedName != "YK-301" || !it.HasConflict {
				t.Fatalf("expected conflict preview for YK-201 -> YK-301, got %+v", it)
			}
			foundConflict = true
		}
	}
	if !foundConflict {
		t.Fatalf("did not find gFirst in preview items: %+v", prev.Items)
	}

	overrides := map[uuid.UUID]string{
		gFirst.ID: "YK-301-SP",
	}
	if _, err := svc.RolloverAcademicYearWithOverrides(ctx, y3.ID, 5, overrides); err != nil {
		t.Fatalf("RolloverAcademicYearWithOverrides: %v", err)
	}
	afterOverride, err := svc.GetStudyGroup(ctx, gFirst.ID)
	if err != nil || afterOverride.Name != "YK-301-SP" {
		t.Fatalf("expected overridden name YK-301-SP, got %+v err=%v", afterOverride, err)
	}

	// Выборочный перевод: выбираем только одну группу (gFirst), вторая (blocking YK-301) остаётся с прежним названием.
	y4, err := svc.CreateAcademicYear(ctx, "2029/2030", 2029, time.Date(2029, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2030, 6, 30, 0, 0, 0, 0, time.UTC), false)
	if err != nil {
		t.Fatalf("create y4: %v", err)
	}
	selRes, err := svc.RolloverAcademicYearWithOptions(ctx, y4.ID, structure.RolloverOptions{
		MaxCourse:      5,
		GroupIDs:       []uuid.UUID{gFirst.ID},
		HasGroupFilter: true,
	})
	if err != nil {
		t.Fatalf("RolloverAcademicYearWithOptions selective: %v", err)
	}
	if selRes.GroupsPromoted != 1 || selRes.GroupsGraduated != 0 {
		t.Fatalf("expected selective promoted=1 graduated=0, got %+v", selRes)
	}
	allGroups, err := svc.ListStudyGroups(ctx, &fac.ID, 50)
	if err != nil {
		t.Fatalf("ListStudyGroups: %v", err)
	}
	foundUnchanged := false
	for _, g := range allGroups {
		if g.Name == "YK-301" {
			foundUnchanged = true
		}
	}
	if !foundUnchanged {
		t.Fatalf("expected unselected group YK-301 to keep its name, got %+v", allGroups)
	}

	// 3-уровневый срок обучения (вуз -> факультет -> группа) и гибкий rollover по сроку каждой группы + ActionOverrides.
	durFac4 := 4
	durGrp6 := 6
	facDur, err := svc.CreateFacultyWithOptions(ctx, "DUR4", "4-year Fac", nil, &durFac4)
	if err != nil {
		t.Fatalf("CreateFacultyWithOptions: %v", err)
	}
	if facDur.DefaultDurationYears == nil || *facDur.DefaultDurationYears != 4 {
		t.Fatalf("expected faculty default duration 4, got %+v", facDur.DefaultDurationYears)
	}
	gInherited, err := svc.CreateStudyGroupWithOptions(ctx, structure.CreateStudyGroupOptions{
		FacultyID:     facDur.ID,
		Name:          "D-401",
		AdmissionYear: 2026,
		Shift:         "morning",
	})
	if err != nil {
		t.Fatalf("create inherited duration group: %v", err)
	}
	if gInherited.EffectiveDurationYears != 4 || gInherited.DurationYears != nil {
		t.Fatalf("expected inherited duration 4 (nil override), got eff=%d own=%v", gInherited.EffectiveDurationYears, gInherited.DurationYears)
	}

	gExtended, err := svc.CreateStudyGroupWithOptions(ctx, structure.CreateStudyGroupOptions{
		FacultyID:     facDur.ID,
		Name:          "D-402",
		AdmissionYear: 2026,
		DurationYears: &durGrp6,
		Shift:         "morning",
	})
	if err != nil {
		t.Fatalf("create extended duration group: %v", err)
	}
	if gExtended.EffectiveDurationYears != 6 || gExtended.DurationYears == nil || *gExtended.DurationYears != 6 {
		t.Fatalf("expected extended duration 6, got eff=%d own=%v", gExtended.EffectiveDurationYears, gExtended.DurationYears)
	}

	// Меняем год поступления (курс) через UpdateStudyGroupWithOptions.
	updAdmYear := 2025
	updatedExtended, err := svc.UpdateStudyGroupWithOptions(ctx, gExtended.ID, structure.UpdateStudyGroupOptions{
		AdmissionYear: &updAdmYear,
	})
	if err != nil {
		t.Fatalf("UpdateStudyGroupWithOptions admission year: %v", err)
	}
	if updatedExtended.AdmissionYear != 2025 || updatedExtended.EffectiveDurationYears != 6 {
		t.Fatalf("unexpected updatedExtended: %+v", updatedExtended)
	}

	// В 2030/2031: gInherited (2026 -> 5 курс > 4) выпускается, gExtended (2025 -> 6 курс <= 6) переводится.
	y5, err := svc.CreateAcademicYear(ctx, "2030/2031", 2030, time.Date(2030, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2031, 6, 30, 0, 0, 0, 0, time.UTC), false)
	if err != nil {
		t.Fatalf("create y5: %v", err)
	}
	flexPrev, err := svc.PreviewRolloverAcademicYear(ctx, y5.ID, 0)
	if err != nil {
		t.Fatalf("PreviewRolloverAcademicYear flex: %v", err)
	}
	var prevInh, prevExt *structure.RolloverPreviewItem
	for i := range flexPrev.Items {
		if flexPrev.Items[i].GroupID == gInherited.ID {
			prevInh = &flexPrev.Items[i]
		}
		if flexPrev.Items[i].GroupID == gExtended.ID {
			prevExt = &flexPrev.Items[i]
		}
	}
	if prevInh == nil || prevInh.Action != "graduate" || prevInh.DurationYears != 4 {
		t.Fatalf("expected gInherited preview action=graduate duration=4, got %+v", prevInh)
	}
	if prevExt == nil || prevExt.Action != "promote" || prevExt.DurationYears != 6 {
		t.Fatalf("expected gExtended preview action=promote duration=6, got %+v", prevExt)
	}

	flexRes, err := svc.RolloverAcademicYearWithOptions(ctx, y5.ID, structure.RolloverOptions{
		MaxCourse:      0,
		GroupIDs:       []uuid.UUID{gInherited.ID, gExtended.ID},
		HasGroupFilter: true,
		ActionOverrides: map[uuid.UUID]string{
			gExtended.ID: "graduate",
		},
	})
	if err != nil {
		t.Fatalf("RolloverAcademicYearWithOptions flex: %v", err)
	}
	if flexRes.GroupsGraduated != 2 || flexRes.GroupsPromoted != 0 {
		t.Fatalf("expected flex graduated=2 promoted=0, got %+v", flexRes)
	}

	// Фильтрация учебных групп (status, query) и факультетов (is_active) + полный список для импорта.
	activeStatus := "active"
	activeFiltered, _, err := svc.ListStudyGroupsFiltered(ctx, structure.StudyGroupFilter{
		FacultyID: &facDur.ID,
		Status:    &activeStatus,
		Query:     "D-40",
		Limit:     10,
	})
	if err != nil || len(activeFiltered) != 0 {
		t.Fatalf("expected 0 active groups after graduating D-401/D-402, got len=%d err=%v", len(activeFiltered), err)
	}
	allScoped, err := svc.ListAllStudyGroupsScoped(ctx, &facDur.ID, nil)
	if err != nil || len(allScoped) != 2 {
		t.Fatalf("expected 2 groups in ListAllStudyGroupsScoped, got len=%d err=%v", len(allScoped), err)
	}
	activeTrue := true
	activeFacs, err := svc.ListFacultiesFiltered(ctx, &activeTrue)
	if err != nil || len(activeFacs) == 0 {
		t.Fatalf("ListFacultiesFiltered(true): got len=%d err=%v", len(activeFacs), err)
	}
}
