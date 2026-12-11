package changerequests_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/changerequests"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
)

func TestChangeRequests_LifecycleStageReevalVisibilityAndAtomicity(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := changerequests.NewService(pool)

	var facA, facB, grpA, grpB, viceA, viceOther, deanA, rector, stuA, stuB, rtID, illID, otherID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('FA', 'Fac A') RETURNING id`).Scan(&facA); err != nil {
		t.Fatalf("insert facA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('FB', 'Fac B') RETURNING id`).Scan(&facB); err != nil {
		t.Fatalf("insert facB: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'A-101', 2026, 'morning') RETURNING id`, facA).Scan(&grpA); err != nil {
		t.Fatalf("insert grpA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'B-101', 2026, 'morning') RETURNING id`, facB).Scan(&grpB); err != nil {
		t.Fatalf("insert grpB: %v", err)
	}
	mustUser := func(username, role string, fid *uuid.UUID) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ($1, $1, 'h', $2, $3) RETURNING id`, username, role, fid).Scan(&id); err != nil {
			t.Fatalf("insert user %s: %v", username, err)
		}
		return id
	}
	viceA = mustUser("viceA", "vice_dean", &facA)
	viceOther = mustUser("viceOther", "vice_dean", &facA)
	deanA = mustUser("deanA", "dean", &facA)
	rector = mustUser("rector", "rector", nil)

	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Stu A', 'CA-1', $1) RETURNING id`, grpA).Scan(&stuA); err != nil {
		t.Fatalf("insert stuA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Stu B', 'CB-1', $1) RETURNING id`, grpB).Scan(&stuB); err != nil {
		t.Fatalf("insert stuB: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select report_type: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM absence_reasons WHERE code = 'illness_documented'`).Scan(&illID); err != nil {
		t.Fatalf("select illness reason: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM absence_reasons WHERE code = 'other'`).Scan(&otherID); err != nil {
		t.Fatalf("select other reason: %v", err)
	}

	var repA, repB uuid.UUID
	today := time.Now().UTC().Format("2006-01-02")
	if err := pool.QueryRow(ctx, `INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status) VALUES ($1, $2, $3, $4, 'morning', $5, 'at_dean') RETURNING id`, rtID, grpA, facA, today, viceA).Scan(&repA); err != nil {
		t.Fatalf("insert repA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status) VALUES ($1, $2, $3, $4, 'morning', $5, 'at_dean') RETURNING id`, rtID, grpB, facB, today, viceOther).Scan(&repB); err != nil {
		t.Fatalf("insert repB: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO report_items (report_id, student_id, state) VALUES ($1, $2, 'present'), ($3, $4, 'present')`, repA, stuA, repB, stuB); err != nil {
		t.Fatalf("insert report items: %v", err)
	}

	// Валидация «Другое» и причины при подаче.
	if _, err := svc.Create(ctx, repA, viceA, "Поправка", []changerequests.ItemPatch{{StudentID: stuA, State: "absent"}}); !errors.Is(err, changerequests.ErrValidation) {
		t.Fatalf("absent without reason = %v, want ErrValidation", err)
	}
	empty := "   "
	if _, err := svc.Create(ctx, repA, viceA, "Поправка", []changerequests.ItemPatch{{StudentID: stuA, State: "absent", ReasonID: &otherID, Comment: &empty}}); !errors.Is(err, changerequests.ErrValidation) {
		t.Fatalf("other without comment = %v, want ErrValidation", err)
	}

	// Подача на стадии at_dean.
	comment := "Принесли справку"
	created, err := svc.Create(ctx, repA, viceA, "Студент болен", []changerequests.ItemPatch{
		{StudentID: stuA, State: "absent", ReasonID: &illID, Comment: &comment, DocumentProvided: true},
	})
	if err != nil {
		t.Fatalf("Create valid CR: %v", err)
	}
	if created.TargetStage != "dean" || created.FacultyID != facA {
		t.Fatalf("unexpected CreateResult: %+v", created)
	}
	if _, err := svc.Create(ctx, repB, viceOther, "Запрос факультета B", []changerequests.ItemPatch{{StudentID: stuB, State: "present"}}); err != nil {
		t.Fatalf("Create CR facB: %v", err)
	}

	// Видимость: замдекан видит только свои, декан A — свой факультет, ректорат — все, с гидратированным составом.
	viceList, err := svc.ListFiltered(ctx, changerequests.ListFilter{AuthorID: &viceA})
	if err != nil || len(viceList) != 1 || len(viceList[0].Changes) != 1 || viceList[0].Changes[0].StudentName != "Stu A" {
		t.Fatalf("unexpected viceList: %+v err=%v", viceList, err)
	}
	deanList, err := svc.ListFiltered(ctx, changerequests.ListFilter{FacultyID: &facA})
	if err != nil || len(deanList) != 1 || deanList[0].FacultyID != facA {
		t.Fatalf("unexpected deanList: %+v err=%v", deanList, err)
	}
	allList, err := svc.ListFiltered(ctx, changerequests.ListFilter{ReportID: &repA})
	if err != nil || len(allList) != 1 {
		t.Fatalf("unexpected filter by report_id: %+v err=%v", allList, err)
	}

	// Отчёт ушёл в ректорат ПОСЛЕ подачи запроса -> декан теряет право решать (ErrForbidden), ректорат решает!
	if _, err := pool.Exec(ctx, `UPDATE reports SET status = 'at_rectorate' WHERE id = $1`, repA); err != nil {
		t.Fatalf("advance report status: %v", err)
	}
	if _, err := svc.Approve(ctx, created.ID, deanA, platformauth.RoleDean); !errors.Is(err, changerequests.ErrForbidden) {
		t.Fatalf("dean approve after move to rectorate err = %v, want ErrForbidden", err)
	}
	res, err := svc.Approve(ctx, created.ID, rector, platformauth.RoleRector)
	if err != nil {
		t.Fatalf("rector approve: %v", err)
	}
	if res.AuthorID != viceA || res.ReportID != repA {
		t.Fatalf("unexpected ResolveResult: %+v", res)
	}

	// Повторное решение -> ErrAlreadyResolved.
	if _, err := svc.Reject(ctx, created.ID, rector, platformauth.RoleRector, "Поздно"); !errors.Is(err, changerequests.ErrAlreadyResolved) {
		t.Fatalf("second resolve err = %v, want ErrAlreadyResolved", err)
	}

	// Проверяем, что отчёт обновился и записался diff_json в report_history.
	var itemState string
	var docProvided bool
	if err := pool.QueryRow(ctx, `SELECT state, document_provided FROM report_items WHERE report_id = $1 AND student_id = $2`, repA, stuA).Scan(&itemState, &docProvided); err != nil {
		t.Fatalf("query updated item: %v", err)
	}
	if itemState != "absent" || !docProvided {
		t.Fatalf("item not updated atomically: state=%s doc=%v", itemState, docProvided)
	}
	var diffLen int
	if err := pool.QueryRow(ctx, `SELECT jsonb_array_length(diff_json) FROM report_history WHERE report_id = $1 AND action = 'change_request_approved'`, repA).Scan(&diffLen); err != nil || diffLen == 0 {
		t.Fatalf("expected structured diff_json in report_history, got len=%d err=%v", diffLen, err)
	}

	// Отклонение с пустым комментарием -> ErrEmptyComment; с нормальным -> rejected и отчёт без изменений.
	cr2, err := svc.Create(ctx, repA, viceA, "Отменить пропуск", []changerequests.ItemPatch{{StudentID: stuA, State: "present"}})
	if err != nil {
		t.Fatalf("Create cr2: %v", err)
	}
	if _, err := svc.Reject(ctx, cr2.ID, rector, platformauth.RoleRector, " "); !errors.Is(err, changerequests.ErrEmptyComment) {
		t.Fatalf("reject without comment err = %v, want ErrEmptyComment", err)
	}
	if _, err := svc.Reject(ctx, cr2.ID, rector, platformauth.RoleRector, "Недостаточно оснований"); err != nil {
		t.Fatalf("reject valid: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT state FROM report_items WHERE report_id = $1 AND student_id = $2`, repA, stuA).Scan(&itemState); err != nil || itemState != "absent" {
		t.Fatalf("expected item unchanged after reject, got %s err=%v", itemState, err)
	}

	// Пагинация ListFilteredPaginated.
	page1, more1, err := svc.ListFilteredPaginated(ctx, changerequests.ListFilter{AuthorID: &viceA, Limit: 1, Offset: 0})
	if err != nil || len(page1) != 1 || !more1 {
		t.Fatalf("ListFilteredPaginated page1: len=%d more=%v err=%v", len(page1), more1, err)
	}
	page2, more2, err := svc.ListFilteredPaginated(ctx, changerequests.ListFilter{AuthorID: &viceA, Limit: 1, Offset: 1})
	if err != nil || len(page2) != 1 || more2 {
		t.Fatalf("ListFilteredPaginated page2: len=%d more=%v err=%v", len(page2), more2, err)
	}
}
