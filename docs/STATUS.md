# Состояние работ

Обновляется в конце каждой сессии. Дата последнего обновления: 2026-12-04.

## Сделано

- Проектный документ утверждён заказчиком 2026-11-06: `docs/superpowers/specs/2026-11-06-unitrack-design.md`.
- **Этап 0 — каркас (2026-11-06)**, план `docs/superpowers/plans/2026-11-06-stage-0-scaffold.md`, 14 задач:
  - репозиторий, `README`, `CLAUDE.md` (корневой и для `backend/`, `web/`, `infra/`), `.claude/settings.json`, хуки `lefthook`, CI-воркфлоу `backend.yml`, `web.yml`, `contract.yml`;
  - ТЗ в Markdown (`docs/spec/requirements.md`), дизайн-токены `design/tokens.json` → `web/src/shared/ui/tokens.css`, контракт OpenAPI, базовый сервер Go, Vue 3 + Vite FSD SPA и `infra/docker-compose.yml`.
- **Единая роль `admin` и универсальная настройка вуза (2026-12-02)**, ADR 0014 (`c85fdc0`), ADR 0015 (`c6b6c18`), `fix: go.mod` (`e855431`).
- **Исправление замечаний ревизии этапов 1–6 — проверено (2026-12-04):**
  - План `docs/superpowers/plans/2026-12-03-stage-1-6-remediation.md`, ревизия `docs/reviews/2026-12-03-remediation-review.md`, ADR 0016 (`3c47df9`).
  - Коммиты: `76e9228` (CI и `lefthook`), `b78a66a` (план), `8a4a62b` (область доступа, телефон, аудит), `b14dabb` + `c745f4b` (`diff_json` и аудит правок), `623a07d` (валидация причин и «Другое»), `7ad75d1` + `4f7b16f` (запросы на изменение и 3/7д напоминания), `dd2b954` (`unmarked`, `409` с ID, настройки вуза, `Asia/Ashgabat`), `ada9d93` (лимит входа, `must_change_password`, user-bound `Idempotency-Key`, guard маршрутов), `fdfaba7` (курсорная пагинация и фильтры), `3c47df9` (ADR 0016, ревизия), `2a9b5ce` (`golangci-lint`).
  - GitHub Actions CI зелёный: `backend #6` (`2a9b5ce`, `golangci-lint`, `go test -race -count=1 ./...` на PostgreSQL 17, `docker build`), `contract #8` (`2a9b5ce`), `web #5` (`3c47df9`, `design`, `lint`, 28/28 `vitest`, `build`).

- **Этап 4: структура, общежития, главная панель и учебный год — проверено (2026-12-04):**
  - План `docs/superpowers/plans/2026-12-04-stage-4-operations.md`, ревизия `docs/reviews/2026-12-04-stage-4-review.md`.
  - Коммиты: `140ff8d` (план и статус ревизии), `0c74506` (`FacultiesTab.vue`, `curators:assign`, `EditUserDialog.vue`), `0601e22` (поля общежития студента и `DormitoryCheckPage.vue`), `a5a3a87` (`HomePage.vue`, `HomePage.test.ts`), `f80bde3` + `4fd4ffa` (контракт и транзакционный перевод на новый учебный год `POST /academic-years/rollover`), `910ad74` (ревизия этапа 4).
  - GitHub Actions CI зелёный: `backend #7` (`910ad74`, `golangci-lint`, `go test -race -count=1 ./...` на PostgreSQL 17, `docker build`), `web #6` (`910ad74`, `design`, `lint`, 29/29 `vitest`, `build`), `contract #9` (`910ad74`).

## В работе — Этап 5: учебный календарь, аналитика §4.7, карточка студента и импорт/экспорт `.xlsx` (ожидает CI)

- План `docs/superpowers/plans/2026-12-04-stage-5-analytics-calendar-xlsx.md`, ревизия `docs/reviews/2026-12-04-stage-5-review.md`:
  - интерфейс учебного календаря (`CalendarTab.vue`) и тесты `calendar` — коммит `0ef375f`;
  - контракт и реализация расширенной аналитики §4.7 (динамика, причины, дисциплина по `due_time` и календарю, экспорт `.xlsx`, карточка студента `/students/:id`) — коммиты `0f45995`, `8979098`;
  - контракт и реализация шаблонов и двухэтапного импорта `.xlsx` (студенты, группы, пользователи) — коммиты `75e877a`, `5c98fba`.
- Статус: написано, локальные проверки (`go vet`, `go test -count=1 ./...` на PostgreSQL 17, `design`, `redocly`, `web:lint`, 29/29 `vitest`, `vite build`) и ревизия зелёные; ожидает подтверждения GitHub Actions CI (`golangci-lint`, `go test -race`) после `git push`.

## Следующее (по отдельным планам этапов)

1. **Этап 6 / технический долг:** `sqlc` (ADR 0003), тест-файлы для `audit`, `reasons`, `settings`, Playwright E2E, декомпозиция Vue-компонентов >200 строк.
2. Открытые вопросы к заказчику — проектный документ §14.

## Особенности локальной среды (не правила проекта)

- Локальные тесты Go выполняются в контейнере `golang:1.26-alpine` в сети `unitrack-net` с `TESTDB_URL=postgres://unitrack:unitrack_local_dev_2026@unitrack-postgres:5432/unitrack?sslmode=disable`.
- Контейнеры `unitrack-api` (бинарник `backend/bin/api-linux`) и `unitrack-web` (`web/dist`, порт `8090:80`) поднимаются локально поверх Docker Desktop.
