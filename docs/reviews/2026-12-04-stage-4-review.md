# Независимая ревизия этапа 4 — Структура, общежития, главная панель и учебный год

Дата: 2026-12-04. Основание: план `docs/superpowers/plans/2026-12-04-stage-4-operations.md` и проектный документ §4.1–§4.3, §4.7, §4.9.
Проверяемый диапазон коммитов на ветке `main`: `140ff8d..4fd4ffa`.

---

## 1. Выполнение процессных требований (`CLAUDE.md`)

1. **База перед этапом:** исправления ревизии этапов 1–6 подтверждены зелёным GitHub Actions CI (`backend #6` на `2a9b5ce`, `contract #8` на `2a9b5ce`, `web #5` на `3c47df9`) и зафиксированы в `docs/STATUS.md` (`140ff8d`).
2. **План до кода:** план этапа зафиксирован до реализации в `docs/superpowers/plans/2026-12-04-stage-4-operations.md` (`140ff8d`).
3. **Атомарность коммитов:** каждая задача плана выполнена отдельным коммитом на русском языке в инфинитиве без строк атрибуции (`140ff8d`, `0c74506`, `0601e22`, `a5a3a87`, `f80bde3`, `4fd4ffa`).
4. **Контракт сначала (ADR 0002):** расширение OpenAPI для перевода на новый учебный год (`POST /academic-years/rollover`) оформлено отдельным коммитом `api:` (`f80bde3`) с перегенерацией `api/openapi.bundle.yaml`, `backend/internal/api/gen/api.gen.go` и `web/src/shared/api/schema.d.ts` до прикладной реализации (`4fd4ffa`).
5. **Честность `docs/STATUS.md`:** этап 4 отмечен как выполненный локально с ожиданием подтверждения GitHub Actions CI (`golangci-lint`, `go test -race`) после `git push`, а не как «проверено».

---

## 2. Таблица соответствия задачам плана

| Задача плана | Коммит | Реализовано | Проверка тестами и проверками |
|---|---|---|---|
| Задача 0: план и статус ревизии | `140ff8d` | Обновлён `docs/STATUS.md`, добавлен `docs/superpowers/plans/2026-12-04-stage-4-operations.md` | Сверка с GitHub Actions (`backend #6`, `contract #8`, `web #5`) |
| Задача 1: факультеты, кураторы, редактирование пользователей | `0c74506` | `updateFaculty` / `useUpdateFacultyMutation` (без физического удаления, мягкая деактивация через `PATCH /faculties/{id}`); `FacultiesTab.vue` в `SettingsPage.vue` под `can('structure:write')`; выбор активного `teacher`-куратора и снятие куратора в `CreateGroupDialog.vue` / `EditGroupDialog.vue` под `can('curators:assign')`; `EditUserDialog.vue` в `UsersPage.vue`; переводы `ru.json` / `tk.json` | `pnpm --dir web run lint`, `vitest` (28/28 на момент коммита), `vite build` |
| Задача 2: общежития студентов и экран вечерней проверки | `0601e22` | `DormitoryID`, `ClearDormitory`, `DormitoryRoom` в `backend/internal/students/service.go` и `UpdateStudent` в `handlers_crud.go`; выбор/снятие общежития и комнаты в `CreateStudentDialog.vue` / `EditStudentDialog.vue`; страница `DormitoryCheckPage.vue` и маршрут `/dormitory-check` (`meta.permission: 'reports:read'`) с навигацией в `AppShell.vue`; переводы `ru.json` / `tk.json` | `TestService_UpdateDormitorySetChangeAndClear` (`internal/students`, реальная PostgreSQL `testdb.New`), `internal/api`, `web:lint`, `vitest`, `vite build` |
| Задача 3: оперативная главная страница | `a5a3a87` | Оперативная панель в `HomePage.vue` с учётом прав (`analytics:read`, `reports:read`), условный `enabled` в `useTodayAnalyticsQuery` и `useReportsPageQuery`, быстрые действия, KPI за сегодня, последние отчёты и статус сервера; переводы `ru.json` / `tk.json` | `web/src/pages/home/HomePage.test.ts` (3 теста; всего в `web` 29/29), `web:lint`, `vite build` |
| Задача 4a: контракт перевода учебного года | `f80bde3` | `POST /academic-years/rollover` (`operationId: rolloverAcademicYear`, `RolloverAcademicYearRequest`, `RolloverAcademicYearResponse`) в `api/openapi.yaml` и `api/paths/structure.yaml`; перегенерация `openapi.bundle.yaml`, `api.gen.go`, `schema.d.ts` | `redocly lint`, `redocly bundle`, `go generate`, `go vet ./...`, `vue-tsc -b --noEmit` |
| Задача 4b: перевод групп и студентов на новый учебный год | `4fd4ffa` | Транзакционный `RolloverAcademicYear` в `backend/internal/structure/service.go` (смена `is_current`, повышение курса активных групп с записью в `group_name_history`, выпуск старших курсов `graduated` с каскадом на студентов `studying` при сохранении `academic_leave`), обработчик `RolloverAcademicYear` (`PermCalendarWrite`, `s.recordAudit`) в `handlers_crud.go`; UI диалога перевода в `SettingsPage.vue` (`useRolloverAcademicYearMutation` в `entities/structure`); переводы `ru.json` / `tk.json` | `TestStructure_RolloverAcademicYear` (`internal/structure`), `TestHTTP_RolloverAcademicYearPermissionsAndSuccess` (`internal/api`), `web:lint`, `vitest` (29/29), `vite build` |

