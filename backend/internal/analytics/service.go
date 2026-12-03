// Package analytics строит оперативные и аналитические сводки по посещаемости (§4.7).
package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type FacultyRow struct {
	FacultyID         uuid.UUID
	FacultyName       string
	TotalStudents     int
	PresentCount      int
	AbsentCount       int
	AttendancePercent float64
	ReportsExpected   int
	ReportsSubmitted  int
	ReportsApproved   int
}

type TodaySummary struct {
	Date                 time.Time
	IsPreliminary        bool
	AttendancePercent    float64
	TotalStudents        int
	AbsentCount          int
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

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Today строит оперативную сводку за дату по всем отправленным отчётам (at_dean, at_rectorate, approved).
func (s *Service) Today(ctx context.Context, date time.Time, facultyID *uuid.UUID, groupIDs ...uuid.UUID) (TodaySummary, error) {
	filterByGroups := len(groupIDs) > 0
	const q = `
		SELECT
			f.id,
			f.name,
			COUNT(ri.id)::int AS total_students,
			COUNT(ri.id) FILTER (WHERE ri.state = 'present')::int AS present_count,
			COUNT(ri.id) FILTER (WHERE ri.state = 'absent')::int AS absent_count,
			(SELECT COUNT(*)::int FROM study_groups sg WHERE sg.faculty_id = f.id AND sg.status = 'active' AND ($3::boolean = false OR sg.id = ANY($4))) AS expected_reports,
			COUNT(DISTINCT r.id) FILTER (WHERE r.status IN ('at_dean', 'at_rectorate', 'approved'))::int AS submitted_reports,
			COUNT(DISTINCT r.id) FILTER (WHERE r.status = 'approved')::int AS approved_reports
		FROM faculties f
		LEFT JOIN reports r
			ON r.faculty_id = f.id
			AND r.report_date = $1
			AND r.status IN ('at_dean', 'at_rectorate', 'approved')
			AND ($3::boolean = false OR r.group_id = ANY($4))
		LEFT JOIN report_items ri ON ri.report_id = r.id
		WHERE f.is_active = true
		  AND ($2::uuid IS NULL OR f.id = $2)
		GROUP BY f.id, f.name
		ORDER BY f.name
	`
	rows, err := s.pool.Query(ctx, q, date, facultyID, filterByGroups, groupIDs)
	if err != nil {
		return TodaySummary{}, fmt.Errorf("оперативная сводка за день: %w", err)
	}
	defer rows.Close()

	summary := TodaySummary{Date: date}
	var totalPresent int
	for rows.Next() {
		var row FacultyRow
		if err := rows.Scan(
			&row.FacultyID,
			&row.FacultyName,
			&row.TotalStudents,
			&row.PresentCount,
			&row.AbsentCount,
			&row.ReportsExpected,
			&row.ReportsSubmitted,
			&row.ReportsApproved,
		); err != nil {
			return TodaySummary{}, fmt.Errorf("чтение строки сводки по факультету: %w", err)
		}
		if row.TotalStudents > 0 {
			row.AttendancePercent = float64(row.PresentCount) * 100 / float64(row.TotalStudents)
		}
		summary.TotalStudents += row.TotalStudents
		totalPresent += row.PresentCount
		summary.AbsentCount += row.AbsentCount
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
		summary.AttendancePercent = float64(totalPresent) * 100 / float64(summary.TotalStudents)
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
