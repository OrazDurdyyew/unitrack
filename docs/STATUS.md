# Состояние работ

Обновляется в конце каждой сессии. Дата последнего обновления: 2026-12-10.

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

- **Этап 5: учебный календарь, аналитика §4.7, карточка студента и импорт/экспорт `.xlsx` — проверено (2026-12-04):**

  - План `docs/superpowers/plans/2026-12-04-stage-5-analytics-calendar-xlsx.md`, ревизия `docs/reviews/2026-12-04-stage-5-review.md`:
    - интерфейс учебного календаря (`CalendarTab.vue`) и тесты `calendar` — коммит `0ef375f`;
    - контракт и реализация расширенной аналитики §4.7 (динамика, причины, дисциплина по `due_time` и календарю, экспорт `.xlsx`, карточка студента `/students/:id`) — коммиты `0f45995`, `8979098`;
    - контракт и реализация шаблонов и двухэтапного импорта `.xlsx` (студенты, группы, пользователи) — коммиты `75e877a`, `5c98fba`.
  - Проверено в локальных прогонах (`go test -count=1 ./...` на PostgreSQL 17, `design`, `redocly`, `web:lint`, `vitest`, `vite build`) и последующими прогонами GitHub Actions CI (`backend`, `web`, `contract`).

- **Улучшения UX и структуры (2026-12-05):**
  - Понятная группировка прав ролей (`c9ef05b`);
  - Переход факультет → группа → студенты и импорт из Word/Excel/CSV с целевой группой (`1659be5`, `7234bce`);
  - Полный CRUD учебных годов и переключение текущего года (`9c4d542`, `dc0f183`);
  - Редактирование, отключение и удаление общежитий (`7f3af08`, `11512bf`);
  - Настройка режима проверки общежитий (`by_group`/`by_room`), массовый перевод жильцов по комнатам и адаптивность под мобильные экраны (`00aa2c0`, `a07f670`, `d32d722`).

- **Блок 1 аудита — закрытие «полуготовых» функций и безопасности — написано, проверено локально (2026-12-06):**
  - Контракт OpenAPI (`3ed0fd5`): `custom_fields` в схемах студентов и учебных групп, `late_count` в аналитике.
  - Бэкенд (`67b4fa7`): встроенная `tzdata`, динамический часовой пояс вуза, валидация и хранение `custom_fields`, курсорная пагинация `study-groups`, применение правил `institution_settings` (`max_backdate_days`, `allow_adhoc_reports`, `timezone`) и `report_types` (`faculty_id`, `weekdays` с учётом `academic_calendar`, `allow_multiple_per_day`) при создании отчёта, динамический `nextStatusOnSubmit` по матрице прав, корректный учёт `counts_as_absence` и метрика `late_count` в `Today`/`Dynamics`/`ExportAnalyticsXlsx`, серверный запрет API до смены временного пароля (`EnforcePasswordChange`), rate limit API `60/сек` на пользователя, очистка истёкших `refresh_tokens`. Все пакеты `go test -count=1 ./...` на PostgreSQL зелёные.
  - Веб-панель (`a099363`): отображение названия/краткого названия вуза, `default_locale` и `timezone` на уровне приложения, формы и карточки `custom_fields` для студентов и групп, фильтрация типов отчётов в `CreateReportDialog.vue`, карточки/таблицы/CSV `late_count`, кликабельный переход и локализация в `NotificationsButton.vue`, авто-пагинация списков без обрезания на 100 записях. `web:lint` (0 ошибок), 31/31 `vitest`, `vite build` зелёные; локальный Docker-стенд (`http://localhost:8090/`) обновлён и проверен (`HTTP 200`).

