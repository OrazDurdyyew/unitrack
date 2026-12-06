// Package analytics строит оперативные и аналитические сводки по посещаемости (§4.7).
package analytics

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
)

// ashgabatZone фиксирует часовой пояс Туркменистана (UTC+5) независимо от tzdata в контейнере.
var ashgabatZone = time.FixedZone("Asia/Ashgabat", 5*3600)

type FacultyRow struct {
	FacultyID         uuid.UUID
	FacultyName       string
	TotalStudents     int
	PresentCount      int
	AbsentCount       int
	LateCount         int
	AttendancePercent float64
	ReportsExpected   int
	ReportsSubmitted  int
	ReportsApproved   int
}

type TodaySummary struct {
	Date                 time.Time
	IsWorkingDay         bool
	DayType              string
	IsPreliminary        bool
	AttendancePercent    float64
	TotalStudents        int
	AbsentCount          int
	LateCount            int
	PendingApprovalCount int
	MissingReportsCount  int
	ByFaculty            []FacultyRow
}

type RiskStudent struct {
	StudentID            uuid.UUID
	FullName             string
	GroupName            string
	AbsencesTotal        int
	AbsencesUndocumented int
}

type DynamicsPoint struct {
	Date              time.Time
	TotalStudents     int
	PresentCount      int
	AbsentCount       int
	LateCount         int
	AttendancePercent float64
	ReportsCount      int
}

type ReasonStat struct {
	ReasonID        uuid.UUID
	Code            string
	Name            string
	Count           int
	DocumentedCount int
	Percent         float64
}

type OtherCommentRow struct {
	ReportDate  time.Time
	StudentName string
	GroupName   string
	ReasonName  string
	Comment     string
}

type ReasonsSummary struct {
	TotalAbsences int
	Items         []ReasonStat
	OtherComments []OtherCommentRow
}

type DisciplineItem struct {
	GroupID        uuid.UUID
	GroupName      string
	FacultyName    string
	ReportTypeID   uuid.UUID
	ReportTypeName string
	DueTime        *string
	Status         string
	ReportID       *uuid.UUID
	SubmittedAt    *time.Time
	IsLate         bool
}

type DisciplineSummary struct {
	Date          time.Time
	IsWorkingDay  bool
	DayType       string
	DayTitle      *string
	ExpectedCount int
	OnTimeCount   int
	LateCount     int
	MissingCount  int
	Items         []DisciplineItem
}

