package reports_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
)

func TestReports_UpdateItemsRecordsFieldLevelDiffAndHistory(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := reports.NewService(pool)

	var facID, groupID, authorID, stuID, rtID, reasonID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ECON', 'Economics') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-101', 2026, 'morning') RETURNING id`, facID).Scan(&groupID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vdean1', 'Vice Dean', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&authorID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Amanow Aman', 'ST-10', $1) RETURNING id`, groupID).Scan(&stuID); err != nil {
		t.Fatalf("insert student: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select report type: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM absence_reasons WHERE code = 'illness_documented'`).Scan(&reasonID); err != nil {
		t.Fatalf("select illness reason: %v", err)
	}

	today := recentWorkday()
	repID, err := svc.Create(ctx, reports.CreateInput{
		ReportTypeID: rtID,
		GroupID:      groupID,
		ReportDate:   today,
		AuthorID:     authorID,
	})
	if err != nil {
		t.Fatalf("Create report: %v", err)
	}

	comment := "ОРВИ"
	diffs, err := svc.UpdateItems(ctx, repID, authorID, platformauth.RoleViceDean, []reports.ItemPatch{
		{
			StudentID:        stuID,
			State:            reports.StateAbsent,
			ReasonID:         &reasonID,
			Comment:          &comment,
			DocumentProvided: true,
		},
	})
	if err != nil {
		t.Fatalf("UpdateItems: %v", err)
	}
	if len(diffs) != 4 {
		t.Fatalf("expected 4 field diffs (state, reason, comment, document_provided), got %d: %+v", len(diffs), diffs)
	}

	detail, err := svc.GetDetail(ctx, repID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if len(detail.History) == 0 || len(detail.History[0].Diff) != 4 {
		t.Fatalf("expected latest history entry to expose 4 diff items, got %+v", detail.History)
	}
	byField := map[string]reports.HistoryDiffItem{}
	for _, d := range detail.History[0].Diff {
		byField[d.Field] = d
	}
	if d := byField["state"]; d.OldValue == nil || *d.OldValue != "present" || d.NewValue == nil || *d.NewValue != "absent" {
		t.Fatalf("unexpected state diff: %+v", d)
	}
	if d := byField["document_provided"]; d.OldValue == nil || *d.OldValue != "false" || d.NewValue == nil || *d.NewValue != "true" {
		t.Fatalf("unexpected document_provided diff: %+v", d)
	}
}

func TestReports_ValidateReasonAndOtherComment(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := reports.NewService(pool)

	var facID, groupID, authorID, stuID, rtID, otherID, inactiveID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ECON', 'Economics') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-101', 2026, 'morning') RETURNING id`, facID).Scan(&groupID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vdean1', 'Vice Dean', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&authorID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Amanow Aman', 'ST-11', $1) RETURNING id`, groupID).Scan(&stuID); err != nil {
		t.Fatalf("insert student: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select report type: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM absence_reasons WHERE code = 'other'`).Scan(&otherID); err != nil {
		t.Fatalf("select other reason: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO absence_reasons (code, name, is_active) VALUES ('disabled_test', 'Disabled', false) RETURNING id`).Scan(&inactiveID); err != nil {
		t.Fatalf("insert inactive reason: %v", err)
	}

	today := recentWorkday()
	repID, err := svc.Create(ctx, reports.CreateInput{
		ReportTypeID: rtID,
		GroupID:      groupID,
		ReportDate:   today,
		AuthorID:     authorID,
	})
	if err != nil {
		t.Fatalf("Create report: %v", err)
	}

	// Отсутствует без причины -> ErrValidation.
	if _, err := svc.UpdateItems(ctx, repID, authorID, platformauth.RoleViceDean, []reports.ItemPatch{
		{StudentID: stuID, State: reports.StateAbsent},
	}); !errors.Is(err, reports.ErrValidation) {
		t.Fatalf("absent without reason err = %v, want ErrValidation", err)
	}

	// Неактивная причина -> ErrValidation.
	if _, err := svc.UpdateItems(ctx, repID, authorID, platformauth.RoleViceDean, []reports.ItemPatch{
		{StudentID: stuID, State: reports.StateAbsent, ReasonID: &inactiveID},
	}); !errors.Is(err, reports.ErrValidation) {
		t.Fatalf("inactive reason err = %v, want ErrValidation", err)
	}

	// «Другое» без комментария или только пробелы -> ErrValidation.
	spaces := "   "
	if _, err := svc.UpdateItems(ctx, repID, authorID, platformauth.RoleViceDean, []reports.ItemPatch{
		{StudentID: stuID, State: reports.StateAbsent, ReasonID: &otherID, Comment: &spaces},
	}); !errors.Is(err, reports.ErrValidation) {
		t.Fatalf("other with whitespace comment err = %v, want ErrValidation", err)
	}

	// «Другое» с нормальным комментарием -> успех.
	validComment := "Семейный выезд"
	if _, err := svc.UpdateItems(ctx, repID, authorID, platformauth.RoleViceDean, []reports.ItemPatch{
		{StudentID: stuID, State: reports.StateAbsent, ReasonID: &otherID, Comment: &validComment},
	}); err != nil {
		t.Fatalf("other with valid comment: %v", err)
	}

	// Возврат в present очищает reason/comment/document.
	if _, err := svc.UpdateItems(ctx, repID, authorID, platformauth.RoleViceDean, []reports.ItemPatch{
		{StudentID: stuID, State: reports.StatePresent, ReasonID: &otherID, Comment: &validComment, DocumentProvided: true},
	}); err != nil {
		t.Fatalf("present reset: %v", err)
	}
	detail, err := svc.GetDetail(ctx, repID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.Items[0].ReasonID != nil || detail.Items[0].Comment != nil || detail.Items[0].DocumentProvided {
		t.Fatalf("expected present to clear absence metadata, got %+v", detail.Items[0])
	}
}

func TestReports_SyncUnmarkedAuthorOnlyDuplicate409AndSettings(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := reports.NewService(pool)

	var facID, groupID, viceID, otherViceID, deanID, rectorID, stu1, stu2, rtLineup, rtEvent uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ECON', 'Economics') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-101', 2026, 'morning') RETURNING id`, facID).Scan(&groupID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	mustUser := func(username, role string, fid *uuid.UUID) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ($1, $1, 'h', $2, $3) RETURNING id`, username, role, fid).Scan(&id); err != nil {
			t.Fatalf("insert user %s: %v", username, err)
		}
		return id
	}
	viceID = mustUser("vdean_author", "vice_dean", &facID)
	otherViceID = mustUser("vdean_other", "vice_dean", &facID)
	deanID = mustUser("dean_1", "dean", &facID)
	rectorID = mustUser("rector_1", "rector", nil)

	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Студент 1', 'S-1', $1) RETURNING id`, groupID).Scan(&stu1); err != nil {
		t.Fatalf("insert stu1: %v", err)
	}
	// Студент в академотпуске не попадает в снимок (ADR 0010).
	if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id, status) VALUES ('Студент Академ', 'S-AC', $1, 'academic_leave')`, groupID); err != nil {
		t.Fatalf("insert academic_leave student: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtLineup); err != nil {
		t.Fatalf("select morning_lineup: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'event'`).Scan(&rtEvent); err != nil {
		t.Fatalf("select event: %v", err)
	}

	todayAsh := recentWorkday()

	// Мероприятие без title -> ErrValidation.
	if _, err := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtEvent, GroupID: groupID, ReportDate: todayAsh, AuthorID: viceID}); !errors.Is(err, reports.ErrValidation) {
		t.Fatalf("event without title err = %v, want ErrValidation", err)
	}

	// Настройка max_backdate_days = 2 в institution_settings.
	if _, err := pool.Exec(ctx, `UPDATE institution_settings SET max_backdate_days = 2 WHERE id = 1`); err != nil {
		t.Fatalf("update max_backdate_days: %v", err)
	}
	if _, err := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtLineup, GroupID: groupID, ReportDate: todayAsh.AddDate(0, 0, -3), AuthorID: viceID}); !errors.Is(err, reports.ErrInvalidDate) {
		t.Fatalf("3 days ago with max_backdate_days=2 err = %v, want ErrInvalidDate", err)
	}

	repID, err := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtLineup, GroupID: groupID, ReportDate: todayAsh, AuthorID: viceID})
	if err != nil {
		t.Fatalf("Create report: %v", err)
	}

	// Повторное создание -> AlreadyExistsError с ExistingID == repID (ADR 0011).
	_, dupErr := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtLineup, GroupID: groupID, ReportDate: todayAsh, AuthorID: viceID})
	var already *reports.AlreadyExistsError
	if !errors.As(dupErr, &already) || already.ExistingID != repID {
		t.Fatalf("expected AlreadyExistsError with %s, got %v", repID, dupErr)
	}

	// Чужой автор не может править черновик (ADR 0011).
	if _, err := svc.UpdateItems(ctx, repID, otherViceID, platformauth.RoleViceDean, []reports.ItemPatch{
		{StudentID: stu1, State: reports.StatePresent},
	}); !errors.Is(err, reports.ErrForbidden) {
		t.Fatalf("other vice_dean edit draft err = %v, want ErrForbidden", err)
	}

	// Новый студент добавлен в группу ПОСЛЕ создания черновика -> GetDetail дописывает его как unmarked (ADR 0010).
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Студент Новый', 'S-2', $1) RETURNING id`, groupID).Scan(&stu2); err != nil {
		t.Fatalf("insert stu2: %v", err)
	}
	detail, err := svc.GetDetail(ctx, repID)
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if detail.Report.TotalCount != 2 || detail.Report.UnmarkedCount != 1 {
		t.Fatalf("expected total=2 unmarked=1 after SyncUnmarked, got total=%d unmarked=%d", detail.Report.TotalCount, detail.Report.UnmarkedCount)
	}

	// Отправка при наличии unmarked блокируется (ErrHasUnmarked).
	if _, err := svc.Submit(ctx, repID, viceID, platformauth.RoleViceDean); !errors.Is(err, reports.ErrHasUnmarked) {
		t.Fatalf("submit with unmarked err = %v, want ErrHasUnmarked", err)
	}

	// После отметки нового студента отчёт проходит всю цепочку: draft -> at_dean -> at_rectorate -> approved.
	if _, err := svc.UpdateItems(ctx, repID, viceID, platformauth.RoleViceDean, []reports.ItemPatch{
		{StudentID: stu2, State: reports.StatePresent},
	}); err != nil {
		t.Fatalf("mark stu2 present: %v", err)
	}
	if st, err := svc.Submit(ctx, repID, viceID, platformauth.RoleViceDean); err != nil || st != reports.StatusAtDean {
		t.Fatalf("submit = %q err=%v", st, err)
	}
	if st, err := svc.Approve(ctx, repID, deanID, platformauth.RoleDean); err != nil || st != reports.StatusAtRectorate {
		t.Fatalf("dean approve = %q err=%v", st, err)
	}
	if st, err := svc.Approve(ctx, repID, rectorID, platformauth.RoleRector); err != nil || st != reports.StatusApproved {
		t.Fatalf("rector approve = %q err=%v", st, err)
	}
}

