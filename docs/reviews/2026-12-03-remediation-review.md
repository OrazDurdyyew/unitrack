# Независимая ревизия исправлений замечаний по этапам 1–6

Дата: 2026-12-04. Основание: план `docs/superpowers/plans/2026-12-03-stage-1-6-remediation.md` и исходная ревизия `docs/reviews/2026-12-01-review-stages-1-6.md` (коммит `c4214d3`).
Проверяемый диапазон коммитов на ветке `main`: `76e9228..fdfaba7` (дополнительно ADR 0016 и настоящая ревизия).

---

## 1. Выполнение процессных требований (`CLAUDE.md`)

1. **Зелёный базовый CI до новой работы:** коммит `76e9228` привёл в порядок `backend/go.sum` (`go mod tidy -diff` пустой), форматирование (`gofmt -l .` пустой), убрал динамическую сборку SQL в `notifications/service.go` (`gosec`), а также установлены локальные git-хуки `lefthook` (`pre-commit`, `commit-msg`, `pre-push`).
2. **План до кода:** зафиксирован `docs/superpowers/plans/2026-12-03-stage-1-6-remediation.md` (коммит `b78a66a`).
3. **Атомарность коммитов и «контракт сначала» (ADR 0002):**
   - Каждая задача плана оформлена отдельным коммитом на русском в инфинитиве.
   - Изменения OpenAPI (`api/paths/reports.yaml`, `api/paths/analytics.yaml`, `api/paths/changerequests.yaml`) вынесены в отдельные коммиты `api:` (`b14dabb`, `7ad75d1`) с перегенерацией `api/openapi.bundle.yaml`, `backend/internal/api/gen/api.gen.go` и `web/src/shared/api/schema.d.ts` до прикладного кода.
4. **Зафиксированные ADR отступления:** ADR 0014 (единая роль `admin` без `super_admin`), ADR 0015 (настройки вуза) и ADR 0016 (`docs/decisions/0016-stdlib-hs256-jwt-and-bootstrap-env.md` — самописный HS256 JWT на stdlib и bootstrap первого администратора через `UNITRACK_BOOTSTRAP_*`).

---

## 2. Таблица закрытия критических замечаний ревизии `2026-12-01`

| Замечание ревизии `2026-12-01` | Решение и коммит | Проверка тестами |
|---|---|---|
| Нет проверки `ScopeForRole` / `faculty_id` в обработчиках; преподаватель видит весь институт; назначение куратора без `curators:assign` и проверки роли; неатомарный перевод студента; декан видит весь аудит | `8a4a62b`: `api/scope.go`, проверки области в `handlers_{core,crud,workflow,import}.go`, проверка `PermCuratorsAssign` и роли `teacher`, снятие куратора, транзакционный перевод студента в `students/service.go`, фильтр факультета в `audit/service.go`, сохранение `device_info` из `User-Agent` | `api/scope_test.go`, `structure/service_test.go`, `students/service_test.go` (PostgreSQL `testdb.New`) |
| Телефон студента отдавался всем с `students:read` (ПД §4.1) | `8a4a62b`: `mapStudentScoped` обнуляет `Phone` при отсутствии группы в области доступа (кроме куратора своих групп, деканата своего факультета и ректората) | `api/scope_test.go` |
| История правок отчёта без поля/старого/нового значения (`diff_json`); правки строк и создание отчёта не писались в `audit_log` | `b14dabb` (`api:`), `c745f4b`: `HistoryDiffItem` и `diff_json` в `reports/service.go` / `reports/queries.go`, `OldValueText` / `NewValueText` и `DeviceInfo` в `audit`, вызовы `recordAudit` в `CreateReport`/`UpdateReportItems`, отображение diff в `ReportDetailPage.vue` (`ru.json`, `tk.json`) | `reports/service_test.go`, Vitest + Vite build |
| Сервер принимал `absent` без причины, неактивные причины и «Другое» без комментария (ТЗ §4, §4.1) | `623a07d`: `validateItemPatches` / `validatePatches` в `reports/service.go` и `changerequests/service.go`, маппинг `ErrValidation` → HTTP 400 | `reports/service_test.go`, `changerequests/service_test.go` |
| Стадия запроса фиксировалась при подаче; видимость не ограничена; утверждающий не видел состав правок; автор не уведомлялся о решении; уведомления шли всем деканам; баг 7д/3д напоминаний | `7ad75d1` (`api:`), `4f7b16f`: пересчёт `target_stage` по `reports.status FOR UPDATE`, фильтр видимости в `changerequests/queries.go` (`vice_dean`, `dean`, `teacher`), гидратация `changes`, адресные уведомления декану и автору, раздельные `reminded_3d_at`/`reminded_7d_at` в `notifications/service.go`, состав правок в `ChangeRequestsPage.vue` и вкладка в `ReportDetailPage.vue` | `changerequests/service_test.go`, `notifications/service_test.go` |
| Не работало дописывание `unmarked` (ADR 0010); `409` не возвращал ID (ADR 0011); UTC вместо `Asia/Ashgabat`; захардкожены пороги; `requires_title` не проверялся; веб не показывал `unmarked` и `author_id` | `dd2b954`: `SyncUnmarked`, `AlreadyExistsError` → `409` с ID в `detail`, `institution_settings` (`max_backdate_days`, `risk_absences_threshold`), `time.FixedZone("Asia/Ashgabat", 5*3600)`, проверка `requires_title`, `ReportDetailPage.vue` (`unmarked` первыми, блокировка отправки/утверждения, проверка `author_id`), `CreateReportDialog.vue` (`title`, переход к существующему отчёту) | `reports/service_test.go`, `analytics/service_test.go` |
| Нет лимита 10/мин на `/auth/login`; нет самостоятельной смены и принуждения `must_change_password`; `Idempotency-Key` не привязан к пользователю; роутер веба не проверял `meta.permission` | `ada9d93`: `loginLimiter` (10/мин по IP и нормализованному логину → `429` + `Retry-After`), сброс `must_change_password` только при self-смене, `claims.Subject` в `idempotency/middleware.go`, блокирующий `ChangePasswordDialog.vue` в `App.vue`, guard маршрутов `meta.permission` в `router/index.ts` | `auth/service_test.go`, `users/service_test.go`, `api/security_test.go`, `idempotency/middleware_test.go`, `web/src/app/router/guard.test.ts` |
| Игнорировались `cursor`, фильтры и не возвращался `next_cursor`; сырой ISO даты в таблице отчётов; не отображались `skipped_ids` | `fdfaba7`: `ListFiltered` / `ListScopedPaginated` для `students`, `reports`, `audit`, 403 на кросс-факультетские фильтры, курсорная пагинация и фильтры на вебе (`StudentsPage.vue`, `ReportsPage.vue`, `AuditLogPanel.vue`), `formatAshgabatDate`, уведомление о `skipped_ids`, колонки `device_info` и значений в аудите | `students/service_test.go`, `reports/service_test.go`, `api/pagination_test.go` |

