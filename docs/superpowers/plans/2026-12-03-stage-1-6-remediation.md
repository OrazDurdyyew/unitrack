# План исправления замечаний ревизии этапов 1–6 (коммит `c4214d3`)

Дата: 2026-12-03. Основание: замечания ревизии [2026-12-01-review-stages-1-6.md](../../reviews/2026-12-01-review-stages-1-6.md) и решение техлида.
Базовый коммит после фикса CI: `76e9228` (`fix: привести go.sum, форматирование и замечания линтера в порядок для CI`).

## Правила выполнения плана

1. Один коммит на одну задачу (префиксы `feat|fix|api|docs`, инфинитив на русском, без строк атрибуции).
2. Любое изменение `api/openapi.yaml` / `api/paths/*.yaml` — отдельный коммит `api:` с перегенерацией бандла, Go-сервера и TypeScript-схемы (ADR 0002).
3. Каждый бэкенд-модуль бизнес-логики (`reports`, `changerequests`, `auth`, `users`, `students`, `structure`, `analytics`, `notifications`, `api`) получает интеграционные тесты на реальной PostgreSQL (`testdb.New`).
4. До закрытия всех задач этого плана новая функциональность этапов 4–6 не смешивается (локальные наработки сохранены в ветке `wip/features-backup`).
5. После завершения всех задач — независимая ревизия в `docs/reviews/` и честное обновление `docs/STATUS.md`.

---

## Задачи

### Шаг 0 (выполнен — `76e9228`)
- Установлены git-хуки `lefthook` (`commit-msg`, `pre-commit`, `pre-push`).
- Приведён `backend/go.sum` в соответствие `go mod tidy -diff`, отформатированы `changerequests/service.go` и `imports/source.go`, устранён `fmt.Sprintf` в SQL в `notifications/service.go`.

### Задача 1 — Область доступа (`ScopeForRole`), защита телефона, `curators:assign` и область аудита
- **Покрывает замечания:** ПД §4.2, §4.1, §4.9 (область доступа отсутствовала во всех обработчиках; телефон студента отдавался всем с `students:read`; `UpdateStudyGroup` не проверял `curators:assign`; неатомарный перевод студента; `_ =` в `group_name_history`; декан видел весь аудит; пустой `device_info`).
- **Изменения:**
  - `backend/internal/api/scope.go` — хелперы `claimsUserID`, `claimsFacultyID`, `allowedGroupIDs`, `canAccessFaculty`, `canAccessGroup`, `canAccessReport`, `canSeeStudentPhone`.
  - `backend/internal/api/handlers_core.go`, `handlers_crud.go`, `handlers_workflow.go`, `handlers_import.go` — принудительная проверка области по ролям (`ScopeAll`, `ScopeFaculty`, `ScopeOwnGroups`), фильтрация `Student.Phone`, проверка `curators:assign` и активного преподавателя при назначении куратора, запись `device_info` из `User-Agent`, фильтр факультета для декана в `ListAuditLog`.
  - `backend/internal/structure/service.go`, `students/service.go`, `audit/service.go` — транзакционность перевода группы студента, корректная обработка ошибок `group_name_history`, снятие куратора (`clearCurator`), поддержка `FacultyID` и `DeviceInfo` в аудите.
- **Тесты (`testdb.New`):** `backend/internal/api/scope_test.go`, `structure/service_test.go`, `students/service_test.go`.

### Задача 2 — История правок отчёта (`diff_json`: поле / старое / новое) и аудит правок строк
- **Покрывает замечания:** ПД §4.3, ТЗ §3, ПД §4.9 (`report_history` не хранил `diff_json`; `audit.Record` не вызывался на создании отчёта и правке строк; `AuditLogEntry` без `device_info`, `old_value`, `new_value`).
- **Коммит 2а (`api:`):** добавить `ReportHistoryDiffItem` в `ReportHistoryEntry` (`api/paths/reports.yaml`) и поля `device_info`, `old_value`, `new_value` в `AuditLogEntry` (`api/paths/analytics.yaml`); перегенерировать бандл, Go и TS.
- **Коммит 2б (`feat:`):** фиксировать постатейный diff изменённых полей (`state`, `reason`, `comment`, `document_provided`) в `reports/service.go:UpdateItems`, читать `diff_json` в `reports/queries.go`, вызывать `recordAudit` в `CreateReport` и `UpdateReportItems`, отображать diff в `ReportDetailPage.vue` (`ru.json`, `tk.json`).
- **Тесты (`testdb.New`):** проверка сохранения и возврата `diff_json` в `reports/service_test.go` и записи в `audit_log`.

### Задача 3 — Серверная валидация строк отчёта и запросов на изменение («Другое» без комментария)
- **Покрывает замечания:** ТЗ §4, §4.1, ПД §8 (`reports/service.go` и `changerequests/service.go` принимали `absent` без причины, неактивную причину и «Другое» без комментария).
- **Изменения:** общая валидация `validateItemPatches` в `reports/service.go` и `changerequests/service.go` (`state` ∈ `{present, absent}`, очистка полей при `present`, обязательный активный `reason_id` и непустой комментарий при `requires_comment = true`), маппинг `ErrValidation` → HTTP 400.
- **Тесты (`testdb.New`):** отказ при отсутствии причины, неактивной причине, пустом комментарии для «Другое» и успех с валидным комментарием.

