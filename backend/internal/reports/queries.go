package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ReportType struct {
	ID                  uuid.UUID
	Code                string
	Name                string
	FacultyID           *uuid.UUID
	ByShift             bool
	DormitoryOnly       bool
	RequiresTitle       bool
	ExpectedDaily       bool
	DueTime             *string
	Weekdays            []int16
	SortOrder           int
	AllowMultiplePerDay bool
	IsActive            bool
}

type CreateReportTypeInput struct {
	Code                string
	Name                string
	FacultyID           *uuid.UUID
	ByShift             bool
	DormitoryOnly       bool
	RequiresTitle       bool
	ExpectedDaily       bool
	DueTime             *string
	Weekdays            []int16
	SortOrder           int
	AllowMultiplePerDay bool
}

type UpdateReportTypeInput struct {
	Name                *string
	FacultyID           **uuid.UUID
	ByShift             *bool
	DormitoryOnly       *bool
	RequiresTitle       *bool
	ExpectedDaily       *bool
	DueTime             *string
	Weekdays            []int16
	HasWeekdays         bool
	SortOrder           *int
	AllowMultiplePerDay *bool
	IsActive            *bool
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
	Diff      []HistoryDiffItem
	CreatedAt time.Time
}

type Detail struct {
	Report  Summary
	Items   []Item
	History []HistoryEntry
}

func (s *Service) ListTypes(ctx context.Context) ([]ReportType, error) {
	return s.ListTypesFiltered(ctx, nil, false)
}

func (s *Service) ListTypesFiltered(ctx context.Context, facultyID *uuid.UUID, includeInactive bool) ([]ReportType, error) {
	const q = `
		SELECT id, code, name, faculty_id, by_shift, dormitory_only, requires_title,
		       expected_daily, due_time, weekdays, sort_order, allow_multiple_per_day, is_active
		FROM report_types
		WHERE ($1::uuid IS NULL OR faculty_id IS NULL OR faculty_id = $1)
		  AND ($2 OR is_active = true)
		ORDER BY sort_order, name
	`
	rows, err := s.pool.Query(ctx, q, facultyID, includeInactive)
	if err != nil {
		return nil, fmt.Errorf("список типов отчётов: %w", err)
	}
	defer rows.Close()

	var items []ReportType
	for rows.Next() {
		var rt ReportType
		if err := rows.Scan(
			&rt.ID, &rt.Code, &rt.Name, &rt.FacultyID, &rt.ByShift, &rt.DormitoryOnly,
			&rt.RequiresTitle, &rt.ExpectedDaily, &rt.DueTime, &rt.Weekdays, &rt.SortOrder,
			&rt.AllowMultiplePerDay, &rt.IsActive,
		); err != nil {
			return nil, fmt.Errorf("чтение типа отчёта: %w", err)
		}
		if rt.Weekdays == nil {
			rt.Weekdays = []int16{1, 2, 3, 4, 5, 6}
		}
		items = append(items, rt)
	}
	return items, rows.Err()
}

func (s *Service) CreateType(ctx context.Context, in CreateReportTypeInput) (ReportType, error) {
	if len(in.Weekdays) == 0 {
		in.Weekdays = []int16{1, 2, 3, 4, 5, 6}
	}
	if in.SortOrder == 0 {
		in.SortOrder = 100
	}
	const q = `
		INSERT INTO report_types (
			code, name, faculty_id, by_shift, dormitory_only, requires_title,
			expected_daily, due_time, weekdays, sort_order, allow_multiple_per_day
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, code, name, faculty_id, by_shift, dormitory_only, requires_title,
		          expected_daily, due_time, weekdays, sort_order, allow_multiple_per_day, is_active
	`
	var rt ReportType
	err := s.pool.QueryRow(ctx, q,
		in.Code, in.Name, in.FacultyID, in.ByShift, in.DormitoryOnly, in.RequiresTitle,
		in.ExpectedDaily, in.DueTime, in.Weekdays, in.SortOrder, in.AllowMultiplePerDay,
	).Scan(
		&rt.ID, &rt.Code, &rt.Name, &rt.FacultyID, &rt.ByShift, &rt.DormitoryOnly,
		&rt.RequiresTitle, &rt.ExpectedDaily, &rt.DueTime, &rt.Weekdays, &rt.SortOrder,
		&rt.AllowMultiplePerDay, &rt.IsActive,
	)
	if err != nil {
		return ReportType{}, fmt.Errorf("создание типа отчёта: %w", err)
	}
	return rt, nil
}

