package settings

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

var defaultAshgabatZone = time.FixedZone("Asia/Ashgabat", 5*3600)

// LoadLocationOrDefault возвращает часовой пояс IANA или фиксированный пояс Asia/Ashgabat (+05:00).
func LoadLocationOrDefault(tz string) *time.Location {
	trimmed := strings.TrimSpace(tz)
	if trimmed == "" || trimmed == "Asia/Ashgabat" {
		if loc, err := time.LoadLocation("Asia/Ashgabat"); err == nil {
			return loc
		}
		return defaultAshgabatZone
	}
	if loc, err := time.LoadLocation(trimmed); err == nil {
		return loc
	}
	return defaultAshgabatZone
}

// ValidateCustomFieldValues проверяет переданные значения дополнительных полей и обязательные поля.
func (s *Service) ValidateCustomFieldValues(ctx context.Context, entityType string, values map[string]any, checkRequired bool) error {
	defs, err := s.ListCustomFields(ctx, entityType, false)
	if err != nil {
		return fmt.Errorf("проверка дополнительных полей: %w", err)
	}
	if len(defs) == 0 {
		return nil
	}

	byCode := make(map[string]CustomField, len(defs))
	for _, d := range defs {
		byCode[d.Code] = d
		if checkRequired && d.IsRequired {
			if values == nil {
				return fmt.Errorf("%w: обязательное дополнительное поле %q не заполнено", ErrValidation, d.Label)
			}
			v, ok := values[d.Code]
			if !ok || isEmptyCustomFieldValue(v) {
				return fmt.Errorf("%w: обязательное дополнительное поле %q не заполнено", ErrValidation, d.Label)
			}
		}
	}

	for k, v := range values {
		if isEmptyCustomFieldValue(v) {
			continue
		}
		def, ok := byCode[k]
		if !ok {
			continue
		}
		switch def.FieldType {
		case "number":
			switch val := v.(type) {
			case float64, float32, int, int64:
			case string:
				if _, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err != nil {
					return fmt.Errorf("%w: поле %q должно быть числом", ErrValidation, def.Label)
				}
			default:
				return fmt.Errorf("%w: поле %q должно быть числом", ErrValidation, def.Label)
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("%w: поле %q должно быть логическим значением", ErrValidation, def.Label)
			}
		case "date":
			str, ok := v.(string)
			if !ok {
				return fmt.Errorf("%w: поле %q должно быть датой ГГГГ-ММ-ДД", ErrValidation, def.Label)
			}
			if _, err := time.Parse("2006-01-02", strings.TrimSpace(str)); err != nil {
				return fmt.Errorf("%w: поле %q должно быть датой ГГГГ-ММ-ДД", ErrValidation, def.Label)
			}
		case "select":
			str, ok := v.(string)
			if !ok {
				return fmt.Errorf("%w: поле %q должно быть строкой", ErrValidation, def.Label)
			}
			if len(def.Options) > 0 && !slices.Contains(def.Options, str) {
				return fmt.Errorf("%w: недопустимое значение для поля %q", ErrValidation, def.Label)
			}
		}
	}
	return nil
}

func isEmptyCustomFieldValue(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}
