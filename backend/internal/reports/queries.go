package reports

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ReportType struct {
	ID            uuid.UUID
	Code          string
	Name          string
	ByShift       bool
	DormitoryOnly bool
	RequiresTitle bool
	ExpectedDaily bool
	DueTime       *string
	IsActive      bool
}

type Summary struct {
	ID             uuid.UUID
	ReportTypeID   uuid.UUID
	ReportTypeName string
	GroupID        uuid.UUID
	GroupName      string
	FacultyID      uuid.UUID
	ReportDate     time.Time
	Shift          string
	Title          *string
	AuthorID       uuid.UUID
	AuthorName     string
	Status         string
	ReturnComment  *string
	TotalCount     int
	PresentCount   int
	AbsentCount    int
	UnmarkedCount  int
	SubmittedAt    *time.Time
	ApprovedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Item struct {
	ID               uuid.UUID
	StudentID        uuid.UUID
	StudentName      string
	IsGroupLeader    bool
	State            string
	ReasonID         *uuid.UUID
	ReasonName       *string
	Comment          *string
	DocumentProvided bool
}

type HistoryEntry struct {
	ID        uuid.UUID
	ActorID   uuid.UUID
	ActorName string
	Action    string
	Comment   *string
	CreatedAt time.Time
}

type Detail struct {
	Report  Summary
	Items   []Item
	History []HistoryEntry
}

func (s *Service) ListTypes(ctx context.Context) ([]ReportType, error) {
	const q = `
		SELECT id, code, name, by_shift, dormitory_only, requires_title, expected_daily, due_time, is_active
		FROM report_types
		WHERE is_active = true
		ORDER BY name
	`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("список типов отчётов: %w", err)
	}
	defer rows.Close()

	var items []ReportType
	for rows.Next() {
		var rt ReportType
		if err := rows.Scan(&rt.ID, &rt.Code, &rt.Name, &rt.ByShift, &rt.DormitoryOnly, &rt.RequiresTitle, &rt.ExpectedDaily, &rt.DueTime, &rt.IsActive); err != nil {
			return nil, fmt.Errorf("чтение типа отчёта: %w", err)
		}
		items = append(items, rt)
	}
	return items, rows.Err()
}

func (s *Service) List(ctx context.Context, status *string, limit int) ([]Summary, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	const q = `
		SELECT
			r.id, r.report_type_id, rt.name, r.group_id, sg.name, r.faculty_id,
			r.report_date, r.shift, NULLIF(r.title, ''), r.author_id, u.full_name,
			r.status, r.return_comment,
			COUNT(ri.id)::int AS total_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'present')::int AS present_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent')::int AS absent_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'unmarked')::int AS unmarked_count,
			r.submitted_at, r.approved_at, r.created_at, r.updated_at
		FROM reports r
		JOIN report_types rt ON rt.id = r.report_type_id
		JOIN study_groups sg ON sg.id = r.group_id
		JOIN users u ON u.id = r.author_id
		LEFT JOIN report_items ri ON ri.report_id = r.id
		WHERE ($1::text IS NULL OR r.status = $1)
		GROUP BY r.id, rt.name, sg.name, u.full_name
		ORDER BY r.report_date DESC, r.created_at DESC
		LIMIT $2
	`
	rows, err := s.pool.Query(ctx, q, status, limit)
	if err != nil {
		return nil, fmt.Errorf("список отчётов: %w", err)
	}
	defer rows.Close()

	var items []Summary
	for rows.Next() {
		var sm Summary
		if err := rows.Scan(
			&sm.ID, &sm.ReportTypeID, &sm.ReportTypeName, &sm.GroupID, &sm.GroupName, &sm.FacultyID,
			&sm.ReportDate, &sm.Shift, &sm.Title, &sm.AuthorID, &sm.AuthorName,
			&sm.Status, &sm.ReturnComment,
			&sm.TotalCount, &sm.PresentCount, &sm.AbsentCount, &sm.UnmarkedCount,
			&sm.SubmittedAt, &sm.ApprovedAt, &sm.CreatedAt, &sm.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("чтение строки отчёта: %w", err)
		}
		items = append(items, sm)
	}
	return items, rows.Err()
}

