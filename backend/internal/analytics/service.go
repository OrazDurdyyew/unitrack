// Package analytics строит оперативные и аналитические сводки по посещаемости (§4.7).
package analytics

import (
	"context"
	"errors"
	"fmt"
	"sort"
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
	ReturnsCount   int
}

type DisciplineReturnEntry struct {
	ReportID       uuid.UUID
	GroupName      string
	FacultyName    string
	ReportTypeName string
	ActorName      string
	Comment        string
	CreatedAt      time.Time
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
	ReturnedCount int
	Items         []DisciplineItem
	Returns       []DisciplineReturnEntry
}

type AbsentTodayItem struct {
	StudentID        uuid.UUID
	FullName         string
	GroupID          uuid.UUID
	GroupName        string
	FacultyID        uuid.UUID
	FacultyName      string
	ReportTypeName   string
	ReasonName       *string
	CountsAsAbsence  bool
	DocumentProvided bool
	Comment          *string
	ReportID         uuid.UUID
	ReportStatus     string
}

type ComparisonRow struct {
	ID                uuid.UUID
	Name              string
	FacultyID         *uuid.UUID
	FacultyName       *string
	ReportsCount      int
	TotalStudents     int
	PresentCount      int
	AbsentCount       int
	LateCount         int
	AttendancePercent float64
}

type ComparisonSummary struct {
	ByFaculty []ComparisonRow
	ByGroup   []ComparisonRow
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
	switch d.Weekday() {
	case time.Monday:
		return 1
	case time.Tuesday:
		return 2
	case time.Wednesday:
		return 3
	case time.Thursday:
		return 4
	case time.Friday:
		return 5
	case time.Saturday:
		return 6
	case time.Sunday:
		return 7
	default:
		return 1
	}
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
	return s.TodayWithOptions(ctx, date, facultyID, false, groupIDs...)
}