func (s *Service) UpdateType(ctx context.Context, id uuid.UUID, in UpdateReportTypeInput) (ReportType, error) {
	var cur ReportType
	err := s.pool.QueryRow(ctx, `
		SELECT id, code, name, faculty_id, by_shift, dormitory_only, requires_title,
		       expected_daily, due_time, weekdays, sort_order, allow_multiple_per_day, is_active
		FROM report_types WHERE id = $1
	`, id).Scan(
		&cur.ID, &cur.Code, &cur.Name, &cur.FacultyID, &cur.ByShift, &cur.DormitoryOnly,
		&cur.RequiresTitle, &cur.ExpectedDaily, &cur.DueTime, &cur.Weekdays, &cur.SortOrder,
		&cur.AllowMultiplePerDay, &cur.IsActive,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReportType{}, ErrNotFound
	}
	if err != nil {
		return ReportType{}, fmt.Errorf("чтение типа отчёта: %w", err)
	}
	if in.Name != nil {
		cur.Name = *in.Name
	}
	if in.FacultyID != nil {
		cur.FacultyID = *in.FacultyID
	}
	if in.ByShift != nil {
		cur.ByShift = *in.ByShift
	}
	if in.DormitoryOnly != nil {
		cur.DormitoryOnly = *in.DormitoryOnly
	}
	if in.RequiresTitle != nil {
		cur.RequiresTitle = *in.RequiresTitle
	}
	if in.ExpectedDaily != nil {
		cur.ExpectedDaily = *in.ExpectedDaily
	}
	if in.DueTime != nil {
		cur.DueTime = in.DueTime
	}
	if in.HasWeekdays {
		cur.Weekdays = in.Weekdays
	}
	if in.SortOrder != nil {
		cur.SortOrder = *in.SortOrder
	}
	if in.AllowMultiplePerDay != nil {
		cur.AllowMultiplePerDay = *in.AllowMultiplePerDay
	}
	if in.IsActive != nil {
		cur.IsActive = *in.IsActive
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE report_types
		SET name = $2, faculty_id = $3, by_shift = $4, dormitory_only = $5,
		    requires_title = $6, expected_daily = $7, due_time = $8, weekdays = $9,
		    sort_order = $10, allow_multiple_per_day = $11, is_active = $12, updated_at = now()
		WHERE id = $1
	`, id, cur.Name, cur.FacultyID, cur.ByShift, cur.DormitoryOnly, cur.RequiresTitle,
		cur.ExpectedDaily, cur.DueTime, cur.Weekdays, cur.SortOrder, cur.AllowMultiplePerDay, cur.IsActive)
	if err != nil {
		return ReportType{}, fmt.Errorf("обновление типа отчёта: %w", err)
	}
	return cur, nil
}

// DeleteType окончательно удаляет тип проверки, если по нему ещё не создано ни одного отчёта.
func (s *Service) DeleteType(ctx context.Context, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции удаления типа отчёта: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dummy uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM report_types WHERE id = $1 FOR UPDATE`, id).Scan(&dummy); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("поиск типа отчёта: %w", err)
	}

	var inUse bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reports WHERE report_type_id = $1)`, id).Scan(&inUse); err != nil {
		return fmt.Errorf("проверка отчётов этого типа: %w", err)
	}
	if inUse {
		return ErrReportTypeInUse
	}

	if _, err := tx.Exec(ctx, `DELETE FROM report_types WHERE id = $1`, id); err != nil {
		return fmt.Errorf("удаление типа отчёта: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("фиксация удаления типа отчёта: %w", err)
	}
	return nil
}

type ListFilter struct {
	Status           *string
	FacultyID        *uuid.UUID
	GroupID          *uuid.UUID
	GroupIDs         []uuid.UUID
	FilterByGroupIDs bool
	ReportTypeID     *uuid.UUID
	DateFrom         *time.Time
	DateTo           *time.Time
	Limit            int
	Offset           int
}

func (s *Service) List(ctx context.Context, status *string, limit int) ([]Summary, error) {
	return s.ListByScope(ctx, status, nil, nil, false, limit)
}

func (s *Service) ListByScope(ctx context.Context, status *string, facultyID *uuid.UUID, groupIDs []uuid.UUID, filterByGroupIDs bool, limit int) ([]Summary, error) {
	items, _, err := s.ListFiltered(ctx, ListFilter{
		Status:           status,
		FacultyID:        facultyID,
		GroupIDs:         groupIDs,
		FilterByGroupIDs: filterByGroupIDs,
		Limit:            limit,
	})
	return items, err
}

// ListFiltered возвращает страницу сводок отчётов с фильтрами и областью доступа.
func (s *Service) ListFiltered(ctx context.Context, f ListFilter) ([]Summary, bool, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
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
		  AND ($2::uuid IS NULL OR r.faculty_id = $2)
		  AND ($3::uuid IS NULL OR r.group_id = $3)
		  AND ($4::boolean = false OR r.group_id = ANY($5))
		  AND ($6::uuid IS NULL OR r.report_type_id = $6)
		  AND ($7::date IS NULL OR r.report_date >= $7::date)
		  AND ($8::date IS NULL OR r.report_date <= $8::date)
		GROUP BY r.id, rt.name, sg.name, u.full_name
		ORDER BY r.report_date DESC, r.created_at DESC, r.id DESC
		LIMIT $9 OFFSET $10
	`
	rows, err := s.pool.Query(ctx, q,
		f.Status, f.FacultyID, f.GroupID, f.FilterByGroupIDs, f.GroupIDs,
		f.ReportTypeID, f.DateFrom, f.DateTo, limit+1, offset,
	)
	if err != nil {
		return nil, false, fmt.Errorf("список отчётов: %w", err)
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
			return nil, false, fmt.Errorf("чтение строки отчёта: %w", err)
		}
		items = append(items, sm)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

func (s *Service) GetDetail(ctx context.Context, reportID uuid.UUID) (Detail, error) {
	if err := s.SyncUnmarked(ctx, reportID); err != nil {
		return Detail{}, err
	}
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
		SELECT h.id, h.actor_id, u.full_name, h.action, h.comment, h.diff_json, h.created_at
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
		var diffRaw []byte
		if err := histRows.Scan(&h.ID, &h.ActorID, &h.ActorName, &h.Action, &h.Comment, &diffRaw, &h.CreatedAt); err != nil {
			return Detail{}, fmt.Errorf("чтение записи истории: %w", err)
		}
		if len(diffRaw) > 0 && diffRaw[0] == '[' {
			_ = json.Unmarshal(diffRaw, &h.Diff) // несовместимый формат diff пропускается без падения чтения
		}
		d.History = append(d.History, h)
	}
	return d, histRows.Err()
}
