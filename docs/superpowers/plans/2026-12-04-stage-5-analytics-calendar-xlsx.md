# План этапа 5 — Учебный календарь UI, расширенная аналитика §4.7, карточка студента и `.xlsx` импорт/экспорт

Дата: 2026-12-04. Основание: ПД §4.6, §4.7, §4.9, замечания ревизии `docs/reviews/2026-12-01-review-stages-1-6.md` и зелёный CI этапа 4 (`910ad74`).

## Правила выполнения этапа

1. Один атомарный коммит на одну задачу (префиксы `feat|fix|api|docs`, инфинитив на русском, без строк атрибуции).
2. Расширения контракта OpenAPI (аналитика §4.7 + история студента и шаблоны/импорт `.xlsx`) оформляются отдельными коммитами `api:` с перегенерацией `api/openapi.bundle.yaml`, `backend/internal/api/gen/api.gen.go` и `web/src/shared/api/schema.d.ts` до прикладного кода (ADR 0002).
3. Новая серверная логика (учебный календарь, расширенная аналитика, дисциплина сдачи по `due_time`, история студента, генерация/разбор `.xlsx` и права при импорте) покрывается тестами на реальной PostgreSQL (`testdb.New`) и модульными тестами.
4. Строго соблюдаются ограничения безопасности ПД §4.1–§4.2: область видимости `ScopeForRole` / `faculty_id` в новой аналитике и истории студента, проверка `PermCuratorsAssign` и `RoleTeacher` при импорте групп, проверка `CanManageRole` при импорте пользователей.
5. В конце этапа — полная проверка (`gofmt`, `go mod tidy -diff`, `go vet`, `go test -count=1 ./...`, `design`, `redocly lint`, чистота diff, `web:lint`, `web:test`, `web:build`), независимый отчёт ревизии в `docs/reviews/2026-12-04-stage-5-review.md` и честное обновление `docs/STATUS.md`.

---

## Задачи этапа 5

### Задача 0 (`docs:`) — Зафиксировать прохождение CI этапа 4 и план этапа 5
- Перевести этап 4 в `docs/STATUS.md` в статус **«проверено»** по результатам зелёных workflow `backend #7`, `web #6` и `contract #9` (`910ad74`).
- Зафиксировать настоящий план в `docs/superpowers/plans/2026-12-04-stage-5-analytics-calendar-xlsx.md`.

### Задача 1 (`feat:`) — Интерфейс учебного календаря (`CalendarTab.vue`) и тесты `calendar`
- **Бэкенд:** интеграционный тест `backend/internal/calendar/service_test.go` (`testdb.New`) для `UpsertDay`, `ListRange` (`ErrInvalidRange`) и `DeleteDay` (`ErrNotFound`).
- **Веб:**
  - `web/src/entities/structure/*` — запросы и мутации учебного календаря (`GET /academic-calendar`, `POST /academic-calendar/days`, `DELETE /academic-calendar/days/{date}`).
  - `web/src/pages/settings/CalendarTab.vue` + `SettingsPage.vue` — вкладка «Учебный календарь» с переключением месяца, подсветкой выходных/сессий/праздников и диалогом переопределения/сброса дня под `can('calendar:write')`.
  - Переводы `ru.json` / `tk.json`.

### Задача 2a (`api:`) — Контракт OpenAPI для расширенной аналитики, дисциплины, экспорта `.xlsx` и истории студента (ADR 0002)
- Расширить `TodayAnalyticsResponse` (`is_working_day`, `day_type`), добавить операции `/analytics/dynamics`, `/analytics/reasons`, `/analytics/discipline`, `/analytics/export.xlsx` в `api/paths/analytics.yaml` и `/students/{id}/attendance` в `api/paths/students.yaml` и `api/openapi.yaml`.
- Перегенерировать `api/openapi.bundle.yaml`, `backend/internal/api/gen/api.gen.go` и `web/src/shared/api/schema.d.ts`.

### Задача 2b (`feat:`) — Расширенная аналитика §4.7, дисциплина по `due_time`, экспорт `.xlsx`, карточка студента и тесты
- **Бэкенд:**
  - `backend/internal/imports/xlsx.go` + `xlsx_test.go` — генератор и парсер `.xlsx` на stdlib (`archive/zip`, `encoding/xml`, ограничение чтения `io.LimitReader`).
  - `backend/internal/analytics/service.go` + `service_test.go` — учёт `academic_calendar` и расписания `report_types` в `Today`, методы `Dynamics`, `ReasonsBreakdown` (включая `other_comments`), `Discipline` (просрочки по `due_time` в `Asia/Ashgabat`) и `StudentAttendanceHistory` с сохранением фильтра `groupIDs`.
  - `backend/internal/api/handlers_core.go` + `handlers_analytics_ext.go` + `analytics_ext_test.go` — обработчики новых операций со строгой проверкой области доступа и аудитом просмотра карточки студента.
- **Веб:**
  - `downloadBinary` и `postFormData` в `web/src/shared/api/client.ts`.
  - `DynamicsReasonsPanel.vue`, `DisciplinePanel.vue`, обновление `AnalyticsPage.vue` и `RiskStudentsPanel.vue` (вкладки динамики/причин и дисциплины, экспорт `.xlsx`, ссылки на студентов).
  - Страница карточки студента `web/src/pages/student-detail/StudentDetailPage.vue`, маршрут `/students/:id` и ссылки из `StudentsPage.vue`.

### Задача 3a (`api:`) — Контракт OpenAPI для шаблонов и двухэтапного импорта `.xlsx` (ADR 0002)
- Создать `api/paths/imports.yaml` (`/imports/templates/{kind}`, `/imports/{kind}/preview`, `/imports/{kind}/apply` для `students`, `groups`, `users`) и подключить в `api/openapi.yaml`.
- Перегенерировать `api/openapi.bundle.yaml`, `backend/internal/api/gen/api.gen.go` и `web/src/shared/api/schema.d.ts`.

### Задача 3b (`feat:`) — Импорт и шаблоны `.xlsx` для студентов, групп и пользователей + тесты
- **Бэкенд:** расширение `backend/internal/imports/source.go` + тесты; перевод `handlers_import.go` на методы OpenAPI `ServerInterface` без дублирующих raw-маршрутов импорта, с проверками `PermCuratorsAssign`/`RoleTeacher` для групп и `CanManageRole` для пользователей; интеграционные тесты `backend/internal/api/import_test.go`.
- **Веб:** универсальный `ImportStudentsDialog.vue` (`kind`: `students` / `groups` / `users`), кнопки импорта на `GroupsPage.vue` и `UsersPage.vue`, переводы `ru.json` / `tk.json`.

### Задача 4 (`docs:`) — Полная проверка, ревизия этапа 5 и обновление контейнеров
- Полный прогон проверок Go, Design, OpenAPI и Web.
- Запись отчёта `docs/reviews/2026-12-04-stage-5-review.md` и честное обновление `docs/STATUS.md`.
- Пересборка `backend/bin/api-linux` и проверка `http://localhost:8090/api/v1/{health,ready}`.
