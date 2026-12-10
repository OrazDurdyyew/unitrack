// Package settings реализует настройки университета, дополнительные поля и права ролей (ADR 0015).
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
)

var (
	// ErrNotFound — запись настроек не найдена.
	ErrNotFound = errors.New("запись настроек не найдена")
	// ErrConflict — конфликт уникальности (например, код поля уже занят).
	ErrConflict = errors.New("конфликт уникальности")
	// ErrValidation — ошибка валидации настроек.
	ErrValidation = errors.New("ошибка валидации настроек")
)

// MaxInstitutionLogoBytes — максимальный размер логотипа университета (2 МБ).
const MaxInstitutionLogoBytes = 2 << 20

// Institution — профиль и базовые правила университета.
type Institution struct {
	InstitutionName       string     `json:"institution_name"`
	InstitutionShortName  string     `json:"institution_short_name"`
	DefaultLocale         string     `json:"default_locale"`
	Timezone              string     `json:"timezone"`
	MaxBackdateDays       int        `json:"max_backdate_days"`
	RiskAbsencesThreshold int        `json:"risk_absences_threshold"`
	AllowAdhocReports     bool       `json:"allow_adhoc_reports"`
	DormitoryCheckMode    string     `json:"dormitory_check_mode"`
	DefaultDurationYears  int        `json:"default_duration_years"`
	LogoUpdatedAt         *time.Time `json:"logo_updated_at,omitempty"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// InstitutionLogo — бинарные данные и MIME-тип логотипа университета.
type InstitutionLogo struct {
	Data        []byte
	ContentType string
	UpdatedAt   time.Time
}

// UpdateInstitutionInput — частичное обновление профиля университета.
type UpdateInstitutionInput struct {
	InstitutionName       *string `json:"institution_name"`
	InstitutionShortName  *string `json:"institution_short_name"`
	DefaultLocale         *string `json:"default_locale"`
	Timezone              *string `json:"timezone"`
	MaxBackdateDays       *int    `json:"max_backdate_days"`
	RiskAbsencesThreshold *int    `json:"risk_absences_threshold"`
	AllowAdhocReports     *bool   `json:"allow_adhoc_reports"`
	DormitoryCheckMode    *string `json:"dormitory_check_mode"`
	DefaultDurationYears  *int    `json:"default_duration_years"`
}

// CustomField — определение пользовательского поля карточки студента или группы.
type CustomField struct {
	ID         uuid.UUID `json:"id"`
	EntityType string    `json:"entity_type"`
	Code       string    `json:"code"`
	Label      string    `json:"label"`
	FieldType  string    `json:"field_type"`
	Options    []string  `json:"options"`
	IsRequired bool      `json:"is_required"`
	SortOrder  int       `json:"sort_order"`
	IsActive   bool      `json:"is_active"`
}

// CreateCustomFieldInput — входные данные создания дополнительного поля.
type CreateCustomFieldInput struct {
	EntityType string   `json:"entity_type"`
	Code       string   `json:"code"`
	Label      string   `json:"label"`
	FieldType  string   `json:"field_type"`
	Options    []string `json:"options"`
	IsRequired bool     `json:"is_required"`
	SortOrder  int      `json:"sort_order"`
}

// UpdateCustomFieldInput — частичное обновление дополнительного поля.
type UpdateCustomFieldInput struct {
	Label      *string  `json:"label"`
	Options    []string `json:"options"`
	HasOptions bool     `json:"-"`
	IsRequired *bool    `json:"is_required"`
	SortOrder  *int     `json:"sort_order"`
	IsActive   *bool    `json:"is_active"`
}

// RolePermissionsItem — описание роли и её текущих прав.
type RolePermissionsItem struct {
	Role        platformauth.Role `json:"role"`
	Permissions []string          `json:"permissions"`
	IsCustom    bool              `json:"is_custom"`
}

// Service управляет настройками университета, полями и правами ролей.
type Service struct {
	pool *pgxpool.Pool
}

// NewService создаёт сервис настроек.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// GetInstitution возвращает текущие настройки университета.
func (s *Service) GetInstitution(ctx context.Context) (Institution, error) {
	const q = `
		SELECT institution_name, institution_short_name, default_locale, timezone,
		       max_backdate_days, risk_absences_threshold, allow_adhoc_reports, dormitory_check_mode, default_duration_years, logo_updated_at, updated_at
		FROM institution_settings
		WHERE id = 1
	`
	var out Institution
	err := s.pool.QueryRow(ctx, q).Scan(
		&out.InstitutionName, &out.InstitutionShortName, &out.DefaultLocale, &out.Timezone,
		&out.MaxBackdateDays, &out.RiskAbsencesThreshold, &out.AllowAdhocReports, &out.DormitoryCheckMode, &out.DefaultDurationYears, &out.LogoUpdatedAt, &out.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Institution{
			InstitutionName:       "UniTrack",
			InstitutionShortName:  "UniTrack",
			DefaultLocale:         "tk",
			Timezone:              "Asia/Ashgabat",
			MaxBackdateDays:       7,
			RiskAbsencesThreshold: 5,
			AllowAdhocReports:     true,
			DormitoryCheckMode:    "by_group",
			DefaultDurationYears:  5,
		}, nil
	}
	if err != nil {
		return Institution{}, fmt.Errorf("чтение настроек университета: %w", err)
	}
	if out.DefaultDurationYears <= 0 {
		out.DefaultDurationYears = 5
	}
	return out, nil
}

// UpdateInstitution обновляет настройки университета.
func (s *Service) UpdateInstitution(ctx context.Context, in UpdateInstitutionInput) (Institution, error) {
	cur, err := s.GetInstitution(ctx)
	if err != nil {
		return Institution{}, err
	}
	if in.InstitutionName != nil {
		name := strings.TrimSpace(*in.InstitutionName)
		if len(name) < 2 {
			return Institution{}, fmt.Errorf("%w: название университета слишком короткое", ErrValidation)
		}
		cur.InstitutionName = name
	}
	if in.InstitutionShortName != nil {
		short := strings.TrimSpace(*in.InstitutionShortName)
		if len(short) < 2 {
			return Institution{}, fmt.Errorf("%w: краткое название слишком короткое", ErrValidation)
		}
		cur.InstitutionShortName = short
	}
	if in.DefaultLocale != nil {
		loc := strings.TrimSpace(*in.DefaultLocale)
		if loc != "tk" && loc != "ru" {
			return Institution{}, fmt.Errorf("%w: поддерживаются языки tk и ru", ErrValidation)
		}
		cur.DefaultLocale = loc
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if _, err := time.LoadLocation(tz); err != nil {
			return Institution{}, fmt.Errorf("%w: неизвестный часовой пояс %q", ErrValidation, tz)
		}
		cur.Timezone = tz
	}
	if in.MaxBackdateDays != nil {
		if *in.MaxBackdateDays < 0 || *in.MaxBackdateDays > 365 {
			return Institution{}, fmt.Errorf("%w: глубина задним числом от 0 до 365 дней", ErrValidation)
		}
		cur.MaxBackdateDays = *in.MaxBackdateDays
	}
	if in.RiskAbsencesThreshold != nil {
		if *in.RiskAbsencesThreshold < 1 || *in.RiskAbsencesThreshold > 100 {
			return Institution{}, fmt.Errorf("%w: порог риска от 1 до 100", ErrValidation)
		}
		cur.RiskAbsencesThreshold = *in.RiskAbsencesThreshold
	}
	if in.AllowAdhocReports != nil {
		cur.AllowAdhocReports = *in.AllowAdhocReports
	}
	if in.DormitoryCheckMode != nil {
		mode := strings.TrimSpace(*in.DormitoryCheckMode)
		if mode != "by_group" && mode != "by_room" {
			return Institution{}, fmt.Errorf("%w: режим проверки общежития должен быть by_group или by_room", ErrValidation)
		}
		cur.DormitoryCheckMode = mode
	}
	if cur.DormitoryCheckMode == "" {
		cur.DormitoryCheckMode = "by_group"
	}
	if in.DefaultDurationYears != nil {
		if *in.DefaultDurationYears < 1 || *in.DefaultDurationYears > 8 {
			return Institution{}, fmt.Errorf("%w: срок обучения по умолчанию от 1 до 8 лет", ErrValidation)
		}
		cur.DefaultDurationYears = *in.DefaultDurationYears
	}
	if cur.DefaultDurationYears <= 0 {
		cur.DefaultDurationYears = 5
	}

	const q = `
		INSERT INTO institution_settings (
			id, institution_name, institution_short_name, default_locale, timezone,
			max_backdate_days, risk_absences_threshold, allow_adhoc_reports, dormitory_check_mode, default_duration_years, updated_at
		) VALUES (1, $1, $2, $3, $4, $5, $6, $7, $8, $9, now())
		ON CONFLICT (id) DO UPDATE SET
			institution_name        = EXCLUDED.institution_name,
			institution_short_name  = EXCLUDED.institution_short_name,
			default_locale          = EXCLUDED.default_locale,
			timezone                = EXCLUDED.timezone,
			max_backdate_days       = EXCLUDED.max_backdate_days,
			risk_absences_threshold = EXCLUDED.risk_absences_threshold,
			allow_adhoc_reports     = EXCLUDED.allow_adhoc_reports,
			dormitory_check_mode    = EXCLUDED.dormitory_check_mode,
			default_duration_years  = EXCLUDED.default_duration_years,
			updated_at              = now()
		RETURNING updated_at
	`
	if err := s.pool.QueryRow(ctx, q,
		cur.InstitutionName, cur.InstitutionShortName, cur.DefaultLocale, cur.Timezone,
		cur.MaxBackdateDays, cur.RiskAbsencesThreshold, cur.AllowAdhocReports, cur.DormitoryCheckMode, cur.DefaultDurationYears,
	).Scan(&cur.UpdatedAt); err != nil {
		return Institution{}, fmt.Errorf("обновление настроек университета: %w", err)
	}
	return cur, nil
}

// GetInstitutionLogo возвращает бинарное изображение логотипа университета.
func (s *Service) GetInstitutionLogo(ctx context.Context) (InstitutionLogo, error) {
	const q = `
		SELECT logo_bytes, logo_content_type, logo_updated_at
		FROM institution_settings
		WHERE id = 1 AND logo_bytes IS NOT NULL AND logo_content_type IS NOT NULL AND logo_updated_at IS NOT NULL
	`
	var out InstitutionLogo
	err := s.pool.QueryRow(ctx, q).Scan(&out.Data, &out.ContentType, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) || len(out.Data) == 0 {
		return InstitutionLogo{}, ErrNotFound
	}
	if err != nil {
		return InstitutionLogo{}, fmt.Errorf("чтение логотипа университета: %w", err)
	}
	return out, nil
}

// SetInstitutionLogo валидирует и сохраняет логотип университета (PNG, JPEG, WebP).
func (s *Service) SetInstitutionLogo(ctx context.Context, data []byte) (Institution, error) {
	if len(data) == 0 {
		return Institution{}, fmt.Errorf("%w: файл изображения пуст", ErrValidation)
	}
	if len(data) > MaxInstitutionLogoBytes {
		return Institution{}, fmt.Errorf("%w: размер логотипа превышает 2 МБ", ErrValidation)
	}
	ct := http.DetectContentType(data)
	switch ct {
	case "image/png", "image/jpeg", "image/webp":
	default:
		return Institution{}, fmt.Errorf("%w: поддерживаются только изображения PNG, JPEG и WebP", ErrValidation)
	}
	const q = `
		INSERT INTO institution_settings (
			id, institution_name, institution_short_name, default_locale, timezone,
			max_backdate_days, risk_absences_threshold, allow_adhoc_reports, dormitory_check_mode,
			logo_bytes, logo_content_type, logo_updated_at, updated_at
		) VALUES (1, 'UniTrack', 'UniTrack', 'tk', 'Asia/Ashgabat', 7, 5, true, 'by_group', $1, $2, now(), now())
		ON CONFLICT (id) DO UPDATE SET
			logo_bytes        = EXCLUDED.logo_bytes,
			logo_content_type = EXCLUDED.logo_content_type,
			logo_updated_at   = now(),
			updated_at        = now()
	`
	if _, err := s.pool.Exec(ctx, q, data, ct); err != nil {
		return Institution{}, fmt.Errorf("сохранение логотипа университета: %w", err)
	}
	return s.GetInstitution(ctx)
}

// DeleteInstitutionLogo удаляет логотип университета.
func (s *Service) DeleteInstitutionLogo(ctx context.Context) error {
	const q = `
		UPDATE institution_settings
		SET logo_bytes = NULL, logo_content_type = NULL, logo_updated_at = NULL, updated_at = now()
		WHERE id = 1
	`
	if _, err := s.pool.Exec(ctx, q); err != nil {
		return fmt.Errorf("удаление логотипа университета: %w", err)
	}
	return nil
}

// ListCustomFields возвращает список дополнительных полей (с опциональным фильтром entityType).
func (s *Service) ListCustomFields(ctx context.Context, entityType string, includeInactive bool) ([]CustomField, error) {
	const q = `
		SELECT id, entity_type, code, label, field_type, options, is_required, sort_order, is_active
		FROM custom_field_definitions
		WHERE ($1 = '' OR entity_type = $1)
		  AND ($2 OR is_active = true)
		ORDER BY entity_type, sort_order, label
	`
	rows, err := s.pool.Query(ctx, q, entityType, includeInactive)
	if err != nil {
		return nil, fmt.Errorf("список доп. полей: %w", err)
	}
	defer rows.Close()

	var items []CustomField
	for rows.Next() {
		var f CustomField
		var optsRaw []byte
		if err := rows.Scan(&f.ID, &f.EntityType, &f.Code, &f.Label, &f.FieldType, &optsRaw, &f.IsRequired, &f.SortOrder, &f.IsActive); err != nil {
			return nil, fmt.Errorf("чтение доп. поля: %w", err)
		}
		if len(optsRaw) > 0 {
			_ = json.Unmarshal(optsRaw, &f.Options) // некорректный JSON трактуется как пустой список
		}
		if f.Options == nil {
			f.Options = []string{}
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

// CreateCustomField добавляет новое дополнительное поле карточки.
func (s *Service) CreateCustomField(ctx context.Context, in CreateCustomFieldInput) (CustomField, error) {
	if in.EntityType != "student" && in.EntityType != "study_group" {
		return CustomField{}, fmt.Errorf("%w: entity_type должен быть student или study_group", ErrValidation)
	}
	code := strings.TrimSpace(in.Code)
	label := strings.TrimSpace(in.Label)
	if len(label) < 1 {
		return CustomField{}, fmt.Errorf("%w: название поля обязательно", ErrValidation)
	}
	if code == "" {
		code = "field_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	} else if len(code) < 2 {
		return CustomField{}, fmt.Errorf("%w: код поля не короче 2 символов", ErrValidation)
	}
	switch in.FieldType {
	case "text", "number", "date", "boolean", "select":
	default:
		return CustomField{}, fmt.Errorf("%w: неизвестный тип поля %q", ErrValidation, in.FieldType)
	}
	if in.SortOrder == 0 {
		in.SortOrder = 100
	}
	opts := in.Options
	if opts == nil {
		opts = []string{}
	}
	optsJSON, err := json.Marshal(opts)
	if err != nil {
		return CustomField{}, fmt.Errorf("сериализация options: %w", err)
	}

	const q = `
		INSERT INTO custom_field_definitions (entity_type, code, label, field_type, options, is_required, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, entity_type, code, label, field_type, is_required, sort_order, is_active
	`
	var f CustomField
	err = s.pool.QueryRow(ctx, q, in.EntityType, code, label, in.FieldType, optsJSON, in.IsRequired, in.SortOrder).
		Scan(&f.ID, &f.EntityType, &f.Code, &f.Label, &f.FieldType, &f.IsRequired, &f.SortOrder, &f.IsActive)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return CustomField{}, ErrConflict
		}
		return CustomField{}, fmt.Errorf("создание доп. поля: %w", err)
	}
	f.Options = opts
	return f, nil
}

// UpdateCustomField изменяет или архивирует дополнительное поле.
func (s *Service) UpdateCustomField(ctx context.Context, id uuid.UUID, in UpdateCustomFieldInput) (CustomField, error) {
	var cur CustomField
	var optsRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, entity_type, code, label, field_type, options, is_required, sort_order, is_active
		FROM custom_field_definitions WHERE id = $1
	`, id).Scan(&cur.ID, &cur.EntityType, &cur.Code, &cur.Label, &cur.FieldType, &optsRaw, &cur.IsRequired, &cur.SortOrder, &cur.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return CustomField{}, ErrNotFound
	}
	if err != nil {
		return CustomField{}, fmt.Errorf("чтение доп. поля: %w", err)
	}
	if len(optsRaw) > 0 {
		_ = json.Unmarshal(optsRaw, &cur.Options) // некорректный JSON трактуется как пустой список
	}
	if in.Label != nil {
		label := strings.TrimSpace(*in.Label)
		if label == "" {
			return CustomField{}, fmt.Errorf("%w: название не может быть пустым", ErrValidation)
		}
		cur.Label = label
	}
	if in.HasOptions {
		cur.Options = in.Options
	}
	if cur.Options == nil {
		cur.Options = []string{}
	}
	if in.IsRequired != nil {
		cur.IsRequired = *in.IsRequired
	}
	if in.SortOrder != nil {
		cur.SortOrder = *in.SortOrder
	}
	if in.IsActive != nil {
		cur.IsActive = *in.IsActive
	}
	optsJSON, err := json.Marshal(cur.Options)
	if err != nil {
		return CustomField{}, fmt.Errorf("сериализация options: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE custom_field_definitions
		SET label = $2, options = $3, is_required = $4, sort_order = $5, is_active = $6, updated_at = now()
		WHERE id = $1
	`, id, cur.Label, optsJSON, cur.IsRequired, cur.SortOrder, cur.IsActive)
	if err != nil {
		return CustomField{}, fmt.Errorf("обновление доп. поля: %w", err)
	}
	return cur, nil
}

// DeleteCustomField безвозвратно удаляет определение дополнительного поля.
func (s *Service) DeleteCustomField(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM custom_field_definitions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("удаление доп. поля: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AllRoles — список всех поддерживаемых ролей в порядке отображения.
var AllRoles = []platformauth.Role{
	platformauth.RoleAdmin,
	platformauth.RoleRector,
	platformauth.RoleProrector,
	platformauth.RoleRectorateStaff,
	platformauth.RoleDean,
	platformauth.RoleViceDean,
	platformauth.RoleTeacher,
}

// AllPermissions — каталог всех разрешений системы для UI-матрицы администратора.
var AllPermissions = []string{
	platformauth.PermReportsCreate,
	platformauth.PermReportsSubmit,
	platformauth.PermReportsRead,
	platformauth.PermReportsApproveDean,
	platformauth.PermReportsApproveRectorate,
	platformauth.PermChangeRequestsCreate,
	platformauth.PermChangeRequestsDean,
	platformauth.PermChangeRequestsRectorate,
	platformauth.PermStudentsRead,
	platformauth.PermStudentsWrite,
	platformauth.PermGroupsRead,
	platformauth.PermGroupsWrite,
	platformauth.PermCuratorsAssign,
	platformauth.PermStructureWrite,
	platformauth.PermReasonsWrite,
	platformauth.PermUsersRead,
	platformauth.PermUsersWrite,
	platformauth.PermCalendarWrite,
	platformauth.PermAnalyticsRead,
	platformauth.PermAuditRead,
	platformauth.PermAdminsManage,
}

// ListRolePermissions возвращает матрицу прав для всех ролей (с учётом переопределений в БД).
func (s *Service) ListRolePermissions(ctx context.Context) ([]RolePermissionsItem, error) {
	overrides, err := s.loadOverrides(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RolePermissionsItem, 0, len(AllRoles))
	for _, r := range AllRoles {
		if perms, ok := overrides[r]; ok {
			out = append(out, RolePermissionsItem{Role: r, Permissions: perms, IsCustom: true})
		} else {
			out = append(out, RolePermissionsItem{Role: r, Permissions: platformauth.PermissionsForRole(r), IsCustom: false})
		}
	}
	return out, nil
}

// UpdateRolePermissions сохраняет пользовательский набор прав для роли и обновляет runtime-матрицу.
func (s *Service) UpdateRolePermissions(ctx context.Context, role platformauth.Role, perms []string) (RolePermissionsItem, error) {
	if !slices.Contains(AllRoles, role) {
		return RolePermissionsItem{}, fmt.Errorf("%w: неизвестная роль %q", ErrValidation, role)
	}
	cleaned := make([]string, 0, len(perms))
	for _, p := range perms {
		if !slices.Contains(AllPermissions, p) {
			return RolePermissionsItem{}, fmt.Errorf("%w: неизвестное разрешение %q", ErrValidation, p)
		}
		if !slices.Contains(cleaned, p) {
			cleaned = append(cleaned, p)
		}
	}
	// Роль admin не может потерять право управлять администраторами и пользователями.
	if role == platformauth.RoleAdmin {
		for _, required := range []string{platformauth.PermAdminsManage, platformauth.PermUsersWrite, platformauth.PermUsersRead, platformauth.PermStructureWrite} {
			if !slices.Contains(cleaned, required) {
				cleaned = append(cleaned, required)
			}
		}
	}

	const q = `
		INSERT INTO role_permissions_override (role, permissions, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (role) DO UPDATE SET permissions = EXCLUDED.permissions, updated_at = now()
	`
	if _, err := s.pool.Exec(ctx, q, string(role), cleaned); err != nil {
		return RolePermissionsItem{}, fmt.Errorf("сохранение прав роли: %w", err)
	}
	platformauth.SetRolePermissionsOverride(role, cleaned)
	return RolePermissionsItem{Role: role, Permissions: cleaned, IsCustom: true}, nil
}

// SyncRolePermissions загружает переопределения прав из БД в runtime-кеш при старте сервера.
func (s *Service) SyncRolePermissions(ctx context.Context) error {
	overrides, err := s.loadOverrides(ctx)
	if err != nil {
		return err
	}
	for role, perms := range overrides {
		platformauth.SetRolePermissionsOverride(role, perms)
	}
	return nil
}

func (s *Service) loadOverrides(ctx context.Context) (map[platformauth.Role][]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT role, permissions FROM role_permissions_override`)
	if err != nil {
		return nil, fmt.Errorf("чтение переопределений прав ролей: %w", err)
	}
	defer rows.Close()

	res := make(map[platformauth.Role][]string)
	for rows.Next() {
		var roleStr string
		var perms []string
		if err := rows.Scan(&roleStr, &perms); err != nil {
			return nil, fmt.Errorf("чтение строки прав роли: %w", err)
		}
		res[platformauth.Role(roleStr)] = perms
	}
	return res, rows.Err()
}

// StudentRemovalReason — настраиваемая университетом причина окончательного удаления или отчисления студента.
type StudentRemovalReason struct {
	ID              uuid.UUID `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	RequiresComment bool      `json:"requires_comment"`
	SortOrder       int       `json:"sort_order"`
}

// CreateStudentRemovalReasonInput — входные данные создания причины удаления студента.
type CreateStudentRemovalReasonInput struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	RequiresComment bool   `json:"requires_comment"`
	SortOrder       int    `json:"sort_order"`
}

// UpdateStudentRemovalReasonInput — частичное обновление причины удаления студента.
type UpdateStudentRemovalReasonInput struct {
	Name            *string `json:"name"`
	RequiresComment *bool   `json:"requires_comment"`
	SortOrder       *int    `json:"sort_order"`
}

// ListStudentRemovalReasons возвращает список настроенных причин удаления/отчисления студентов.
func (s *Service) ListStudentRemovalReasons(ctx context.Context) ([]StudentRemovalReason, error) {
	const q = `
		SELECT id, code, name, requires_comment, sort_order
		FROM student_removal_reasons
		ORDER BY sort_order ASC, name ASC
	`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("чтение причин удаления студентов: %w", err)
	}
	defer rows.Close()

	var items []StudentRemovalReason
	for rows.Next() {
		var r StudentRemovalReason
		if err := rows.Scan(&r.ID, &r.Code, &r.Name, &r.RequiresComment, &r.SortOrder); err != nil {
			return nil, fmt.Errorf("сканирование причины удаления студента: %w", err)
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

// CreateStudentRemovalReason создаёт новую причину/правило удаления студента.
func (s *Service) CreateStudentRemovalReason(ctx context.Context, in CreateStudentRemovalReasonInput) (StudentRemovalReason, error) {
	name := strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(name) < 2 {
		return StudentRemovalReason{}, fmt.Errorf("%w: название причины не короче 2 символов", ErrValidation)
	}
	code := strings.TrimSpace(in.Code)
	if code == "" {
		code = "reason_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	}
	sortOrder := in.SortOrder
	if sortOrder <= 0 {
		sortOrder = 100
	}

	const q = `
		INSERT INTO student_removal_reasons (code, name, requires_comment, sort_order)
		VALUES ($1, $2, $3, $4)
		RETURNING id, code, name, requires_comment, sort_order
	`
	var out StudentRemovalReason
	err := s.pool.QueryRow(ctx, q, code, name, in.RequiresComment, sortOrder).
		Scan(&out.ID, &out.Code, &out.Name, &out.RequiresComment, &out.SortOrder)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return StudentRemovalReason{}, ErrConflict
		}
		return StudentRemovalReason{}, fmt.Errorf("создание причины удаления студента: %w", err)
	}
	return out, nil
}

// UpdateStudentRemovalReason обновляет название, обязательность комментария и порядок причины удаления.
func (s *Service) UpdateStudentRemovalReason(ctx context.Context, id uuid.UUID, in UpdateStudentRemovalReasonInput) (StudentRemovalReason, error) {
	var cur StudentRemovalReason
	err := s.pool.QueryRow(ctx, `
		SELECT id, code, name, requires_comment, sort_order
		FROM student_removal_reasons
		WHERE id = $1
	`, id).Scan(&cur.ID, &cur.Code, &cur.Name, &cur.RequiresComment, &cur.SortOrder)
	if errors.Is(err, pgx.ErrNoRows) {
		return StudentRemovalReason{}, ErrNotFound
	}
	if err != nil {
		return StudentRemovalReason{}, fmt.Errorf("чтение причины удаления студента: %w", err)
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if utf8.RuneCountInString(name) < 2 {
			return StudentRemovalReason{}, fmt.Errorf("%w: название причины не короче 2 символов", ErrValidation)
		}
		cur.Name = name
	}
	if in.RequiresComment != nil {
		cur.RequiresComment = *in.RequiresComment
	}
	if in.SortOrder != nil {
		cur.SortOrder = *in.SortOrder
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE student_removal_reasons
		SET name = $2, requires_comment = $3, sort_order = $4, updated_at = now()
		WHERE id = $1
	`, id, cur.Name, cur.RequiresComment, cur.SortOrder); err != nil {
		return StudentRemovalReason{}, fmt.Errorf("обновление причины удаления студента: %w", err)
	}
	return cur, nil
}

// DeleteStudentRemovalReason безвозвратно удаляет причину удаления студента из справочника университета.
func (s *Service) DeleteStudentRemovalReason(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM student_removal_reasons WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("удаление причины удаления студента: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
