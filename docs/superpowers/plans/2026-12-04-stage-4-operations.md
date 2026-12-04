# План этапа 4 — Структура, общежития, главная панель и учебный год

Дата: 2026-12-04. Основание: ПД §4.1–§4.3, §4.7, §4.9, замечания ревизии `docs/reviews/2026-12-01-review-stages-1-6.md` и зелёный CI исправлений (`2a9b5ce`).

## Правила выполнения этапа

1. Один атомарный коммит на одну задачу (префиксы `feat|fix|api|docs`, инфинитив на русском, без строк атрибуции).
2. Расширение контракта OpenAPI (перевод на новый учебный год) оформляется отдельным коммитом `api:` с перегенерацией `api/openapi.bundle.yaml`, `backend/internal/api/gen/api.gen.go` и `web/src/shared/api/schema.d.ts` (ADR 0002).
3. Новая серверная логика (поля общежития при обновлении студента, перевод на новый учебный год и каскад выпуска) покрывается интеграционными тестами на реальной PostgreSQL (`testdb.New`).
4. Строго соблюдаются ограничения ПД §4.1 и §4.2: никакого физического удаления факультетов (только деактивация через `PATCH /faculties/{id}`), назначение кураторов защищено правом `curators:assign`.
5. В конце этапа — полная проверка (`gofmt`, `go mod tidy -diff`, `go vet`, `go test -count=1 ./...`, `design`, `redocly lint`, чистота diff, `web:lint`, `web:test`, `web:build`), независимый отчёт ревизии в `docs/reviews/2026-12-04-stage-4-review.md` и честное обновление `docs/STATUS.md`.

---

## Задачи этапа 4

### Задача 0 (`docs:`) — Зафиксировать прохождение CI ревизии и план этапа 4
- Перевести исправление замечаний ревизии этапов 1–6 в `docs/STATUS.md` в статус **«проверено»** по результатам зелёных workflow `backend #6` (`2a9b5ce`), `contract #8` (`2a9b5ce`) и `web #5` (`3c47df9`).
- Зафиксировать настоящий план в `docs/superpowers/plans/2026-12-04-stage-4-operations.md`.

### Задача 1 (`feat:`) — Вкладка факультетов, назначение куратора и редактирование пользователей
- **Веб:**
  - `web/src/entities/structure/*` — метод `updateFaculty` (`PATCH /faculties/{id}`) и `useUpdateFacultyMutation` (без физического удаления).
  - `web/src/pages/settings/FacultiesTab.vue` + `SettingsPage.vue` — вкладка «Факультеты» с созданием, изменением кода/названия и мягкой активацией/деактивацией под `can('structure:write')`.
  - `web/src/features/edit-group/EditGroupDialog.vue` и `CreateGroupDialog.vue` — выбор куратора (`role === 'teacher'`) только при наличии `can('curators:assign')` и возможность снятия куратора (`curator_id: null`).
  - `web/src/features/handover-user/EditUserDialog.vue` + `UsersPage.vue` — редактирование ФИО, роли и факультета сотрудника.
  - Переводы `ru.json` / `tk.json`.

### Задача 2 (`feat:`) — Поля общежития студента и экран «Вечерняя проверка сегодня»
- **Бэкенд:**
  - `backend/internal/students/service.go` (`UpdateInput`, `Update`) — поддержка установки, изменения и явного сброса `dormitory_id` и `dormitory_room` (`ClearDormitory`).
  - `backend/internal/api/handlers_crud.go` (`UpdateStudent`) — разбор явного `null` у `dormitory_id` в JSON с сохранением проверок области доступа.
  - Тест на реальной PostgreSQL в `backend/internal/students/service_test.go`.
- **Веб:**
  - `CreateStudentDialog.vue`, `EditStudentDialog.vue` — выбор общежития и номера комнаты (или снятие с общежития).
  - `web/src/pages/dormitory-check/DormitoryCheckPage.vue` — экран вечерней проверки проживающих по общежитиям и группам с переходом к отчёту за сегодня (включая обработку `409 report_exists:<id>`).
  - Маршрут `/dormitory-check` (`meta.permission: 'reports:read'`) и пункт навигации в `AppShell.vue`; переводы `ru.json` / `tk.json`.

### Задача 3 (`feat:`) — Оперативная главная страница (`HomePage.vue`)
- Заменить заглушку главной страницы на оперативную сводку по правам пользователя: приветствие (`pages.home.welcome`), быстрые действия (создание отчёта, переход к отчётам и вечерней проверке), KPI за сегодня (`useTodayAnalyticsQuery` при `analytics:read`), последние отчёты за период (`useReportsPageQuery` при `reports:read` с `formatAshgabatDate`) и статус сервера (`useHealthQuery`).
- Обновить `web/src/pages/home/HomePage.test.ts` и `ru.json` / `tk.json`.

### Задача 4a (`api:`) — Контракт перевода на новый учебный год (ADR 0002)
- Добавить `POST /academic-years/rollover` (`operationId: rolloverAcademicYear`, `IdempotencyKeyHeader`, `RolloverAcademicYearRequest`, `RolloverAcademicYearResponse`) в `api/openapi.yaml` и `api/paths/structure.yaml`.
- Перегенерировать `api/openapi.bundle.yaml`, `backend/internal/api/gen/api.gen.go` и `web/src/shared/api/schema.d.ts`.

### Задача 4b (`feat:`) — Реализация перевода на новый учебный год и тесты
- **Бэкенд:** транзакционный `RolloverAcademicYear` в `backend/internal/structure/service.go` (переключение текущего года, повышение курсов активных групп с обновлением названия и `group_name_history`, выпуск старших курсов `graduated` с каскадом на студентов `studying`), обработчик `RolloverAcademicYear` (`PermCalendarWrite`, аудит `s.recordAudit`) в `handlers_crud.go`.
- **Тесты (`testdb.New`):** `backend/internal/structure/service_test.go` и проверка HTTP прав/ответа в `backend/internal/api/`.
- **Веб:** `useRolloverAcademicYearMutation` в `entities/structure`, диалог перевода на вкладке «Учебные годы» в `SettingsPage.vue`, переводы `ru.json` / `tk.json`.

### Задача 5 (`docs:`) — Полная проверка, ревизия этапа 4 и обновление контейнеров
- Полный прогон проверок Go, Design, OpenAPI и Web.
- Запись отчёта `docs/reviews/2026-12-04-stage-4-review.md` и честное обновление `docs/STATUS.md`.
- Пересборка локального бинарника `backend/bin/api-linux` и проверка `http://localhost:8090/api/v1/{health,ready}`.