- **Блок 2 аудита — расширенная аналитика, предпросмотр rollover и пароли импорта — написано, проверено локально (2026-12-07):**
  - Контракт OpenAPI (`324ebaf`): добавлены `GET /analytics/absent-today`, `GET /analytics/comparison`, возвраты в `GET /analytics/discipline`, переключатель `include_drafts` в аналитике и `.xlsx` (`absent_today`, `comparison`), `POST /academic-years/rollover/preview`, `overrides` в `POST /academic-years/rollover`, `GET /study-groups/{id}/name-history`, `created_credentials` в `POST /imports/users/apply`.
  - Бэкенд (`1936922`): реализованы `AbsentToday` (без персонального телефона), `Comparison` (факультеты/группы, `late_count`), возвраты из `report_history` в `Discipline`, режимы `*WithOptions(..., includeDrafts)`, `PreviewRolloverAcademicYear`, `RolloverAcademicYearWithOverrides`, `ListStudyGroupNameHistory`, опциональный столбец `password` и `GenerateTemporaryPassword()` (`crypto/rand`, 12 символов без `0/O/1/l/I`) с однократным возвратом `created_credentials` без записи паролей в `audit_log`. Все пакеты `go test -count=1 ./...` на PostgreSQL зелёные.
  - Веб-панель (`ec2ff39`): вкладки «Отсутствующие сегодня» (`AbsentTodayPanel.vue`) и «Сравнение» (`ComparisonPanel.vue`), переключатель «С учётом черновиков» (`AnalyticsPage.vue`, `DynamicsReasonsPanel.vue`), счётчик и лента возвратов в `DisciplinePanel.vue`, двухшаговый диалог предпросмотра/правки названий при переводе учебного года (`RolloverDialog.vue`, `AcademicYearsTab.vue`), карточка истории названий группы в `GroupDetailPage.vue`, таблица временных паролей и выгрузка CSV после импорта сотрудников (`ImportStudentsDialog.vue`). `web:lint` (0 ошибок), 31/31 `vitest`, `vite build` зелёные; `backend/bin/api-linux` пересобран, контейнеры `unitrack-api` и `unitrack-web` перезапущены и проверены (`HTTP 200`).

- **Блок 3 — контракт OpenAPI, тесты и инфраструктура — написано, проверено локально (2026-12-08):**
  - Контракт OpenAPI (`f4eaecb`): все 10 ранее вынесенных маршрутов из `handlers_admin_config.go` (`settings/institution`, `settings/custom-fields`, `settings/role-permissions`, `report-types/manage`, `report-types/{id}`, `users/{id}/handover`) перенесены в `api/paths/settings.yaml`, `reports.yaml`, `users.yaml` (ADR 0002).
  - Бэкенд (`8dceeb0`): удалены `RegisterExtraRoutes` / `registerAdminConfigRoutes`, все 10 обработчиков переведены на OpenAPI `gen.ServerInterface`; добавлены PostgreSQL-тесты для ранее непокрытых пакетов (`settings/service_test.go`, `audit/service_test.go`, `reasons/service_test.go`) и HTTP-тесты `api/admin_config_test.go`. `go vet ./...` и `go test -count=1 ./...` на PostgreSQL зелёные.
  - Веб-панель (`685e088`): `settings.ts` и `users.ts` переведены с ручного `requestJson` на типизированный `openapi-fetch` (`api`), добавлены компонентные тесты `RolloverDialog.test.ts` и `ImportStudentsDialog.test.ts`; `web:lint` (`0` ошибок), `33/33 vitest` (12 файлов), `vite build` и `pnpm audit --prod --audit-level=critical` (`0` critical) зелёные.
  - ADR, инфраструктура и CI (`953de28`): принят ADR 0017 (прямые параметризованные SQL-запросы `pgx/v5` + интеграционные тесты `testdb` вместо `sqlc`, заменяет ADR 0003), удалён пустой `backend/sqlc.yaml`; добавлены `infra/backup/unitrack-backup.cron`, `infra/nginx/nginx-tls.conf.example`, `infra/scripts/gen-self-signed-cert.sh` и задачи `backup`/`verify-restore` в `infra/Taskfile.yml`; в CI добавлены `govulncheck` (`backend.yml`) и `pnpm audit --prod --audit-level=critical` (`web.yml`). `backend/bin/api-linux` пересобран, контейнеры `unitrack-api` и `unitrack-web` перезапущены и проверены (`HTTP 200`).
