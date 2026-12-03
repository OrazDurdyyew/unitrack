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

	today := time.Now().UTC().Truncate(24 * time.Hour)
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

	today := time.Now().UTC().Truncate(24 * time.Hour)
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