func TestService_ListFilteredPaginationAndDates(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := reports.NewService(pool)

	var facID, g1, g2, authorID, rtLineup, rtEvent uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ITF', 'IT') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert fac: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'IT-1', 2026, 'morning') RETURNING id`, facID).Scan(&g1); err != nil {
		t.Fatalf("insert g1: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'IT-2', 2026, 'morning') RETURNING id`, facID).Scan(&g2); err != nil {
		t.Fatalf("insert g2: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vdean_pg', 'Vice Dean', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&authorID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	for _, g := range []uuid.UUID{g1, g2} {
		if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ($1, $2, $3)`, "Студент "+g.String()[:4], "CARD-"+g.String()[:6], g); err != nil {
			t.Fatalf("insert student: %v", err)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtLineup); err != nil {
		t.Fatalf("select morning_lineup: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'event'`).Scan(&rtEvent); err != nil {
		t.Fatalf("select event: %v", err)
	}

	today := recentWorkday()
	yesterday := previousWorkday(today)

	if _, err := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtLineup, GroupID: g1, ReportDate: today, AuthorID: authorID}); err != nil {
		t.Fatalf("create rep1: %v", err)
	}
	if _, err := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtLineup, GroupID: g2, ReportDate: yesterday, AuthorID: authorID}); err != nil {
		t.Fatalf("create rep2: %v", err)
	}
	if _, err := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtEvent, GroupID: g1, ReportDate: today, Title: "Семинар", AuthorID: authorID}); err != nil {
		t.Fatalf("create rep3: %v", err)
	}

	p1, more1, err := svc.ListFiltered(ctx, reports.ListFilter{FacultyID: &facID, Limit: 2, Offset: 0})
	if err != nil || len(p1) != 2 || !more1 {
		t.Fatalf("expected 2 items & hasMore=true, got len=%d more=%v err=%v", len(p1), more1, err)
	}
	p2, more2, err := svc.ListFiltered(ctx, reports.ListFilter{FacultyID: &facID, Limit: 2, Offset: 2})
	if err != nil || len(p2) != 1 || more2 {
		t.Fatalf("expected 1 item & hasMore=false, got len=%d more=%v err=%v", len(p2), more2, err)
	}

	byDate, _, err := svc.ListFiltered(ctx, reports.ListFilter{DateFrom: &yesterday, DateTo: &yesterday, Limit: 50})
	if err != nil || len(byDate) != 1 || byDate[0].GroupID != g2 {
		t.Fatalf("expected 1 report for yesterday g2, got %+v err=%v", byDate, err)
	}

	byTypeAndGroup, _, err := svc.ListFiltered(ctx, reports.ListFilter{GroupID: &g1, ReportTypeID: &rtEvent, Limit: 50})
	if err != nil || len(byTypeAndGroup) != 1 || byTypeAndGroup[0].ReportTypeID != rtEvent {
		t.Fatalf("expected 1 event report for g1, got %+v err=%v", byTypeAndGroup, err)
	}
}