- **Универсальный импорт папок Excel/Word и заселение общежитий — написано, проверено локально (2026-12-08):**
  - Контракт OpenAPI (`8b43335`): добавлены множественные файлы + `file_path`, `dormitory_id`, `default_room`, `update_rows`, `files_processed`, `updated_count` в `api/paths/imports.yaml`.
  - Бэкенд (`ae8e83e`): `imports` поддерживает заголовок таблицы после титульной строки, автоопределение группы/комнаты по пути файла и именам в папке, фильтрацию временных `~$*` файлов и upsert существующих студентов в общежитие; добавлены тесты `source_test.go` и `api/import_folder_test.go`.
  - Веб-панель (`75f0b43`): в `ImportStudentsDialog.vue` добавлен выбор нескольких файлов и целой папки с компьютера (`webkitdirectory`), в `DormitoriesTab.vue` («Ýaşaýjylar») — ручное заселение по фильтру факультет → группа → студенты → комната и кнопка импорта папки/Excel/Word. `web:lint` (0 ошибок), `34/34 vitest` (12 файлов) и `vite build` зелёные.
- **Окончательное удаление студентов и настройка причин удаления вуза — написано, проверено локально (2026-12-08):**
  - Миграция `00014_student_removal_reasons.sql` и контракт OpenAPI (`20441cc`): `DELETE /students/{id}` (с опциональными `reason_id` и `comment`) и CRUD `/settings/student-removal-reasons`.
  - Бэкенд (`05f599c`): транзакционное безвозвратное удаление студента (`report_items`, `student_group_history`, `students`) с проверкой настраиваемых причин/обязательности комментария и записью снимка в `audit_log`; тесты `settings/service_test.go` и `api/student_delete_test.go` на PostgreSQL зелёные.
  - Веб-панель (`026df9d`): `DeleteStudentDialog.vue`, кнопки окончательного удаления в `StudentsPage.vue`, `GroupDetailPage.vue`, `StudentDetailPage.vue` и вкладка «Причины удаления студентов» (`RemovalReasonsTab.vue`) в настройках вуза; `web:lint` (0 ошибок), `35/35 vitest` (13 файлов) и `vite build` зелёные.
- **Поддержка личных `.docx`-файлов студентов (анкет/Maglumatnama) и удаление типов проверок — написано, проверено локально (2026-12-08):**
  - Контракт OpenAPI (`7a835af`) и бэкенд (`fbf819b`): разбор индивидуальных файлов студентов (`Familiýa_At_Atasynyň_ady.docx` и вертикальных анкет/Maglumatnama) + `DELETE /report-types/{id}` (с защитой `409` при наличии отчётов).
  - Веб-панель (`eeb200f`): выбор учебной группы в `ImportStudentsDialog.vue` и кнопка окончательного удаления «Aýyr» в `ReportTypesTab.vue`. `web:lint` (0 ошибок), `35/35 vitest` (13 файлов) и `vite build` зелёные.
- **Доработка дополнительных полей (`custom_fields`) — написано, проверено локально (2026-12-08):**
  - Контракт OpenAPI (`ac92e7b`) и бэкенд (`255f964`): добавлен `DELETE /settings/custom-fields/{id}`, поле `code` при создании стало необязательным (автогенерация), тесты `settings/service_test.go` и `api/admin_config_test.go` на PostgreSQL зелёные.
  - Веб-панель (`2113f9f`): активные дополнительные поля сразу отображаются колонками в таблицах `GroupsPage.vue` и `StudentsPage.vue` и в карточках `CustomFieldsView.vue`, исправлена инициализация boolean в `CustomFieldsInputs.vue`, в `CustomFieldsTab.vue` переведены типы полей и добавлена кнопка удаления «Aýyr». `web:lint` (0 ошибок), `35/35 vitest` (13 файлов) и `vite build` зелёные.
