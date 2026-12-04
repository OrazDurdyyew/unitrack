# Независимая ревизия этапа 5 — Учебный календарь, аналитика §4.7, карточка студента и `.xlsx` импорт/экспорт

Дата: 2026-12-04. Основание: план `docs/superpowers/plans/2026-12-04-stage-5-analytics-calendar-xlsx.md` и проектный документ §4.6, §4.7, §4.9.
Проверяемый диапазон коммитов на ветке `main`: `35b0a47..5c98fba`.

---

## 1. Выполнение процессных требований (`CLAUDE.md`)

1. **База перед этапом:** этап 4 подтверждён зелёным GitHub Actions CI (`backend #7`, `web #6`, `contract #9` на `910ad74`) и зафиксирован в `docs/STATUS.md` (`35b0a47`).
2. **План до кода:** план этапа зафиксирован до реализации в `docs/superpowers/plans/2026-12-04-stage-5-analytics-calendar-xlsx.md` (`35b0a47`).
3. **Атомарность коммитов:** каждая задача плана выполнена отдельным коммитом на русском языке в инфинитиве без строк атрибуции (`35b0a47`, `0ef375f`, `0f45995`, `8979098`, `75e877a`, `5c98fba`).
4. **Контракт сначала (ADR 0002):** расширения OpenAPI вынесены в отдельные коммиты `api:` (`0f45995` для аналитики и истории посещаемости студента, `75e877a` для шаблонов и двухэтапного импорта `.xlsx`) с перегенерацией `api/openapi.bundle.yaml`, `backend/internal/api/gen/api.gen.go` и `web/src/shared/api/schema.d.ts` до прикладного кода.
5. **Честность `docs/STATUS.md`:** этап 5 отмечен как выполненный локально с ожиданием подтверждения GitHub Actions CI (`golangci-lint`, `go test -race`) после `git push`, а не как «проверено».

---

## 2. Таблица соответствия задачам плана

| Задача плана | Коммит | Реализовано | Проверка тестами и проверками |
|---|---|---|---|
| Задача 0: план и статус этапа 4 | `35b0a47` | Этап 4 переведён в «Сделано (проверено)», добавлен `docs/superpowers/plans/2026-12-04-stage-5-analytics-calendar-xlsx.md` | Сверка с GitHub Actions (`backend #7`, `web #6`, `contract #9`) |
| Задача 1: интерфейс учебного календаря и тесты | `0ef375f` | `TestCalendar_UpsertListAndDelete` (`internal/calendar/service_test.go`, `testdb.New`); API/хуки календаря в `entities/structure`; `CalendarTab.vue` + интеграция в `SettingsPage.vue`; переводы `ru.json` / `tk.json` | `go test -count=1 ./internal/calendar`, `web:lint`, `vitest` (29/29), `vite build` |
| Задача 2a: контракт расширенной аналитики и истории студента | `0f45995` | `is_working_day`/`day_type` в `TodayAnalyticsResponse`; `/analytics/{dynamics,reasons,discipline,export.xlsx}` в `api/paths/analytics.yaml` и `/students/{id}/attendance` в `api/paths/students.yaml`; перегенерация `openapi.bundle.yaml`, `api.gen.go`, `schema.d.ts` | `redocly lint`, `redocly bundle`, `go generate`, `go vet ./...`, `vue-tsc`, `vitest` (29/29) |
| Задача 2b: расширенная аналитика §4.7, дисциплина, экспорт `.xlsx`, карточка студента | `8979098` | `backend/internal/imports/xlsx.go` (stdlib ZIP/XML с `io.LimitReader`); учёт `academic_calendar` и `report_types` в `analytics/service.go` (`Today` с сохранением фильтра `groupIDs`, `Dynamics`, `ReasonsBreakdown`, `Discipline` по `due_time` в `Asia/Ashgabat`, `StudentAttendanceHistory`); `handlers_analytics_ext.go` со строгим `resolveAnalyticsScope`, экспортом `.xlsx` и аудитом просмотра студента; `DynamicsReasonsPanel.vue`, `DisciplinePanel.vue`, `AnalyticsPage.vue`, `RiskStudentsPanel.vue`, `StudentDetailPage.vue`, маршрут `/students/:id` и ссылки из `StudentsPage.vue` | `TestWriteAndReadXLSX_RoundTrip`, `TestAnalytics_ExtendedDynamicsReasonsDisciplineCalendarAndHistory`, `TestHTTP_ExtendedAnalyticsScopeExportAndStudentHistory`, `web:lint`, `vitest` (29/29), `vite build` |
| Задача 3a: контракт шаблонов и импорта `.xlsx` | `75e877a` | Создан `api/paths/imports.yaml` (`/imports/templates/{kind}`, `/imports/{kind}/preview`, `/imports/{kind}/apply` для `ImportKind: students, groups, users`); перегенерация `openapi.bundle.yaml`, `api.gen.go`, `schema.d.ts` | `redocly lint`, `redocly bundle`, `go generate`, `go vet ./...`, `vue-tsc` |
| Задача 3b: реализация шаблонов и импорта `.xlsx` | `5c98fba` | Расширен `backend/internal/imports/source.go` (`ParseTable`, `ParseStudentRows`, `ParseGroupRows`, `ParseUserRows`, `TemplateXLSX`); `handlers_import.go` переведён на OpenAPI `ServerInterface` (удалены дублирующие raw-маршруты, добавлен `io.LimitReader(file, 16<<20)`, проверки `PermCuratorsAssign` и активного `RoleTeacher` на кураторе группы, `CanManageRole` и `MustChangePassword: true` на пользователях); `ImportStudentsDialog.vue` с `kind` в `StudentsPage.vue`, `GroupsPage.vue`, `UsersPage.vue`; переводы `ru.json` / `tk.json` | `TestParseTable_SemicolonCSVAndValidators`, `TestTemplateXLSX_AllKinds`, `TestHTTP_ImportsXLSXTemplatesStudentsGroupsAndUsers`, `web:lint`, `vitest` (29/29), `vite build` |