---

## 3. Результаты локальных проверок (2026-12-04)

Все перечисленные ниже команды выполнены после последнего кодового коммита (`fdfaba7`) и добавления ADR 0016 (`docs/decisions/`):

- **Backend (контейнер `golang:1.26-alpine`, `TESTDB_URL` на PostgreSQL 17 в `unitrack-net`):**
  - `gofmt -l .` — пустой вывод (код 0).
  - `go mod tidy -diff` — пустой вывод (код 0).
  - `go vet ./...` — код 0.
  - `go test -count=1 ./...` — код 0; зелёные все пакеты с тестами: `analytics`, `api` (`scope_test`, `security_test`, `pagination_test`), `auth`, `changerequests`, `health`, `imports`, `notifications`, `platform/{auth,config,db,idempotency,ratelimit}`, `reports`, `structure`, `students`, `users`.
  - Пакеты без тест-файлов (`[no test files]`): `cmd/api`, `internal/api/gen`, `internal/audit` (проверяется через `api`), `internal/calendar`, `internal/platform/httpserver`, `internal/platform/testdb`, `internal/reasons`, `internal/settings`.
- **Дизайн-токены, контракт OpenAPI и Web:**
  - `node design/build-tokens.mjs` и `node --test design/build-tokens.test.mjs design/tokens.test.mjs` — 5/5 тестов пройдено (код 0).
  - `pnpm --dir web exec redocly lint ../api/openapi.yaml` — валидно (2 pre-existing warning по 4XX на `/health` и `/ready`).
  - `pnpm --dir web exec redocly bundle ...`, `pnpm --dir web run gen:api`, `git diff --exit-code -- web/src/shared/ui/tokens.css api/openapi.bundle.yaml backend/internal/api/gen web/src/shared/api/schema.d.ts` — расхождений нет (код 0).
  - `pnpm --dir web run lint` (`vue-tsc`, `eslint`, `stylelint`, `prettier --check`) — 0 ошибок (3 pre-existing warning `vue/one-component-per-file` в `access.test.ts`).
  - `pnpm --dir web run test` — 10 файлов, 28/28 тестов пройдено.
  - `pnpm --dir web run build` — успешная production-сборка (`dist/`).

### Ограничения локальной проверки

- `golangci-lint` и `go test -race` локально не запускались (офлайн-контейнер `golang:1.26-alpine` без `gcc` и бинарника `golangci-lint`). Требования линтера (`gosec`, `errcheck`, `exhaustive`, `gofmt`, порядок импортов) контролировались вручную при каждом изменении; окончательное подтверждение `golangci-lint` и `-race` остаётся за GitHub Actions CI после `git push`.

---

## 4. Что осознанно отложено за рамки плана исправлений

Следующая функциональность этапов 4–6 не смешивалась с исправлением замечаний (согласно п. 4 плана `2026-12-03-stage-1-6-remediation.md`) и сохранена локально на ветке `wip/features-backup` (коммит `a18de00`) для последующих отдельных планов по этапам:

1. Вечерняя проверка общежитий («Вечерняя проверка сегодня» и поля общежития/комнаты в карточке студента на вебе).
2. UI учебного календаря и расчёта ожидаемых отчётов / просрочки по `due_time`.
3. Массовый перевод групп и студентов на новый учебный год (rollover, каскад `graduated`).
4. Расширенные сводки ПД §4.7 (динамика, топ причин, карточка студента с историей посещаемости, сводка «Другое», сравнение) и главный экран ректората/декана (`HomePage.vue`).
5. Контрактные эндпоинты и реализация настоящего `.xlsx` импорта/экспорта (три шаблона: студенты, группы с кураторами, пользователи с временными паролями) вместо временного CSV-маршрута.
6. Долгосрочный рефакторинг: перенос SQL в `sqlc` (ADR 0003), декомпозиция длинных Vue-компонентов (>200 строк), E2E Playwright-тесты, вынос словарей имён из `localizer`.