- **Логотип университета — написано, проверено локально (2026-12-08):**
  - Миграция `00015_institution_logo.sql` и контракт OpenAPI (`fb87380`): поле `logo_url` в `InstitutionSettings`, публичный `GET /settings/institution/logo`, загрузка `POST /settings/institution/logo` (PNG, JPEG, WebP до 2 МБ с проверкой magic bytes) и удаление `DELETE /settings/institution/logo`.
  - Бэкенд (`86330d8`): хранение бинарного изображения логотипа в `institution_settings`, выдача с `X-Content-Type-Options: nosniff` и кешированием, аудит и тесты жизненного цикла логотипа в `admin_config_test.go` на PostgreSQL.
  - Веб-панель (`112b8bc`): блок загрузки/замены/удаления логотипа в `InstitutionTab.vue`, отображение логотипа в `LoginPage.vue`, боковом меню и верхней панели `AppShell.vue`, а также синхронизация favicon в `App.vue`. `web:lint` (0 ошибок), `36/36 vitest` (13 файлов) и `vite build` зелёные; контейнеры `unitrack-api` и `unitrack-web` перезапущены и проверены (`HTTP 200`).
- **Окончательное удаление причин отсутствия (2026-12-09):**
  - Контракт OpenAPI (`a9df92d`), бэкенд (`ae9f2c4`) и веб-панель (`b8867a9`): добавлен `DELETE /absence-reasons/{id}` с защитой `409 Conflict` при использовании в отчётах и диалогом подтверждения «Aýyr» в `ReasonsPage.vue`. `web:lint` (0 ошибок), `36/36 vitest` (13 файлов) и `vite build` зелёные; `cmd/api` пересобран и проверен в Docker (`HTTP 200`, `401` без токена).
- **Удаление черновиков отчётов и улучшение массовой отметки (2026-12-10):**
  - Исправлен `UiSelect`, добавлен `DELETE /reports/{id}`, право администратора редактировать/отправлять чужие черновики, переход по клику на строку отчёта и общий чекбокс отметки студентов в группе (коммиты `c2ed93f..7c3a9c8`, CI `backend`/`web`/`contract` зелёный).
- **Рабочее пространство учебных годов и выборочный перевод групп (2026-12-10):**
  - Контракт OpenAPI (`49f34c8`): добавлен опциональный список `group_ids` в `RolloverAcademicYearRequest`.
  - Бэкенд (`b7ae9b0`): добавлены `RolloverOptions` и `RolloverAcademicYearWithOptions` для выборочного перевода/выпуска отмеченных групп и юнит-тест выборочного перевода.
  - Веб-панель (`c7afcb8`): переработана вкладка «Okuw ýyllary» (`AcademicYearsTab.vue`) — обзор факультетов, курсов и групп для выбранного года, фильтры по факультету/курсу и прямой переход к отчётам за год (`ReportsPage.vue` с query-параметрами `date_from`/`date_to`); обновлён мастер `RolloverDialog.vue` — создание следующего учебного года в 1 клик, быстрые кнопки выпускного курса (`4`, `5`, `6`), фильтрация по факультету/курсу, выборочные чекбоксы групп, ручная правка названий и обновлённые тесты `RolloverDialog.test.ts`. `web:lint` (0 ошибок), `37/37 vitest` (13 файлов) и `vite build` зелёные; CI (`8f0fd88`, `backend`, `web`, `contract`) зелёный.
- **3-уровневый срок обучения, прямой выбор курса группы и гибкий rollover (2026-12-10):**
  - Миграция `00016_study_duration_years.sql` и OpenAPI (`9719ca9`): добавлены `default_duration_years` для вуза и факультета, `duration_years`/`effective_duration_years` и редактирование `admission_year` у группы, опциональный `max_course` и `action_overrides` при переводе года.
  - Бэкенд (`a6689f9`): наследование срока обучения (`группа → факультет → вуз`), обновление курса группы через `admission_year`, расчёт выпуска по сроку каждой группы + ручные переопределения `promote`/`graduate` и юнит-тесты.
  - Веб-панель (`77c60ae`): выбор срока обучения на уровнях вуза (`InstitutionTab.vue`), факультета (`FacultiesTab.vue`, `CreateFacultyDialog.vue`) и группы (`CreateGroupDialog.vue`, `EditGroupDialog.vue`), двусторонняя привязка «Текущий курс ↔ Год набора», фильтр по курсу и отображение `курс / срок` (`GroupsPage.vue`, `GroupDetailPage.vue`, `AcademicYearsTab.vue`), а также режим «По сроку группы» и ручной переключатель действия в `RolloverDialog.vue`. `web:lint` (0 ошибок), `37/37 vitest` (13 файлов) и `vite build` зелёные; CI (`d41210f`, `backend`, `web`, `contract`) зелёный.