---

## 3. Результаты локальных проверок после последнего кодового коммита (`5c98fba`)

- **Backend (`golang:1.26-alpine` в сети `unitrack-net`, `TESTDB_URL` на PostgreSQL 17):**
  - `gofmt -l .` — пустой вывод (код 0).
  - `go mod tidy -diff` — пустой вывод (код 0).
  - `go vet ./...` — код 0.
  - `go test -count=1 ./...` — код 0; зелёные все 17 пакетов с тестами: `analytics`, `api`, `auth`, `calendar`, `changerequests`, `health`, `imports`, `notifications`, `platform/{auth,config,db,idempotency,ratelimit}`, `reports`, `structure`, `students`, `users`.
  - Пакеты без тест-файлов (`[no test files]`): `cmd/api`, `internal/api/gen`, `internal/audit`, `internal/platform/httpserver`, `internal/platform/testdb`, `internal/reasons`, `internal/settings`.
- **Дизайн-токены, OpenAPI-контракт и Web:**
  - `node design/build-tokens.mjs` и `node --test design/build-tokens.test.mjs design/tokens.test.mjs` — 5/5 тестов пройдено (код 0).
  - `pnpm --dir web exec redocly lint ../api/openapi.yaml` — валидно (2 pre-existing warning по 4XX на `/health` и `/ready` + 2 warning `no-ambiguous-paths` для `/imports/templates/{kind}` и `/imports/{kind}/{preview,apply}`).
  - `pnpm --dir web exec redocly bundle ...`, `pnpm --dir web run gen:api`, `git diff --exit-code -- web/src/shared/ui/tokens.css api/openapi.bundle.yaml backend/internal/api/gen web/src/shared/api/schema.d.ts` — расхождений нет (код 0).
  - `pnpm --dir web run lint` (`vue-tsc`, `eslint`, `stylelint`, `prettier --check`) — 0 ошибок (3 pre-existing warning `vue/one-component-per-file` в `access.test.ts`).
  - `pnpm --dir web run test` — 10 файлов, 29/29 тестов пройдено.
  - `pnpm --dir web run build` — успешная production-сборка (`dist/`).

### Ограничения локальной проверки

- `golangci-lint` и `go test -race` локально не запускались (офлайн-контейнер `golang:1.26-alpine` без `gcc` и бинарника `golangci-lint`). Окончательное подтверждение `golangci-lint`, `go test -race` и `docker build` остаётся за GitHub Actions CI после `git push`.

---

## 4. Что остаётся в техническом долге (Этап 6+)

Ветка `wip/features-backup` (`a18de00`, локальная) оставлена нетронутой. Дальнейшие задачи относятся к этапу 6 / техническому долгу:
1. `sqlc` для SQL-запросов (ADR 0003).
2. Прямые тест-файлы для оставшихся сервисов (`audit`, `reasons`, `settings`), Playwright E2E-сценарии и декомпозиция крупных Vue-компонентов.
