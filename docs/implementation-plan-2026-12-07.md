# План внедрения доработок по ревью 2026-12-07

Основание: `docs/remediation-plan-2026-12-07.md` (одобрен). Детализация: три проработки
(Фаза 1, Фаза 2, Фазы 3–5) от 2026-12-07. Оценки — один разработчик, без учёта ревью.

## Порядок и ворота

Фаза 0 → Фаза 1 → Фаза 2 → Фаза 3 (backend → shared → web → mobile) → Фаза 4
(заморозка API, ветка backend → shared → клиенты, единый релиз) → Фаза 5.
Каждая фаза, кроме 4, релизится отдельно. Откат — revert коммитов фазы (миграций БД нет).

## Фаза 0 — baseline (0,5 дня). Замеры 2026-12-07

Тестовые файлы: backend 86 / web 35 / mobile 43 / shared 12. Лимиты size-limit:
JS 700 КБ, CSS 350 КБ (факт CSS 372 КБ — уже сверх лимита). Ветка master чистая,
голова `587b60e`. `web/dist` от 03.12 — перед стартом пересобрать и перезамерить.

## Фаза 1 — P1 backend (S–M ≈ 3–5 дней, независимый релиз)

1. **P1-1 SSRF** (`services/media_loader.go`): helper `validateLoaderDownloadURL`
   (scheme+host==base, без userinfo), `CheckRedirect` без ухода с host,
   `downloadTimeout` ~30 мин через `WithTimeout`. Тесты: чужой абсолютный URL,
   `//evil`, `file://`, `ftp://`, 302 наружу — всё в failed без исходящих запросов;
   same-host — зелёный. Риск: loader реально отдаёт чужой хост/CDN — проверить
   compose-окружение до мержа, иначе allowlist (возврат на ревью).
2. **P1-2 pepper** (`repository/device_auth.go`, `config.go`, `handlers/auth.go`,
   `interfaces.go`, `app.go:283`): поле `DevicePepper` (дефолт = `jwt_secret`,
   + `FLUX_DEVICE_PEPPER`), `HashCode` через репозиторий, старую `HashDeviceCode`
   удалить. Тесты: HMAC ≠ legacy-SHA, детерминизм, дефолт конфига, device-flow.
   Проверить моки репозитория. Старые коды инвалидируются ≤5 мин — штатно.
3. **P1-3 админ** (`config.example.yaml`, `README.md`, `app.go` + helper
   `shouldWarnOpenRegistration`, вики через `wiki-update`): warn при
   `allow_unknown_email:true` и нуле пользователей. Табличный тест.
   Приёмка: `go test ./internal/...`, `make backend-lint`, `make semgrep`.

## Фаза 2 — P1 клиенты + библиотеки (S ≈ 3–4 дня, независимый релиз)

Порядок: shared (apiFetchText; `core/search.ts`, `core/debounce.ts`) → mobile
(`source.ts` на `apiFetchText`, репоинт импортов) ‖ параллельно web (условный
интервал в `transcode.ts`; 6 мест на Mantine-хук; `uploadSemaphore` → `p-limit`).
Удалять старые файлы только после зелёных тестов. `p-limit`: пробный импорт под
Vitest до удаления; fallback — pin 3.1.0. Shared patch 0.1.17→0.1.18 + бамп в
web/mobile. Приёмка: typecheck/lint/test ×3 пакета, `lint:deadcode`, `size` не
хуже baseline.

## Фаза 3 — P2 (M ≈ 9–12 дней, релиз послойно)

Backend: `m.mu` в `snapshot` (+ `-race`-тест); revoke семьи сессий при reuse
refresh (проверить сериализацию refresh в shared-клиенте!); per-IP cap upload
до чтения тела. Shared: `core/progressGates.ts` (пороги из web + mobile).
Web: `enabled:!isSearching`; сброс `reloadTried`; backoff в `pollJob` (сеть —
повтор, терминальное — выход, отмена прерывает сон); аудит CSS → влезть в 350
либо осознанный новый лимит; дока «Mantine-база»; полный Knip-entry.
Mobile: прогресс на гейты; сброс shuffle/repeat при logout; preflight `/auth/me`.
Приёмка по каждому пункту: unit или ручной кейс + зелёные литеры.

## Фаза 4 — конверт ошибок (M ≈ 6–8 дней, единый релиз, заморозка API)

`response.OK(c, data)` → замена 54 `fiber.Map` в 16 файлах → shared разворачивает
конверт (minor shared!) → клиенты (grep-инвентарь чтений голых тел, zod-схемы).
Ворота мержа: Playwright + проверки `android_*` на одной сборке. Риски:
рассинхрон версий в проде (единый релиз + release notes), долгоживущая ветка
(ежедневный ребейз).

## Фаза 5 — гигиена (S–M ≈ 11–14 дней)

P3 пакетом (repoError, sanitize, инвалидации, tablist-стрелки, CORS-дефолт,
MIME-сверка). Распил: `App.New`, `db.go→migrations/`, `transcode_queue`,
`VideoPage`, `catalog-admin` (сначала спайк-идентификация 0,5 дн.). Тесты:
`security`/`admin` middleware, `download`/`sendfile`, план+тесты `transcode_ffmpeg`.
CI: `deslop` в workflows, решение по Semgrep, Docker smoke, `mobile-e2e.yml` →
deprecated. E2E-харнес `android_*` на emulator-5556 (tabs→search→player→upload,
скриншоты+логи, краш = блокер), прогон на Фазе 4 и повторно на Фазе 5.

## Итого

Фазы 1–2: ~6–9 дней; Фаза 3: 9–12; Фаза 4: 6–8; Фаза 5: 11–14.
**Весь план: ~32–43 дня** одного разработчика без ревью.
Главный риск — Фаза 4 (заморозка + порядок мержа). Непроверенное на момент
планирования: моки DeviceAuthRepository, сериализация refresh в shared-клиенте,
дубли гейтов в mobile, ESM-`p-limit` под Vitest, окружение E2E — всё выносится
в начало соответствующих фаз.