func recentWorkday() time.Time {
	ashTZ := time.FixedZone("Asia/Ashgabat", 5*3600)
	nowAsh := time.Now().In(ashTZ)
	d := time.Date(nowAsh.Year(), nowAsh.Month(), nowAsh.Day(), 0, 0, 0, 0, time.UTC)
	if d.Weekday() == time.Sunday {
		return d.AddDate(0, 0, -1)
	}
	return d
}

func previousWorkday(d time.Time) time.Time {
	prev := d.AddDate(0, 0, -1)
	if prev.Weekday() == time.Sunday {
		return prev.AddDate(0, 0, -1)
	}
	return prev
}

func TestReports_EnforcesInstitutionAndReportTypeRules(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := reports.NewService(pool)

	var facA, facB, grpA, authorID, rtEvent, rtFacB, rtWeekday, rtMulti uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('RA', 'Fac A') RETURNING id`).Scan(&facA); err != nil {
		t.Fatalf("insert facA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('RB', 'Fac B') RETURNING id`).Scan(&facB); err != nil {
		t.Fatalf("insert facB: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'RA-101', 2026, 'morning') RETURNING id`, facA).Scan(&grpA); err != nil {
		t.Fatalf("insert grpA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vdean_rule', 'Vice Dean Rule', 'h', 'vice_dean', $1) RETURNING id`, facA).Scan(&authorID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Rule Student', 'RS-1', $1)`, grpA); err != nil {
		t.Fatalf("insert student: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'event'`).Scan(&rtEvent); err != nil {
		t.Fatalf("select event: %v", err)
	}

	day := recentWorkday()
	otherWeekday := int16(day.Weekday()) + 1
	if day.Weekday() == time.Sunday {
		otherWeekday = 1
	} else if otherWeekday > 6 {
		otherWeekday = 1
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO report_types (code, name, faculty_id, expected_daily, weekdays)
		VALUES ('fac_b_only', 'Fac B Only', $1, true, '{1,2,3,4,5,6}')
		RETURNING id
	`, facB).Scan(&rtFacB); err != nil {
		t.Fatalf("insert rtFacB: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO report_types (code, name, expected_daily, weekdays)
		VALUES ('weekday_restricted', 'Weekday Restricted', true, $1)
		RETURNING id
	`, []int16{otherWeekday}).Scan(&rtWeekday); err != nil {
		t.Fatalf("insert rtWeekday: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO report_types (code, name, expected_daily, allow_multiple_per_day, weekdays)
		VALUES ('single_per_day', 'Single Per Day', false, false, '{1,2,3,4,5,6,7}')
		RETURNING id
	`).Scan(&rtMulti); err != nil {
		t.Fatalf("insert rtMulti: %v", err)
	}

	// 1. rt.faculty_id != group.faculty_id -> ErrValidation
	if _, err := svc.Create(ctx, reports.CreateInput{
		ReportTypeID: rtFacB, GroupID: grpA, ReportDate: day, AuthorID: authorID,
	}); !errors.Is(err, reports.ErrValidation) {
		t.Fatalf("faculty mismatch err = %v, want ErrValidation", err)
	}

	// 2. weekdays mismatch without calendar working override -> ErrValidation
	if _, err := svc.Create(ctx, reports.CreateInput{
		ReportTypeID: rtWeekday, GroupID: grpA, ReportDate: day, AuthorID: authorID,
	}); !errors.Is(err, reports.ErrValidation) {
		t.Fatalf("weekday mismatch err = %v, want ErrValidation", err)
	}
	// With academic_calendar is_working_day=true -> allowed
	if _, err := pool.Exec(ctx, `INSERT INTO academic_calendar (date, day_type, is_working_day, title) VALUES ($1, 'working', true, 'Перенос')`, day); err != nil {
		t.Fatalf("insert calendar override: %v", err)
	}
	if _, err := svc.Create(ctx, reports.CreateInput{
		ReportTypeID: rtWeekday, GroupID: grpA, ReportDate: day, AuthorID: authorID,
	}); err != nil {
		t.Fatalf("expected calendar override to allow report, got %v", err)
	}

	// 3. allow_multiple_per_day = false blocks second report even with different title
	firstID, err := svc.Create(ctx, reports.CreateInput{
		ReportTypeID: rtMulti, GroupID: grpA, ReportDate: day, Title: "One", AuthorID: authorID,
	})
	if err != nil {
		t.Fatalf("create first rtMulti: %v", err)
	}
	_, dupErr := svc.Create(ctx, reports.CreateInput{
		ReportTypeID: rtMulti, GroupID: grpA, ReportDate: day, Title: "Two", AuthorID: authorID,
	})
	var already *reports.AlreadyExistsError
	if !errors.As(dupErr, &already) || already.ExistingID != firstID {
		t.Fatalf("expected AlreadyExistsError for allow_multiple_per_day=false, got %v", dupErr)
	}

	// 4. allow_adhoc_reports = false blocks expected_daily = false reports
	if _, err := pool.Exec(ctx, `UPDATE institution_settings SET allow_adhoc_reports = false WHERE id = 1`); err != nil {
		t.Fatalf("disable adhoc: %v", err)
	}
	if _, err := svc.Create(ctx, reports.CreateInput{
		ReportTypeID: rtEvent, GroupID: grpA, ReportDate: day, Title: "Seminar", AuthorID: authorID,
	}); !errors.Is(err, reports.ErrValidation) {
		t.Fatalf("adhoc disabled err = %v, want ErrValidation", err)
	}

	// 5. Dynamic permission override in Submit: teacher granted approve_dean submits straight to at_rectorate
	platformauth.SetRolePermissionsOverride(platformauth.RoleTeacher, []string{
		platformauth.PermReportsCreate, platformauth.PermReportsSubmit, platformauth.PermReportsRead, platformauth.PermReportsApproveDean,
	})
	defer platformauth.SetRolePermissionsOverride(platformauth.RoleTeacher, nil)
	if st, err := svc.Submit(ctx, firstID, authorID, platformauth.RoleTeacher); err != nil || st != reports.StatusAtRectorate {
		t.Fatalf("expected teacher with approve_dean to submit to at_rectorate, got %q err=%v", st, err)
	}
}

func TestReports_DeleteDraftAndAdminOverride(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := reports.NewService(pool)

	var facID, grpID, authorID, otherViceID, adminID, stuID, rtID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('IT', 'IT') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'IT-1', 2026, 'morning') RETURNING id`, facID).Scan(&grpID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vd_del_1', 'VD1', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&authorID); err != nil {
		t.Fatalf("insert author: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vd_del_2', 'VD2', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&otherViceID); err != nil {
		t.Fatalf("insert other vice_dean: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role) VALUES ('adm_del', 'Admin', 'h', 'admin') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Aman Amanow', 'ST-DEL-1', $1) RETURNING id`, grpID).Scan(&stuID); err != nil {
		t.Fatalf("insert student: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select report_type: %v", err)
	}

	day := recentWorkday()
	r1, err := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtID, GroupID: grpID, ReportDate: day, AuthorID: authorID})
	if err != nil {
		t.Fatalf("create draft r1: %v", err)
	}

	// Чужой замдекана не может удалить чужой черновик.
	if err := svc.Delete(ctx, r1, otherViceID, platformauth.RoleViceDean); !errors.Is(err, reports.ErrForbidden) {
		t.Fatalf("other vice_dean delete err = %v, want ErrForbidden", err)
	}

	// Администратор может править и отправить (утвердить) чужой черновик.
	if _, err := svc.UpdateItems(ctx, r1, adminID, platformauth.RoleAdmin, []reports.ItemPatch{{StudentID: stuID, State: reports.StatePresent}}); err != nil {
		t.Fatalf("admin update foreign draft: %v", err)
	}
	if st, err := svc.Submit(ctx, r1, adminID, platformauth.RoleAdmin); err != nil || st != reports.StatusApproved {
		t.Fatalf("admin submit foreign draft = %q err=%v, want approved", st, err)
	}
	// Утверждённый отчёт удалить нельзя.
	if err := svc.Delete(ctx, r1, adminID, platformauth.RoleAdmin); !errors.Is(err, reports.ErrInvalidTransition) {
		t.Fatalf("delete approved report err = %v, want ErrInvalidTransition", err)
	}

	// Черновик другого автора администратор может удалить.
	r2, err := svc.Create(ctx, reports.CreateInput{ReportTypeID: rtID, GroupID: grpID, ReportDate: day.AddDate(0, 0, -1), AuthorID: authorID})
	if err != nil {
		t.Fatalf("create draft r2: %v", err)
	}
	if err := svc.Delete(ctx, r2, adminID, platformauth.RoleAdmin); err != nil {
		t.Fatalf("admin delete draft r2: %v", err)
	}
	if _, err := svc.GetDetail(ctx, r2); !errors.Is(err, reports.ErrNotFound) {
		t.Fatalf("GetDetail after delete err = %v, want ErrNotFound", err)
	}
}