// TodayWithOptions строит оперативную сводку за дату с опциональным учётом черновиков и возвращённых отчётов.
func (s *Service) TodayWithOptions(ctx context.Context, date time.Time, facultyID *uuid.UUID, includeDrafts bool, groupIDs ...uuid.UUID) (TodaySummary, error) {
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
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.code = 'late')::int AS late_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.counts_as_absence = false)::int AS excused_count,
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
			AND (
				r.status IN ('at_dean', 'at_rectorate', 'approved')
				OR ($7::boolean = true AND r.status IN ('draft', 'returned'))
			)
			AND ($5::boolean = false OR r.group_id = ANY($6))
		LEFT JOIN report_items ri ON ri.report_id = r.id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE f.is_active = true
		  AND ($2::uuid IS NULL OR f.id = $2)
		GROUP BY f.id, f.name
		ORDER BY f.name
	`
	rows, err := s.pool.Query(ctx, q, date, facultyID, wd, isWorking, filterByGroups, groupIDs, includeDrafts)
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
	var totalExcused int
	for rows.Next() {
		var row FacultyRow
		var excusedCount int
		if err := rows.Scan(
			&row.FacultyID,
			&row.FacultyName,
			&row.TotalStudents,
			&row.PresentCount,
			&row.AbsentCount,
			&row.LateCount,
			&excusedCount,
			&row.ReportsExpected,
			&row.ReportsSubmitted,
			&row.ReportsApproved,
		); err != nil {
			return TodaySummary{}, fmt.Errorf("чтение строки сводки по факультету: %w", err)
		}
		if row.TotalStudents > 0 {
			row.AttendancePercent = float64(row.PresentCount+excusedCount) * 100 / float64(row.TotalStudents)
		}
		summary.TotalStudents += row.TotalStudents
		totalPresent += row.PresentCount
		totalExcused += excusedCount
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
		summary.AttendancePercent = float64(totalPresent+totalExcused) * 100 / float64(summary.TotalStudents)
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
	return s.DynamicsWithOptions(ctx, from, to, facultyID, false, groupIDs...)
}

// DynamicsWithOptions возвращает динамику посещаемости по дням с опциональным учётом неотправленных отчётов.
func (s *Service) DynamicsWithOptions(ctx context.Context, from, to time.Time, facultyID *uuid.UUID, includeDrafts bool, groupIDs ...uuid.UUID) ([]DynamicsPoint, error) {
	filterByGroups := len(groupIDs) > 0
	const q = `
		SELECT
			r.report_date,
			COUNT(ri.id)::int AS total_students,
			COUNT(ri.id) FILTER (WHERE ri.state = 'present')::int AS present_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND COALESCE(ar.counts_as_absence, true) = true)::int AS absent_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.code = 'late')::int AS late_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.counts_as_absence = false)::int AS excused_count,
			COUNT(DISTINCT r.id)::int AS reports_count
		FROM reports r
		JOIN report_items ri ON ri.report_id = r.id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE (
			r.status = 'approved'
			OR ($6::boolean = true AND r.status IN ('draft', 'returned', 'at_dean', 'at_rectorate'))
		)
		  AND r.report_date BETWEEN $1 AND $2
		  AND ($3::uuid IS NULL OR r.faculty_id = $3)
		  AND ($4::boolean = false OR r.group_id = ANY($5))
		GROUP BY r.report_date
		ORDER BY r.report_date ASC
	`
	rows, err := s.pool.Query(ctx, q, from, to, facultyID, filterByGroups, groupIDs, includeDrafts)
	if err != nil {
		return nil, fmt.Errorf("динамика посещаемости: %w", err)
	}
	defer rows.Close()

	out := make([]DynamicsPoint, 0)
	for rows.Next() {
		var p DynamicsPoint
		var excusedCount int
		if err := rows.Scan(&p.Date, &p.TotalStudents, &p.PresentCount, &p.AbsentCount, &p.LateCount, &excusedCount, &p.ReportsCount); err != nil {
			return nil, fmt.Errorf("чтение точки динамики: %w", err)
		}
		if p.TotalStudents > 0 {
			p.AttendancePercent = float64(p.PresentCount+excusedCount) * 100 / float64(p.TotalStudents)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ReasonsBreakdown строит топ причин отсутствия и сводку комментариев «Другое» за период (§4.7).
func (s *Service) ReasonsBreakdown(ctx context.Context, from, to time.Time, facultyID *uuid.UUID, groupIDs ...uuid.UUID) (ReasonsSummary, error) {
	return s.ReasonsBreakdownWithOptions(ctx, from, to, facultyID, false, groupIDs...)
}

// ReasonsBreakdownWithOptions строит разрез причин отсутствия с опциональным учётом черновиков.
func (s *Service) ReasonsBreakdownWithOptions(ctx context.Context, from, to time.Time, facultyID *uuid.UUID, includeDrafts bool, groupIDs ...uuid.UUID) (ReasonsSummary, error) {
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
		WHERE (
			r.status = 'approved'
			OR ($6::boolean = true AND r.status IN ('draft', 'returned', 'at_dean', 'at_rectorate'))
		)
		  AND r.report_date BETWEEN $1 AND $2
		  AND ri.state = 'absent'
		  AND ($3::uuid IS NULL OR r.faculty_id = $3)
		  AND ($4::boolean = false OR r.group_id = ANY($5))
		GROUP BY ar.id, ar.code, ar.name
		ORDER BY cnt DESC, ar.name ASC
	`
	rows, err := s.pool.Query(ctx, q, from, to, facultyID, filterByGroups, groupIDs, includeDrafts)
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
		WHERE (
			r.status = 'approved'
			OR ($6::boolean = true AND r.status IN ('draft', 'returned', 'at_dean', 'at_rectorate'))
		)
		  AND r.report_date BETWEEN $1 AND $2
		  AND ri.state = 'absent'
		  AND NULLIF(trim(COALESCE(ri.comment, '')), '') IS NOT NULL
		  AND (ar.requires_comment = true OR ar.code = 'other')
		  AND ($3::uuid IS NULL OR r.faculty_id = $3)
		  AND ($4::boolean = false OR r.group_id = ANY($5))
		ORDER BY r.report_date DESC, st.full_name ASC
		LIMIT 100
	`
	cRows, err := s.pool.Query(ctx, qComments, from, to, facultyID, filterByGroups, groupIDs, includeDrafts)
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
			r.submitted_at,
			COALESCE((SELECT COUNT(*)::int FROM report_history rh WHERE rh.report_id = r.id AND rh.action = 'returned'), 0) AS returns_count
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
		Returns:      []DisciplineReturnEntry{},
	}
	for rows.Next() {
		var item DisciplineItem
		var repID *uuid.UUID
		var repStatus *string
		var subAt *time.Time
		if err := rows.Scan(
			&item.GroupID, &item.GroupName, &item.FacultyName,
			&item.ReportTypeID, &item.ReportTypeName, &item.DueTime,
			&repID, &repStatus, &subAt, &item.ReturnsCount,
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
	if err := rows.Err(); err != nil {
		return DisciplineSummary{}, err
	}

	const qReturns = `
		SELECT
			r.id,
			sg.name,
			f.name,
			rt.name,
			u.full_name,
			COALESCE(rh.comment, ''),
			rh.created_at
		FROM report_history rh
		JOIN reports r ON r.id = rh.report_id
		JOIN study_groups sg ON sg.id = r.group_id
		JOIN faculties f ON f.id = sg.faculty_id
		JOIN report_types rt ON rt.id = r.report_type_id
		JOIN users u ON u.id = rh.actor_id
		WHERE rh.action = 'returned'
		  AND r.report_date = $1
		  AND ($2::uuid IS NULL OR sg.faculty_id = $2)
		  AND ($3::boolean = false OR sg.id = ANY($4))
		ORDER BY rh.created_at DESC
	`
	retRows, err := s.pool.Query(ctx, qReturns, date, facultyID, filterByGroups, groupIDs)
	if err != nil {
		return DisciplineSummary{}, fmt.Errorf("список возвратов дисциплины: %w", err)
	}
	defer retRows.Close()

	for retRows.Next() {
		var entry DisciplineReturnEntry
		if err := retRows.Scan(
			&entry.ReportID,
			&entry.GroupName,
			&entry.FacultyName,
			&entry.ReportTypeName,
			&entry.ActorName,
			&entry.Comment,
			&entry.CreatedAt,
		); err != nil {
			return DisciplineSummary{}, fmt.Errorf("чтение возврата дисциплины: %w", err)
		}
		summary.Returns = append(summary.Returns, entry)
	}
	if err := retRows.Err(); err != nil {
		return DisciplineSummary{}, err
	}
	summary.ReturnedCount = len(summary.Returns)
	return summary, nil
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

// AbsentToday возвращает список отсутствующих и опоздавших студентов за дату без персональных контактов (§4.7).
func (s *Service) AbsentToday(
	ctx context.Context,
	date time.Time,
	facultyID, groupID *uuid.UUID,
	includeDrafts bool,
	allowedGroupIDs ...uuid.UUID,
) ([]AbsentTodayItem, error) {
	filterByGroups := len(allowedGroupIDs) > 0
	const q = `
		SELECT
			st.id,
			st.full_name,
			sg.id,
			sg.name,
			f.id,
			f.name,
			rt.name,
			ar.name,
			COALESCE(ar.counts_as_absence, true) AS counts_as_absence,
			ri.document_provided,
			ri.comment,
			r.id,
			r.status
		FROM report_items ri
		JOIN reports r ON r.id = ri.report_id
		JOIN students st ON st.id = ri.student_id
		JOIN study_groups sg ON sg.id = r.group_id
		JOIN faculties f ON f.id = r.faculty_id
		JOIN report_types rt ON rt.id = r.report_type_id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE ri.state = 'absent'
		  AND r.report_date = $1
		  AND (
			r.status IN ('at_dean', 'at_rectorate', 'approved')
			OR ($4::boolean = true AND r.status IN ('draft', 'returned'))
		  )
		  AND ($2::uuid IS NULL OR r.faculty_id = $2)
		  AND ($3::uuid IS NULL OR r.group_id = $3)
		  AND ($5::boolean = false OR r.group_id = ANY($6))
		ORDER BY f.name ASC, sg.name ASC, st.full_name ASC, rt.sort_order ASC
	`
	rows, err := s.pool.Query(ctx, q, date, facultyID, groupID, includeDrafts, filterByGroups, allowedGroupIDs)
	if err != nil {
		return nil, fmt.Errorf("список отсутствующих за дату: %w", err)
	}
	defer rows.Close()

	out := make([]AbsentTodayItem, 0)
	for rows.Next() {
		var item AbsentTodayItem
		if err := rows.Scan(
			&item.StudentID,
			&item.FullName,
			&item.GroupID,
			&item.GroupName,
			&item.FacultyID,
			&item.FacultyName,
			&item.ReportTypeName,
			&item.ReasonName,
			&item.CountsAsAbsence,
			&item.DocumentProvided,
			&item.Comment,
			&item.ReportID,
			&item.ReportStatus,
		); err != nil {
			return nil, fmt.Errorf("чтение отсутствующего студента: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// Comparison строит сравнительную сводку посещаемости по факультетам и учебным группам за период (§4.7).
func (s *Service) Comparison(
	ctx context.Context,
	from, to time.Time,
	facultyID *uuid.UUID,
	includeDrafts bool,
	allowedGroupIDs ...uuid.UUID,
) (ComparisonSummary, error) {
	filterByGroups := len(allowedGroupIDs) > 0
	out := ComparisonSummary{
		ByFaculty: []ComparisonRow{},
		ByGroup:   []ComparisonRow{},
	}

	const qFac = `
		SELECT
			f.id,
			f.name,
			COUNT(DISTINCT r.id)::int AS reports_count,
			COUNT(ri.id)::int AS total_students,
			COUNT(ri.id) FILTER (WHERE ri.state = 'present')::int AS present_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND COALESCE(ar.counts_as_absence, true) = true)::int AS absent_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.code = 'late')::int AS late_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.counts_as_absence = false)::int AS excused_count
		FROM faculties f
		LEFT JOIN reports r
			ON r.faculty_id = f.id
			AND r.report_date BETWEEN $1 AND $2
			AND (
				r.status = 'approved'
				OR ($6::boolean = true AND r.status IN ('draft', 'returned', 'at_dean', 'at_rectorate'))
			)
			AND ($4::boolean = false OR r.group_id = ANY($5))
		LEFT JOIN report_items ri ON ri.report_id = r.id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE f.is_active = true
		  AND ($3::uuid IS NULL OR f.id = $3)
		  AND ($4::boolean = false OR EXISTS (
			SELECT 1 FROM study_groups sgf WHERE sgf.faculty_id = f.id AND sgf.id = ANY($5)
		  ))
		GROUP BY f.id, f.name
	`
	fRows, err := s.pool.Query(ctx, qFac, from, to, facultyID, filterByGroups, allowedGroupIDs, includeDrafts)
	if err != nil {
		return ComparisonSummary{}, fmt.Errorf("сравнение факультетов: %w", err)
	}
	defer fRows.Close()

	for fRows.Next() {
		var row ComparisonRow
		var excusedCount int
		if err := fRows.Scan(
			&row.ID,
			&row.Name,
			&row.ReportsCount,
			&row.TotalStudents,
			&row.PresentCount,
			&row.AbsentCount,
			&row.LateCount,
			&excusedCount,
		); err != nil {
			return ComparisonSummary{}, fmt.Errorf("чтение сравнения факультета: %w", err)
		}
		if row.TotalStudents > 0 {
			row.AttendancePercent = float64(row.PresentCount+excusedCount) * 100 / float64(row.TotalStudents)
		}
		out.ByFaculty = append(out.ByFaculty, row)
	}
	if err := fRows.Err(); err != nil {
		return ComparisonSummary{}, err
	}

	const qGrp = `
		SELECT
			sg.id,
			sg.name,
			f.id,
			f.name,
			COUNT(DISTINCT r.id)::int AS reports_count,
			COUNT(ri.id)::int AS total_students,
			COUNT(ri.id) FILTER (WHERE ri.state = 'present')::int AS present_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND COALESCE(ar.counts_as_absence, true) = true)::int AS absent_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.code = 'late')::int AS late_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent' AND ar.counts_as_absence = false)::int AS excused_count
		FROM study_groups sg
		JOIN faculties f ON f.id = sg.faculty_id
		LEFT JOIN reports r
			ON r.group_id = sg.id
			AND r.report_date BETWEEN $1 AND $2
			AND (
				r.status = 'approved'
				OR ($6::boolean = true AND r.status IN ('draft', 'returned', 'at_dean', 'at_rectorate'))
			)
		LEFT JOIN report_items ri ON ri.report_id = r.id
		LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
		WHERE sg.status = 'active'
		  AND f.is_active = true
		  AND ($3::uuid IS NULL OR sg.faculty_id = $3)
		  AND ($4::boolean = false OR sg.id = ANY($5))
		GROUP BY sg.id, sg.name, f.id, f.name
	`
	gRows, err := s.pool.Query(ctx, qGrp, from, to, facultyID, filterByGroups, allowedGroupIDs, includeDrafts)
	if err != nil {
		return ComparisonSummary{}, fmt.Errorf("сравнение групп: %w", err)
	}
	defer gRows.Close()

	for gRows.Next() {
		var row ComparisonRow
		var fid uuid.UUID
		var fname string
		var excusedCount int
		if err := gRows.Scan(
			&row.ID,
			&row.Name,
			&fid,
			&fname,
			&row.ReportsCount,
			&row.TotalStudents,
			&row.PresentCount,
			&row.AbsentCount,
			&row.LateCount,
			&excusedCount,
		); err != nil {
			return ComparisonSummary{}, fmt.Errorf("чтение сравнения группы: %w", err)
		}
		row.FacultyID = &fid
		row.FacultyName = &fname
		if row.TotalStudents > 0 {
			row.AttendancePercent = float64(row.PresentCount+excusedCount) * 100 / float64(row.TotalStudents)
		}
		out.ByGroup = append(out.ByGroup, row)
	}
	if err := gRows.Err(); err != nil {
		return ComparisonSummary{}, err
	}

	sortComparisonRows(out.ByFaculty)
	sortComparisonRows(out.ByGroup)
	return out, nil
}

func sortComparisonRows(rows []ComparisonRow) {
	sort.Slice(rows, func(i, j int) bool {
		hasI := rows[i].TotalStudents > 0
		hasJ := rows[j].TotalStudents > 0
		if hasI != hasJ {
			return hasI
		}
		if rows[i].AttendancePercent != rows[j].AttendancePercent {
			return rows[i].AttendancePercent < rows[j].AttendancePercent
		}
		return rows[i].Name < rows[j].Name
	})
}