func (s *Service) GetDetail(ctx context.Context, reportID uuid.UUID) (Detail, error) {
	const summaryQ = `
		SELECT
			r.id, r.report_type_id, rt.name, r.group_id, sg.name, r.faculty_id,
			r.report_date, r.shift, NULLIF(r.title, ''), r.author_id, u.full_name,
			r.status, r.return_comment,
			COUNT(ri.id)::int AS total_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'present')::int AS present_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent')::int AS absent_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'unmarked')::int AS unmarked_count,
			r.submitted_at, r.approved_at, r.created_at, r.updated_at
		FROM reports r
		JOIN report_types rt ON rt.id = r.report_type_id
		JOIN study_groups sg ON sg.id = r.group_id
		JOIN users u ON u.id = r.author_id
		LEFT JOIN report_items ri ON ri.report_id = r.id
		WHERE r.id = $1
		GROUP BY r.id, rt.name, sg.name, u.full_name
	`
	var d Detail
	err := s.pool.QueryRow(ctx, summaryQ, reportID).Scan(
		&d.Report.ID, &d.Report.ReportTypeID, &d.Report.ReportTypeName, &d.Report.GroupID, &d.Report.GroupName, &d.Report.FacultyID,
		&d.Report.ReportDate, &d.Report.Shift, &d.Report.Title, &d.Report.AuthorID, &d.Report.AuthorName,
		&d.Report.Status, &d.Report.ReturnComment,
		&d.Report.TotalCount, &d.Report.PresentCount, &d.Report.AbsentCount, &d.Report.UnmarkedCount,
		&d.Report.SubmittedAt, &d.Report.ApprovedAt, &d.Report.CreatedAt, &d.Report.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("чтение отчёта: %w", err)
	}

	const itemsQ = `
		SELECT ri.id, ri.student_id, st.full_name, st.is_group_leader, ri.state, ri.reason_id, ar.name, ri.comment, ri.document_provided
		FROM report_items ri
		JOIN students st ON st.id = ri.student_id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE ri.report_id = $1
		ORDER BY st.full_name
	`
	itemRows, err := s.pool.Query(ctx, itemsQ, reportID)
	if err != nil {
		return Detail{}, fmt.Errorf("чтение строк отчёта: %w", err)
	}
	defer itemRows.Close()
	for itemRows.Next() {
		var it Item
		if err := itemRows.Scan(&it.ID, &it.StudentID, &it.StudentName, &it.IsGroupLeader, &it.State, &it.ReasonID, &it.ReasonName, &it.Comment, &it.DocumentProvided); err != nil {
			return Detail{}, fmt.Errorf("чтение строки посещаемости: %w", err)
		}
		d.Items = append(d.Items, it)
	}
	if err := itemRows.Err(); err != nil {
		return Detail{}, err
	}

	const histQ = `
		SELECT h.id, h.actor_id, u.full_name, h.action, h.comment, h.created_at
		FROM report_history h
		JOIN users u ON u.id = h.actor_id
		WHERE h.report_id = $1
		ORDER BY h.created_at DESC
	`
	histRows, err := s.pool.Query(ctx, histQ, reportID)
	if err != nil {
		return Detail{}, fmt.Errorf("чтение истории отчёта: %w", err)
	}
	defer histRows.Close()
	for histRows.Next() {
		var h HistoryEntry
		if err := histRows.Scan(&h.ID, &h.ActorID, &h.ActorName, &h.Action, &h.Comment, &h.CreatedAt); err != nil {
			return Detail{}, fmt.Errorf("чтение записи истории: %w", err)
		}
		d.History = append(d.History, h)
	}
	return d, histRows.Err()
}
