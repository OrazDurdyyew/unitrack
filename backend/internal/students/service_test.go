package students_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
)

func TestStudents_CRUDAtomicTransferAndScope(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := students.NewService(pool)

	var facID, g1, g2 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ECON', 'Economics') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-101', 2026, 'morning') RETURNING id`, facID).Scan(&g1); err != nil {
		t.Fatalf("insert g1: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-102', 2026, 'morning') RETURNING id`, facID).Scan(&g2); err != nil {
		t.Fatalf("insert g2: %v", err)
	}

	st1, err := svc.Create(ctx, students.CreateInput{
		FullName:          "Amanow Aman",
		StudentCardNumber: "ST-1",
		GroupID:           g1,
		Phone:             new("+99361000001"),
	})
	if err != nil {
		t.Fatalf("Create st1: %v", err)
	}
	st2, err := svc.Create(ctx, students.CreateInput{
		FullName:          "Berdiýew Berdi",
		StudentCardNumber: "ST-2",
		GroupID:           g2,
	})
	if err != nil {
		t.Fatalf("Create st2: %v", err)
	}

	// Конфликт при Update (занятый номер студенческого) должен откатить перевод в одной транзакции.
	dupCard := st2.StudentCardNumber
	if _, err := svc.Update(ctx, st1.ID, students.UpdateInput{
		GroupID:           &g2,
		StudentCardNumber: &dupCard,
	}); !errors.Is(err, students.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	afterFail, err := svc.Get(ctx, st1.ID)
	if err != nil {
		t.Fatalf("Get after failed update: %v", err)
	}
	if afterFail.GroupID != g1 {
		t.Fatalf("expected rollback to g1, got group %s", afterFail.GroupID)
	}

	// Успешный атомарный перевод вместе с изменением ФИО.
	updated, err := svc.Update(ctx, st1.ID, students.UpdateInput{
		FullName: new("Amanow Aman II"),
		GroupID:  &g2,
	})
	if err != nil {
		t.Fatalf("Update transfer: %v", err)
	}
	if updated.GroupID != g2 || updated.FullName != "Amanow Aman II" {
		t.Fatalf("unexpected updated student: %+v", updated)
	}
	hist, err := svc.ListGroupHistory(ctx, st1.ID)
	if err != nil || len(hist) != 2 {
		t.Fatalf("expected 2 history rows, got len=%d err=%v", len(hist), err)
	}

	scoped, err := svc.ListByScope(ctx, nil, []uuid.UUID{g1}, true, 50)
	if err != nil {
		t.Fatalf("ListByScope: %v", err)
	}
	if len(scoped) != 0 {
		t.Fatalf("expected 0 students left in g1, got %d", len(scoped))
	}
}