### Задача 4 — Запросы на изменение: стадия по текущему статусу, видимость, состав правок, уведомления и напоминания
- **Покрывает замечания:** ТЗ §4.2, ПД §4.5, ПД §4.8 (`target_stage` фиксировался при подаче; видимость не ограничена; утверждающий не видел состав правок; не было уведомления автору о решении; при подаче уведомлялись все деканы; баг 7д/3д напоминаний).
- **Коммит 4а (`api:`):** добавить `ChangeRequestItem` и поле `changes` в `ChangeRequest` (`api/paths/changerequests.yaml`), перегенерировать схему.
- **Коммит 4b (`feat:`):** пересчитывать стадию по актуальному статусу отчёта (`SELECT status ... FOR UPDATE`), строго фильтровать `ListChangeRequests` (`vice_dean` — свои, `dean` — свой факультет, `teacher` — пусто) + `report_id`, гидратировать `changes` с ФИО студента и причиной, уведомлять только декана факультета отчёта при подаче и автора при решении, исправить SQL напоминаний 7д/3д в `notifications/service.go`, отобразить состав правок в `ChangeRequestsPage.vue` и вкладку запросов в `ReportDetailPage.vue`.
- **Тесты (`testdb.New`):** `changerequests/service_test.go` (пересчёт стадии при уходе отчёта в ректорат, видимость, атомарность, отказ без комментария, повторное решение) и `notifications/service_test.go` (7д/3д без дублей).

### Задача 5 — Дописывание `unmarked` (ADR 0010), 409 с ID отчёта (ADR 0011), настройки вуза и `Asia/Ashgabat`
- **Покрывает замечания:** ПД §4.3, §4.7, ADR 0010, ADR 0011 (дописывание отсутствующих студентов в `unmarked` не работало; 409 не возвращал ID; дата считалась в UTC; пороги `max_backdate_days` и `risk_absences_threshold` были захардкожены; `requires_title` не проверялся; веб не показывал `unmarked` и не проверял `author_id`).
- **Изменения:** `SyncUnmarked` в `reports/service.go`, возврат ID существующего отчёта при `409`, чтение `institution_settings`, зона `time.FixedZone("Asia/Ashgabat", 5*3600)`, проверка `requires_title`, обновление `ReportDetailPage.vue` и `CreateReportDialog.vue`.
- **Тесты (`testdb.New`):** дописывание `unmarked` в `reports/service_test.go`, проверка запрета правки чужого черновика, 409 с ID, `requires_title`, а также `analytics/service_test.go`.

### Задача 6 — Безопасность: лимит входа 10/мин, принудительная смена пароля, user-bound `Idempotency-Key` и права маршрутов
- **Покрывает замечания:** ПД §7, §8 (нет лимита 10/мин на `/auth/login`; `must_change_password` не принуждается; `Idempotency-Key` не привязан к пользователю; роутер веба не проверяет `meta.permission`).
- **Изменения:** `loginLimiter` (10/мин по IP и логину) в `api/server.go`, принудительный сброс `must_change_password` только на self-смене, включение субъекта пользователя в `hashRequest` в `idempotency/middleware.go`, не закрываемый `UiDialog` (`dismissible`), `ChangePasswordDialog.vue` в `App.vue`, guard маршрутов по `meta.permission` в `web/src/app/router/index.ts`.
- **Тесты (`testdb.New` + Vitest):** `auth/service_test.go`, `users/service_test.go`, `api/security_test.go`, расширение `idempotency/middleware_test.go`, `guard.test.ts`.

### Задача 7 — Курсорная пагинация и серверные фильтры списков
- **Покрывает замечания:** ПД §7, §4.3, §4.9 (`next_cursor` игнорировался, фильтры по факультету/группе/датам и сортировка не передавались, даты выводились сырым ISO, `skipped_ids` не показывались).
- **Изменения:** перенос и проверка `ListFiltered` / `ListPaginated` для `students`, `reports`, `audit`, курсоры на фронте, формат дат и уведомление о `skipped_ids` в `ReportsPage.vue`.
- **Тесты (`testdb.New`):** проверка пагинации (`has_more`, `next_cursor`) и фильтров.

### Задача 8 — ADR 0016, полная проверка, независимая ревизия и честный `STATUS.md`
- **Изменения:** ADR 0016 (самописный HS256 JWT и env bootstrap), полный прогон всех проверок (Go, Web, Contract), независимый отчёт ревизии в `docs/reviews/2026-12-03-remediation-review.md`, обновление `docs/STATUS.md` (без преждевременной пометки «проверено» до прохождения CI на GitHub), пересборка и проверка локальных контейнеров `unitrack-api` и `unitrack-web`.
