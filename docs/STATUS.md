# Состояние работ

Обновляется в конце каждой сессии. Дата последнего обновления: 2026-12-04.

## Сделано

- Проектный документ утверждён заказчиком 2026-11-06: `docs/superpowers/specs/2026-11-06-unitrack-design.md`.
- **Этап 0 — каркас (2026-11-06)**, план `docs/superpowers/plans/2026-11-06-stage-0-scaffold.md`, 14 задач:
  - репозиторий, `README`, `CLAUDE.md` (корневой и для `backend/`, `web/`, `infra/`), `.claude/settings.json`, хуки `lefthook`, CI-воркфлоу `backend.yml`, `web.yml`, `contract.yml`;
  - ТЗ в Markdown (`docs/spec/requirements.md`), дизайн-токены `design/tokens.json` → `web/src/shared/ui/tokens.css`, контракт OpenAPI, базовый сервер Go, Vue 3 + Vite FSD SPA и `infra/docker-compose.yml`.
- **Единая роль `admin` и универсальная настройка вуза (2026-12-02)**, ADR 0014 (`c85fdc0`), ADR 0015 (`c6b6c18`), `fix: go.mod` (`e855431`).

## В работе — исправление замечаний ревизии этапов 1–6

- **Статус верификации (честно по `CLAUDE.md`):** исправления критических замечаний ревизии `docs/reviews/2026-12-01-review-stages-1-6.md` выполнены по плану `docs/superpowers/plans/2026-12-03-stage-1-6-remediation.md`. Локальные проверки (`gofmt -l .`, `go mod tidy -diff`, `go vet ./...`, `go test -count=1 ./...`, `node --test design/*.test.mjs`, `redocly lint`, `git diff --exit-code` сгенерированных файлов, `web:lint`, `web:test` 28/28, `web:build`) и ревизия `docs/reviews/2026-12-03-remediation-review.md` зелёные; **ожидает подтверждения GitHub Actions CI (`golangci-lint`, `go test -race`) после `git push`**.
- **Коммиты плана исправлений на `main`:**
  - `76e9228` `fix: привести go.sum, форматирование и замечания линтера в порядок для CI` (установлены `lefthook`-хуки).
  - `b78a66a` `docs: добавить план исправления замечаний ревизии этапов 1–6`.
  - `8a4a62b` `feat: добавить проверку области доступа, защиту телефона студентов и область аудита` (тесты: `api/scope_test.go`, `structure/service_test.go`, `students/service_test.go`).
  - `b14dabb` `api: добавить поля diff в историю отчёта и значения в журнал аудита`.
  - `c745f4b` `feat: сохранять и отображать diff правок отчёта и писать правки в аудит` (`reports/service_test.go`, `ReportDetailPage.vue`).
  - `623a07d` `fix: добавить серверную валидацию причин отсутствия и комментария для «Другое»` (`reports/service_test.go`, `changerequests/service_test.go`).
  - `7ad75d1` `api: добавить состав правок в схему ChangeRequest`.
  - `4f7b16f` `feat: исправить стадию, видимость, состав и уведомления запросов на изменение` (`changerequests/service_test.go`, `notifications/service_test.go`).
  - `dd2b954` `feat: реализовать дописывание unmarked, 409 с id отчёта и учёт настроек вуза` (`reports/service_test.go`, `analytics/service_test.go`, `Asia/Ashgabat`, `ReportDetailPage.vue`, `CreateReportDialog.vue`).
  - `ada9d93` `feat: добавить лимит входа, смену пароля, защиту Idempotency-Key и тесты auth/users` (`auth/service_test.go`, `users/service_test.go`, `api/security_test.go`, `idempotency/middleware_test.go`, `guard.test.ts`).
  - `fdfaba7` `feat: реализовать курсорную пагинацию и серверные фильтры списков` (`students/service_test.go`, `reports/service_test.go`, `api/pagination_test.go`, `StudentsPage.vue`, `ReportsPage.vue`, `AuditLogPanel.vue`).
  - ADR 0016 (`docs/decisions/0016-stdlib-hs256-jwt-and-bootstrap-env.md`) и независимая ревизия (`docs/reviews/2026-12-03-remediation-review.md`).

## Следующее (по отдельным планам этапов)

1. Отправить ветку `main` в GitHub (`git push`) по согласованию с пользователем и подтвердить прохождение CI (`golangci-lint`, `go test -race`).
2. Отдельным планом довести функциональность этапов 4–6 (черновые наработки сохранены локально на ветке `wip/features-backup`, коммит `a18de00`):
   - главный экран (`HomePage.vue`), вечерняя проверка общежития и поля общежития у студента;
   - UI учебного календаря, просрочки по `due_time`, перевод на новый учебный год (rollover);
   - расширенная аналитика §4.7 (динамика, топ причин, карточка студента, сводка «Другое»);
   - импорт и экспорт в `.xlsx` строго через OpenAPI-контракт (три шаблона).
3. Технический долг: `sqlc` (ADR 0003), тест-файлы для `audit`, `calendar`, `reasons`, `settings`, Playwright E2E, декомпозиция Vue-компонентов >200 строк.
4. Открытые вопросы к заказчику — проектный документ §14.

## Особенности локальной среды (не правила проекта)

- Локальные тесты Go выполняются в контейнере `golang:1.26-alpine` в сети `unitrack-net` с `TESTDB_URL=postgres://unitrack:unitrack_local_dev_2026@unitrack-postgres:5432/unitrack?sslmode=disable`.
- Контейнеры `unitrack-api` (бинарник `backend/bin/api-linux`) и `unitrack-web` (`web/dist`, порт `8090:80`) поднимаются локально поверх Docker Desktop.