func TestService_ListFilteredPaginationAndFilters(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := students.NewService(pool)

	var facA, facB, gA, gB, dormID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('FA', 'Fac A') RETURNING id`).Scan(&facA); err != nil {
		t.Fatalf("insert facA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('FB', 'Fac B') RETURNING id`).Scan(&facB); err != nil {
		t.Fatalf("insert facB: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'A-1', 2026, 'morning') RETURNING id`, facA).Scan(&gA); err != nil {
		t.Fatalf("insert gA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'B-1', 2026, 'morning') RETURNING id`, facB).Scan(&gB); err != nil {
		t.Fatalf("insert gB: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO dormitories (name) VALUES ('Общежитие №1') RETURNING id`).Scan(&dormID); err != nil {
		t.Fatalf("insert dorm: %v", err)
	}

	room := "101"
	for _, tc := range []struct {
		name string
		card string
		grp  uuid.UUID
		dorm *uuid.UUID
		rm   *string
	}{
		{"Атаев Берди", "PA-1", gA, &dormID, &room},
		{"Байрамов Довран", "PA-2", gA, nil, nil},
		{"Векилов Кемал", "PA-3", gA, &dormID, &room},
		{"Гелдиев Сердар", "PB-1", gB, nil, nil},
	} {
		if _, err := svc.Create(ctx, students.CreateInput{
			FullName:          tc.name,
			StudentCardNumber: tc.card,
			GroupID:           tc.grp,
			DormitoryID:       tc.dorm,
			DormitoryRoom:     tc.rm,
		}); err != nil {
			t.Fatalf("create %s: %v", tc.card, err)
		}
	}

	page1, hasMore1, err := svc.ListFiltered(ctx, students.ListFilter{FacultyID: &facA, Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1) != 2 || !hasMore1 {
		t.Fatalf("expected 2 items & hasMore=true on page1, got len=%d hasMore=%v", len(page1), hasMore1)
	}
	page2, hasMore2, err := svc.ListFiltered(ctx, students.ListFilter{FacultyID: &facA, Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page2) != 1 || hasMore2 {
		t.Fatalf("expected 1 item & hasMore=false on page2, got len=%d hasMore=%v", len(page2), hasMore2)
	}

	inDorm := true
	dormList, _, err := svc.ListFiltered(ctx, students.ListFilter{FacultyID: &facA, LivesInDormitory: &inDorm, Limit: 50})
	if err != nil || len(dormList) != 2 {
		t.Fatalf("expected 2 dorm students in facA, got len=%d err=%v", len(dormList), err)
	}

	q := "Байрамов"
	qList, _, err := svc.ListFiltered(ctx, students.ListFilter{Query: &q, Limit: 50})
	if err != nil || len(qList) != 1 || qList[0].StudentCardNumber != "PA-2" {
		t.Fatalf("expected PA-2 on query filter, got %+v err=%v", qList, err)
	}
}

func TestService_UpdateDormitorySetChangeAndClear(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := students.NewService(pool)

	var facID, grpID, dormID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('DF', 'Dorm Fac') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert fac: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'D-101', 2026, 'morning') RETURNING id`, facID).Scan(&grpID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO dormitories (name) VALUES ('Общежитие №2') RETURNING id`).Scan(&dormID); err != nil {
		t.Fatalf("insert dorm: %v", err)
	}

	st, err := svc.Create(ctx, students.CreateInput{
		FullName:          "Дурдыев Аман",
		StudentCardNumber: "DC-1",
		GroupID:           grpID,
		CustomFields:      map[string]any{"scholarship": "повышенная"},
	})
	if err != nil {
		t.Fatalf("create student: %v", err)
	}
	if st.CustomFields["scholarship"] != "повышенная" {
		t.Fatalf("expected custom_fields scholarship on create, got %+v", st.CustomFields)
	}

	room1 := "204"
	updated, err := svc.Update(ctx, st.ID, students.UpdateInput{
		DormitoryID:     &dormID,
		DormitoryRoom:   &room1,
		CustomFields:    map[string]any{"scholarship": "обычная", "hostel_floor": float64(2)},
		HasCustomFields: true,
	})
	if err != nil {
		t.Fatalf("assign dormitory: %v", err)
	}
	if updated.DormitoryID == nil || *updated.DormitoryID != dormID || updated.DormitoryRoom == nil || *updated.DormitoryRoom != "204" {
		t.Fatalf("expected dorm %s room 204, got %+v", dormID, updated)
	}
	if updated.CustomFields["scholarship"] != "обычная" || updated.CustomFields["hostel_floor"] != float64(2) {
		t.Fatalf("expected updated custom_fields, got %+v", updated.CustomFields)
	}

	cleared, err := svc.Update(ctx, st.ID, students.UpdateInput{
		ClearDormitory: true,
	})
	if err != nil {
		t.Fatalf("clear dormitory: %v", err)
	}
	if cleared.DormitoryID != nil || cleared.DormitoryRoom != nil {
		t.Fatalf("expected nil dormitory and room after clear, got %+v", cleared)
	}
}