- **Прокрутка и позиционирование выпадающих списков и модальных окон (2026-12-10):**
  - Исправлен `UiSelect.vue` (`:body-lock="false"`, `side="bottom"`, `collisionPadding="12"`, ограничение высоты и внутренняя прокрутка списка, кнопки `SelectScrollUpButton`/`SelectScrollDownButton`), `reset.css` (`min-height: 100%`), прокручиваемое тело в `UiDialog.vue`, реактивные `dormModeOptions` в `InstitutionTab.vue` и добавлен тест `UiSelect.test.ts` (`38/38 vitest`, 14 файлов, `web` CI `9a81b53` зелёный).
- **Полная двуязычная локализация ошибок, предупреждений и уведомлений (2026-12-10):**
  - В `ru.json`, `tk.json` и `localizer/index.ts` добавлены переводы всех ошибок импорта (полей и сообщений сервера), ошибок валидации создания отчётов и серверных уведомлений (`change_request_approved`/`rejected`, тела уведомлений), подключённые в `ImportStudentsDialog.vue`, `CreateReportDialog.vue`, `NotificationsButton.vue`, `AbsentTodayPanel.vue`, `StudentDetailPage.vue`, `ReportTypesTab.vue` и `health.ts`. Добавлен тест `localizer.test.ts` (`40/40 vitest`, 15 файлов).
- **Мобильная готовность сервера (`sync`, `apk`, `refresh_token`), генераторы токенов Kotlin/Swift и нулевой уровень предупреждений ESLint (2026-12-10):**
  - Миграция `00017_app_releases.sql` и контракты OpenAPI (`08c94f7` + опциональность `include_refresh_token` в `auth.yaml`): добавлены `include_refresh_token` в `/auth/login`, передача `refresh_token` в теле `/auth/refresh` и `/auth/logout`, эндпоинт дельта-синхронизации `GET /api/v1/sync/changes` и эндпоинты релизов `GET /api/v1/apk/latest`, `POST /api/v1/apk/releases`, `GET /api/v1/apk/releases/{id}/download`.
  - Бэкенд: реализованы модули `internal/sync` (дельта-срез по `updated_at`, изоляция областей `faculty`/`own_groups`, без `students.phone`), `internal/apk` (публикация, SHA-256, выдача бинарного APK и middleware `EnforceMinVersion` с `HTTP 426 Upgrade Required` по заголовку `X-App-Version-Code`), поддержка мобильного `refresh_token` в `auth` и интеграционные тесты (`sync`, `apk`, `api`).
  - Дизайн-токены и веб-панель: в `design/build-tokens.mjs` добавлены генераторы `tokensToKotlin` (`design/generated/UniTrackTokens.kt`) и `tokensToSwift` (`design/generated/UniTrackTokens.swift`) с юнит-тестами (`7/7 node --test`); устранены предупреждения ESLint в `web/src/shared/lib/access/access.test.ts` (`web:lint` — 0 ошибок и 0 предупреждений, `40/40 vitest`, `vite build` зелёные).

## Следующее (по отдельным планам этапов)

1. **Мобильные клиенты (Этапы 7–9):** offline-first приложения Android (Kotlin + Jetpack Compose) и iOS поверх готовых контрактов `sync`/`apk`/мобильной авторизации и сгенерированных дизайн-токенов, а также опциональные браузерные Playwright E2E-тесты.
2. Открытые вопросы к заказчику — проектный документ §14.

## Особенности локальной среды (не правила проекта)

- Локальные тесты Go выполняются в контейнере `golang:1.26-alpine` в сети `unitrack-net` с `TESTDB_URL=postgres://unitrack:unitrack_local_dev_2026@unitrack-postgres:5432/unitrack?sslmode=disable`.
- Контейнеры `unitrack-api` (бинарник `backend/bin/api-linux`) и `unitrack-web` (`web/dist`, порт `8090:80`) поднимаются локально поверх Docker Desktop.