---

## 3. Результаты локальных проверок после последнего кодового коммита (`4fd4ffa`)

- **Backend (`golang:1.26-alpine` в сети `unitrack-net`, `TESTDB_URL` на PostgreSQL 17):**
  - `gofmt -l .` — пустой вывод (код 0).
  - `go mod tidy -diff` — пустой вывод (код 0).
  - `go vet ./...` — код 0.
  - `go test -count=1 ./...` — код 0; зелёные все пакеты с тестами: `analytics`, `api`, `auth`, `changerequests`, `health`, `imports`, `notifications`, `platform/{auth,config,db,idempotency,ratelimit}`, `reports`, `structure`, `students`, `users`.
  - Пакеты без тест-файлов (`[no test files]`): `cmd/api`, `internal/api/gen`, `internal/audit` (проверяется через `api`), `internal/calendar`, `internal/platform/httpserver`, `internal/platform/testdb`, `internal/reasons`, `internal/settings`.
- **Дизайн-токены, OpenAPI-контракт и Web:**
  - `node design/build-tokens.mjs` и `node --test design/build-tokens.test.mjs design/tokens.test.mjs` — 5/5 тестов пройдено (код 0).
  - `pnpm --dir web exec redocly lint ../api/openapi.yaml` — валидно (2 pre-existing warning по 4XX на `/health` и `/ready`).
  - `pnpm --dir web exec redocly bundle ...`, `pnpm --dir web run gen:api`, `git diff --exit-code -- web/src/shared/ui/tokens.css api/openapi.bundle.yaml backend/internal/api/gen web/src/shared/api/schema.d.ts` — расхождений нет (код 0).
  - `pnpm --dir web run lint` (`vue-tsc`, `eslint`, `stylelint`, `prettier --check`) — 0 ошибок (3 pre-existing warning `vue/one-component-per-file` в `access.test.ts`).
  - `pnpm --dir web run test` — 10 файлов, 29/29 тестов пройдено.
  - `pnpm --dir web run build` — успешная production-сборка (`dist/`).

### Ограничения локальной проверки

- `golangci-lint` и `go test -race` локально не запускались (офлайн-контейнер `golang:1.26-alpine` без `gcc` и бинарника `golangci-lint`). Окончательное подтверждение `golangci-lint`, `go test -race` и `docker build` остаётся за GitHub Actions CI после `git push`.

---

## 4. Что остаётся за рамками этапа 4 (`wip/features-backup` и этап 5+)

Черновики последующих этапов остаются локально на ветке `wip/features-backup` (коммит `a18de00`, не затрагивалась):
1. **Этап 5:** UI учебного календаря (`CalendarTab.vue`) и контроль просрочек по `due_time`; расширенная аналитика §4.7 (`DynamicsReasonsPanel.vue`, `DisciplinePanel.vue`, карточка студента `StudentDetailPage.vue`); настоящий `.xlsx` импорт/экспорт через OpenAPI-контракт.
2. **Этап 6 / технический долг:** `sqlc` (ADR 0003), тест-файлы для `audit`, `calendar`, `reasons`, `settings`, Playwright E2E, декомпозиция крупных Vue-компонентов.
