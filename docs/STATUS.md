# Состояние работ

Обновляется в конце каждой сессии. Дата последнего обновления: 2026-12-02.

## Сделано

- Проектный документ утверждён заказчиком 2026-11-06: `docs/superpowers/specs/2026-11-06-unitrack-design.md`.
- **Этап 0 — каркас (2026-11-06)**, план `docs/superpowers/plans/2026-11-06-stage-0-scaffold.md`, 14 задач:
  - репозиторий, `README`, `CLAUDE.md` (корневой и для `backend/`, `web/`, `infra/`), `.claude/settings.json`;
  - ТЗ в Markdown с картой пробелов (`docs/spec/requirements.md`), 12 ADR (`docs/decisions/`);
  - дизайн-токены `design/tokens.json` → `web/src/shared/ui/tokens.css`, принципы стиля «тихий премиум»;
  - контракт `api/openapi.yaml` (health, ready, Problem) + бандл для генерации;
  - Go: конфигурация из окружения, пул pgx, миграции goose, тестовая PostgreSQL (`TESTDB_URL` или testcontainers), chi-роутер с request id / recover / лог, ошибки RFC 9457, health/ready, graceful shutdown, флаг `-healthcheck`, Dockerfile distroless;
  - веб: Vite 8 + TS 6 strict, FSD с линтером границ (`boundaries/dependencies`), stylelint на токены и БЭМ, Reka UI, 10 компонентов `shared/ui` с тестами, `entities/system`, главная страница со статусом сервера, TS-клиент из контракта;
  - инфраструктура: docker compose (postgres 17, api, nginx со статикой и `/apk/`), `infra/.env.example`, README для администратора;
  - lefthook (pre-commit: gofumpt, golangci-lint, prettier, eslint, stylelint, синхронность токенов и контракта; commit-msg: conventional commits; pre-push: тесты), CI: `backend.yml`, `web.yml`, `contract.yml`.

## В работе

- **Универсальная настройка вуза и единая роль `admin` (2026-12-02, написано, веб и контракт проверены, Go-тесты ожидают окружение с Go/PostgreSQL):**
  - ADR 0014 (`docs/decisions/0014-peer-admin-role-without-super-admin.md`, заменяет ADR 0013) и миграция `00011_single_admin_role.sql`: убрана роль `super_admin`, оставлена единая роль `admin` с взаимным управлением (`admins:manage`), защитой от отключения последнего активного администратора (`ErrLastActiveAdmin`), bootstrap создаёт `admin`, разрешена самостоятельная смена пароля.
  - ADR 0015 (`docs/decisions/0015-configurable-university-platform.md`) и миграция `00012_institution_and_dynamic_config.sql`:
    - `institution_settings` (название, краткое название, язык `tk`/`ru`, часовой пояс, глубина правки задним числом, порог риска, внеплановые проверки);
    - `custom_field_definitions` + `custom_fields` (JSONB) для студентов и учебных групп;
    - расширенные `report_types` (`faculty_id` для правил по факультетам, `weekdays`, `sort_order`, `allow_multiple_per_day`) и снятие жёсткого ограничения двух смен;
    - `role_permissions_override` + runtime-матрица прав ролей;
    - передача дел при замене сотрудника (`POST /api/v1/users/{id}/handover`);
    - закрыты 8 ранее возвращавших 501 обработчиков (`UpdateFaculty`, `UpdateDormitory`, `GetStudyGroup`, `UpdateAcademicYear`, `UpsertAcademicCalendarDay`, `DeleteAcademicCalendarDay`, `ListStudentGroupHistory`, `CreateReportType`);
    - `backend/go.mod` очищен от `// indirect` на прямых зависимостях, исправлен exhaustive `switch` в `reports/service.go`.
  - Веб-панель: новая сущность `entities/settings`, диалог замены сотрудника `features/handover-user`, 4 новые вкладки в `SettingsPage` (`Университет`, `Проверки и расписание`, `Доп. поля`, `Права ролей`), переводы `ru.json` / `tk.json`. `pnpm lint`, `pnpm test` (27/27), `pnpm build` и `redocly lint` зелёные.
- **Коммит c4214d3 (2026-11-29) с кодом этапов 1–6 — принят в `main`, но не проверен и не соответствует ТЗ в ключевых местах.** Ревизия двумя независимыми проверяющими 2026-12-01: `docs/reviews/2026-12-01-review-stages-1-6.md`. Кратко:
  - CI `backend` красный: `go.mod` не tidy, 6 замечаний линтера (в том числе необработанные роли в `reports/service.go`). Хуки pre-commit при коммите не работали.
  - Нет области доступа «свой факультет / свои группы» ни в одном обработчике; телефон студента виден всем с правом чтения; история правок без поля/старого/нового; «Другое» без комментария принимается сервером; утверждающий запроса фиксируется при подаче; видимость запросов не ограничена; состав запроса не виден утверждающему; `unmarked` не дописывается и не показывается; нет лимита входа 10/мин и смены собственного пароля; импорт/экспорт — CSV вместо Excel, импорт мимо контракта; роли `super_admin`/`admin` (ADR 0013) не согласованы с заказчиком.
  - Ноль тестов на бизнес-логику (reports, changerequests, auth, users, students, structure, analytics, notifications); 8 операций контракта отдают 501; 8 компонентов веба длиннее 200 строк; SQL строками вместо sqlc.
  - Реально закрыто по документам: этапы 1 и 2 целиком, этап 3 частично, от этапов 4–6 — фрагменты.
- Решение заказчика 2026-12-01: сначала разобраться с процессом (почему обойдены хуки и тесты), затем работать строго по плану этапами с ревизией каждого.

## Следующее

1. **Починить CI `backend`** отдельным коммитом `fix:`: `go mod tidy`, 6 замечаний линтера. Пока CI красный, никакой новой функциональности.
2. **План исправления критических расхождений с ТЗ** (`docs/superpowers/plans/<дата>-stage-1-6-remediation.md`) по разделу «Противоречия» ревизии: область доступа и телефон; `diff_json` и аудит правок; серверная валидация строк; стадия и видимость запросов, состав запроса в контракте; дописывание и показ `unmarked`; лимит входа и смена пароля; закрыть 501-операции; пересмотреть ADR 0013 с заказчиком. Каждый пункт — с тестом на настоящей PostgreSQL.
3. Только после этого — недостающее из этапов 4–6 (главный экран, вечерняя проверка, кураторы, сводки, Excel-импорт/экспорт, календарь) по отдельным планам.
4. Отложенные мелкие замечания ревизии этапа 0 — по пути (список в ревизии этапа 0 в истории STATUS, коммит 3c549f1).
5. Открытые вопросы к заказчику — проектный документ §14.

## Особенности локальной среды (не правила проекта)

- Docker Hub из этой сети отдаёт образы медленно; локальные тесты бэкенда идут через `TESTDB_URL` на установленной PostgreSQL 16 (`backend/.env`), путь через testcontainers проверен.
- GitHub доступен только через локальный прокси `127.0.0.1:8899`; для репозитория задано `http.https://github.com.proxy`.