type StudentAttendanceEntry struct {
	ReportID         uuid.UUID
	ReportDate       time.Time
	ReportTypeName   string
	GroupName        string
	State            string
	ReasonName       *string
	Comment          *string
	DocumentProvided bool
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func isoWeekday(d time.Time) int16 {
	wd := d.Weekday()
	if wd == time.Sunday {
		return 7
	}
	return int16(wd)
}

func (s *Service) isWorkingDay(ctx context.Context, date time.Time) (bool, string, *string, error) {
	var dayType string
	var isWorking bool
	var title *string
	err := s.pool.QueryRow(ctx, `
		SELECT day_type, is_working_day, title
		FROM academic_calendar
		WHERE date = $1
	`, date).Scan(&dayType, &isWorking, &title)
	if err == nil {
		return isWorking, dayType, title, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, "", nil, fmt.Errorf("проверка учебного календаря: %w", err)
	}
	if date.Weekday() == time.Sunday {
		return false, "holiday", nil, nil
	}
	return true, "working", nil, nil
}

// Today строит оперативную сводку за дату по всем отправленным отчётам (at_dean, at_rectorate, approved),
// учитывая учебный календарь, расписание типов отчётов и фильтр по доступным группам.
func (s *Service) Today(ctx context.Context, date time.Time, facultyID *uuid.UUID, groupIDs ...uuid.UUID) (TodaySummary, error) {
	isWorking, dayType, _, err := s.isWorkingDay(ctx, date)
	if err != nil {
		return TodaySummary{}, err
	}
	wd := isoWeekday(date)
	filterByGroups := len(groupIDs) > 0

	const q = `
		SELECT
			f.id,
			f.name,
			COUNT(ri.id)::int AS total_students,
			COUNT(ri.id) FILTER (WHERE ri.state = 'present')::int AS present_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND COALESCE(ar.counts_as_absence, true) = true)::int AS absent_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.counts_as_absence = false)::int AS late_count,
			(
				SELECT COUNT(*)::int
				FROM study_groups sg
				JOIN report_types rt ON rt.is_active = true
					AND rt.expected_daily = true
					AND ($3::smallint = ANY(rt.weekdays))
					AND (rt.faculty_id IS NULL OR rt.faculty_id = sg.faculty_id)
					AND ($4::boolean = true OR rt.dormitory_only = true)
				WHERE sg.faculty_id = f.id
				  AND sg.status = 'active'
				  AND ($5::boolean = false OR sg.id = ANY($6))
				  AND (
					rt.dormitory_only = false
					OR EXISTS (
						SELECT 1 FROM students st
						WHERE st.group_id = sg.id AND st.status = 'studying' AND st.is_active = true AND st.dormitory_id IS NOT NULL
					)
				  )
			) AS expected_reports,
			COUNT(DISTINCT r.id) FILTER (WHERE r.status IN ('at_dean', 'at_rectorate', 'approved'))::int AS submitted_reports,
			COUNT(DISTINCT r.id) FILTER (WHERE r.status = 'approved')::int AS approved_reports
		FROM faculties f
		LEFT JOIN reports r
			ON r.faculty_id = f.id
			AND r.report_date = $1
			AND r.status IN ('at_dean', 'at_rectorate', 'approved')
			AND ($5::boolean = false OR r.group_id = ANY($6))
		LEFT JOIN report_items ri ON ri.report_id = r.id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE f.is_active = true
		  AND ($2::uuid IS NULL OR f.id = $2)
		GROUP BY f.id, f.name
		ORDER BY f.name
	`
	rows, err := s.pool.Query(ctx, q, date, facultyID, wd, isWorking, filterByGroups, groupIDs)
	if err != nil {
		return TodaySummary{}, fmt.Errorf("оперативная сводка за день: %w", err)
	}
	defer rows.Close()

	summary := TodaySummary{
		Date:         date,
		IsWorkingDay: isWorking,
		DayType:      dayType,
	}
	var totalPresent int
	for rows.Next() {
		var row FacultyRow
		if err := rows.Scan(
			&row.FacultyID,
			&row.FacultyName,
			&row.TotalStudents,
			&row.PresentCount,
			&row.AbsentCount,
			&row.LateCount,
			&row.ReportsExpected,
			&row.ReportsSubmitted,
			&row.ReportsApproved,
		); err != nil {
			return TodaySummary{}, fmt.Errorf("чтение строки сводки по факультету: %w", err)
		}
		if row.TotalStudents > 0 {
			row.AttendancePercent = float64(row.PresentCount+row.LateCount) * 100 / float64(row.TotalStudents)
		}
		summary.TotalStudents += row.TotalStudents
		totalPresent += row.PresentCount
		summary.AbsentCount += row.AbsentCount
		summary.LateCount += row.LateCount
		summary.PendingApprovalCount += row.ReportsSubmitted - row.ReportsApproved
		if missing := row.ReportsExpected - row.ReportsSubmitted; missing > 0 {
			summary.MissingReportsCount += missing
		}
		summary.ByFaculty = append(summary.ByFaculty, row)
	}
	if err := rows.Err(); err != nil {
		return TodaySummary{}, err
	}

	if summary.TotalStudents > 0 {
		summary.AttendancePercent = float64(totalPresent+summary.LateCount) * 100 / float64(summary.TotalStudents)
	}
	summary.IsPreliminary = summary.PendingApprovalCount > 0 || summary.MissingReportsCount > 0
	return summary, nil
}

// RiskStudents возвращает студентов с >= minAbsences пропусков за период (только approved отчёты).
func (s *Service) RiskStudents(ctx context.Context, from, to time.Time, minAbsences int, facultyID *uuid.UUID, groupIDs ...uuid.UUID) ([]RiskStudent, error) {
	if minAbsences <= 0 {
		minAbsences = 5
	}
	filterByGroups := len(groupIDs) > 0
	const q = `
		SELECT
			st.id,
			st.full_name,
			sg.name,
			COUNT(ri.id)::int AS absences_total,
			COUNT(ri.id) FILTER (WHERE ri.document_provided = false)::int AS absences_undocumented
		FROM report_items ri
		JOIN reports r ON r.id = ri.report_id
		JOIN students st ON st.id = ri.student_id
		JOIN study_groups sg ON sg.id = st.group_id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE r.status = 'approved'
		  AND r.report_date BETWEEN $1 AND $2
		  AND ri.state = 'absent'
		  AND COALESCE(ar.counts_as_absence, true) = true
		  AND ($4::uuid IS NULL OR r.faculty_id = $4)
		  AND ($5::boolean = false OR sg.id = ANY($6))
		GROUP BY st.id, st.full_name, sg.name
		HAVING COUNT(ri.id) >= $3
		ORDER BY absences_total DESC, st.full_name
	`
	rows, err := s.pool.Query(ctx, q, from, to, minAbsences, facultyID, filterByGroups, groupIDs)
	if err != nil {
		return nil, fmt.Errorf("список студентов группы риска: %w", err)
	}
	defer rows.Close()

	var items []RiskStudent
	for rows.Next() {
		var item RiskStudent
		if err := rows.Scan(&item.StudentID, &item.FullName, &item.GroupName, &item.AbsencesTotal, &item.AbsencesUndocumented); err != nil {
			return nil, fmt.Errorf("чтение студента группы риска: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Dynamics возвращает динамику посещаемости по дням (только утверждённые отчёты).
func (s *Service) Dynamics(ctx context.Context, from, to time.Time, facultyID *uuid.UUID, groupIDs ...uuid.UUID) ([]DynamicsPoint, error) {
	filterByGroups := len(groupIDs) > 0
	const q = `
		SELECT
			r.report_date,
			COUNT(ri.id)::int AS total_students,
			COUNT(ri.id) FILTER (WHERE ri.state = 'present')::int AS present_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND COALESCE(ar.counts_as_absence, true) = true)::int AS absent_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.counts_as_absence = false)::int AS late_count,
			COUNT(DISTINCT r.id)::int AS reports_count
		FROM reports r
		JOIN report_items ri ON ri.report_id = r.id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE r.status = 'approved'
		  AND r.report_date BETWEEN $1 AND $2
		  AND ($3::uuid IS NULL OR r.faculty_id = $3)
		  AND ($4::boolean = false OR r.group_id = ANY($5))
		GROUP BY r.report_date
		ORDER BY r.report_date ASC
	`
	rows, err := s.pool.Query(ctx, q, from, to, facultyID, filterByGroups, groupIDs)
	if err != nil {
		return nil, fmt.Errorf("динамика посещаемости: %w", err)
	}
	defer rows.Close()

	out := make([]DynamicsPoint, 0)
	for rows.Next() {
		var p DynamicsPoint
		if err := rows.Scan(&p.Date, &p.TotalStudents, &p.PresentCount, &p.AbsentCount, &p.LateCount, &p.ReportsCount); err != nil {
			return nil, fmt.Errorf("чтение точки динамики: %w", err)
		}
		if p.TotalStudents > 0 {
			p.AttendancePercent = float64(p.PresentCount+p.LateCount) * 100 / float64(p.TotalStudents)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ReasonsBreakdown строит топ причин отсутствия и сводку комментариев «Другое» за период (§4.7).
func (s *Service) ReasonsBreakdown(ctx context.Context, from, to time.Time, facultyID *uuid.UUID, groupIDs ...uuid.UUID) (ReasonsSummary, error) {
	filterByGroups := len(groupIDs) > 0
	const q = `
		SELECT
			ar.id,
			ar.code,
			ar.name,
			COUNT(ri.id)::int AS cnt,
			COUNT(ri.id) FILTER (WHERE ri.document_provided = true)::int AS doc_cnt
		FROM report_items ri
		JOIN reports r ON r.id = ri.report_id
		JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE r.status = 'approved'
		  AND r.report_date BETWEEN $1 AND $2
		  AND ri.state = 'absent'
		  AND ($3::uuid IS NULL OR r.faculty_id = $3)
		  AND ($4::boolean = false OR r.group_id = ANY($5))
		GROUP BY ar.id, ar.code, ar.name
		ORDER BY cnt DESC, ar.name ASC
	`
	rows, err := s.pool.Query(ctx, q, from, to, facultyID, filterByGroups, groupIDs)
	if err != nil {
		return ReasonsSummary{}, fmt.Errorf("разрез по причинам отсутствия: %w", err)
	}
	defer rows.Close()

	res := ReasonsSummary{
		Items:         []ReasonStat{},
		OtherComments: []OtherCommentRow{},
	}
	for rows.Next() {
		var st ReasonStat
		if err := rows.Scan(&st.ReasonID, &st.Code, &st.Name, &st.Count, &st.DocumentedCount); err != nil {
			return ReasonsSummary{}, fmt.Errorf("чтение статистики причины: %w", err)
		}
		res.TotalAbsences += st.Count
		res.Items = append(res.Items, st)
	}
	if err := rows.Err(); err != nil {
		return ReasonsSummary{}, err
	}
	if res.TotalAbsences > 0 {
		for i := range res.Items {
			res.Items[i].Percent = float64(res.Items[i].Count) * 100 / float64(res.TotalAbsences)
		}
	}

	const qComments = `
		SELECT r.report_date, st.full_name, sg.name, ar.name, ri.comment
		FROM report_items ri
		JOIN reports r ON r.id = ri.report_id
		JOIN students st ON st.id = ri.student_id
		JOIN study_groups sg ON sg.id = r.group_id
		JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE r.status = 'approved'
		  AND r.report_date BETWEEN $1 AND $2
		  AND ri.state = 'absent'
		  AND NULLIF(trim(COALESCE(ri.comment, '')), '') IS NOT NULL
		  AND (ar.requires_comment = true OR ar.code = 'other')
		  AND ($3::uuid IS NULL OR r.faculty_id = $3)
		  AND ($4::boolean = false OR r.group_id = ANY($5))
		ORDER BY r.report_date DESC, st.full_name ASC
		LIMIT 100
	`
	cRows, err := s.pool.Query(ctx, qComments, from, to, facultyID, filterByGroups, groupIDs)
	if err != nil {
		return ReasonsSummary{}, fmt.Errorf("комментарии причины Другое: %w", err)
	}
	defer cRows.Close()
	for cRows.Next() {
		var row OtherCommentRow
		if err := cRows.Scan(&row.ReportDate, &row.StudentName, &row.GroupName, &row.ReasonName, &row.Comment); err != nil {
			return ReasonsSummary{}, fmt.Errorf("чтение комментария причины: %w", err)
		}
		res.OtherComments = append(res.OtherComments, row)
	}
	return res, cRows.Err()
}

func (s *Service) loadLocation(ctx context.Context) *time.Location {
	var tz string
	if err := s.pool.QueryRow(ctx, `SELECT timezone FROM institution_settings WHERE id = 1`).Scan(&tz); err == nil {
		return settings.LoadLocationOrDefault(tz)
	}
	return ashgabatZone
}

// Discipline проверяет дисциплину сдачи отчётов за дату с учётом календаря и due_time (§4.7).
func (s *Service) Discipline(ctx context.Context, date time.Time, facultyID *uuid.UUID, groupIDs ...uuid.UUID) (DisciplineSummary, error) {
	loc := s.loadLocation(ctx)
	isWorking, dayType, dayTitle, err := s.isWorkingDay(ctx, date)
	if err != nil {
		return DisciplineSummary{}, err
	}
	dateStr := date.Format("2006-01-02")
	wd := isoWeekday(date)
	filterByGroups := len(groupIDs) > 0

	const q = `
		SELECT
			sg.id,
			sg.name,
			f.name,
			rt.id,
			rt.name,
			rt.due_time,
			r.id,
			r.status,
			r.submitted_at
		FROM study_groups sg
		JOIN faculties f ON f.id = sg.faculty_id
		JOIN report_types rt ON rt.is_active = true
			AND rt.expected_daily = true
			AND ($2::smallint = ANY(rt.weekdays))
			AND (rt.faculty_id IS NULL OR rt.faculty_id = sg.faculty_id)
			AND ($3::boolean = true OR rt.dormitory_only = true)
		LEFT JOIN reports r
			ON r.group_id = sg.id
			AND r.report_type_id = rt.id
			AND r.report_date = $1
		WHERE sg.status = 'active'
		  AND f.is_active = true
		  AND ($4::uuid IS NULL OR sg.faculty_id = $4)
		  AND ($5::boolean = false OR sg.id = ANY($6))
		  AND (
			rt.dormitory_only = false
			OR EXISTS (
				SELECT 1 FROM students st
				WHERE st.group_id = sg.id AND st.status = 'studying' AND st.is_active = true AND st.dormitory_id IS NOT NULL
			)
		  )
		ORDER BY f.name ASC, sg.name ASC, rt.sort_order ASC, rt.name ASC
	`
	rows, err := s.pool.Query(ctx, q, date, wd, isWorking, facultyID, filterByGroups, groupIDs)
	if err != nil {
		return DisciplineSummary{}, fmt.Errorf("дисциплина отчётности: %w", err)
	}
	defer rows.Close()

	summary := DisciplineSummary{
		Date:         date,
		IsWorkingDay: isWorking,
		DayType:      dayType,
		DayTitle:     dayTitle,
		Items:        []DisciplineItem{},
	}
	for rows.Next() {
		var item DisciplineItem
		var repID *uuid.UUID
		var repStatus *string
		var subAt *time.Time
		if err := rows.Scan(
			&item.GroupID, &item.GroupName, &item.FacultyName,
			&item.ReportTypeID, &item.ReportTypeName, &item.DueTime,
			&repID, &repStatus, &subAt,
		); err != nil {
			return DisciplineSummary{}, fmt.Errorf("чтение строки дисциплины: %w", err)
		}
		item.ReportID = repID
		item.SubmittedAt = subAt
		summary.ExpectedCount++

		switch {
		case repID == nil:
			item.Status = "missing"
			summary.MissingCount++
		case subAt == nil || (repStatus != nil && (*repStatus == "draft" || *repStatus == "returned")):
			item.Status = "draft"
			summary.MissingCount++
		default:
			if isSubmissionLate(dateStr, *subAt, item.DueTime, loc) {
				item.Status = "late"
				item.IsLate = true
				summary.LateCount++
			} else {
				item.Status = "on_time"
				summary.OnTimeCount++
			}
		}
		summary.Items = append(summary.Items, item)
	}
	return summary, rows.Err()
}

func isSubmissionLate(reportDate string, submittedAt time.Time, dueTime *string, loc *time.Location) bool {
	if dueTime == nil {
		return false
	}
	due := strings.TrimSpace(*dueTime)
	if len(due) != 5 {
		return false
	}
	if loc == nil {
		loc = ashgabatZone
	}
	subLocal := submittedAt.In(loc)
	subDate := subLocal.Format("2006-01-02")
	if subDate > reportDate {
		return true
	}
	if subDate == reportDate && subLocal.Format("15:04") > due {
		return true
	}
	return false
}

// StudentAttendanceHistory возвращает историю отметок конкретного студента в отчётах (§4.7).
func (s *Service) StudentAttendanceHistory(ctx context.Context, studentID uuid.UUID, limit int) ([]StudentAttendanceEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	const q = `
		SELECT
			r.id,
			r.report_date,
			rt.name,
			sg.name,
			ri.state,
			ar.name,
			ri.comment,
			ri.document_provided
		FROM report_items ri
		JOIN reports r ON r.id = ri.report_id
		JOIN report_types rt ON rt.id = r.report_type_id
		JOIN study_groups sg ON sg.id = r.group_id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE ri.student_id = $1
		ORDER BY r.report_date DESC, r.created_at DESC
		LIMIT $2
	`
	rows, err := s.pool.Query(ctx, q, studentID, limit)
	if err != nil {
		return nil, fmt.Errorf("история посещаемости студента: %w", err)
	}
	defer rows.Close()

	out := make([]StudentAttendanceEntry, 0)
	for rows.Next() {
		var e StudentAttendanceEntry
		if err := rows.Scan(
			&e.ReportID, &e.ReportDate, &e.ReportTypeName, &e.GroupName,
			&e.State, &e.ReasonName, &e.Comment, &e.DocumentProvided,
		); err != nil {
			return nil, fmt.Errorf("чтение строки посещаемости студента: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
