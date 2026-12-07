# План доработок по итогам ревью 2026-12-07 и замены библиотек

Дата: 2026-12-07. Статус: черновик на ревью (решения по умолчанию помечены **[НА РЕВЬЮ]**).
Источники: ревью кодовой базы 2026-12-07 (backend / web / mobile+shared / тесты-гигиена),
`docs/review-2026-11-09.md`, вики (`mod-backend`, `mod-web`, `mod-mobile`, `mod-shared`, `dec-shared-first`).

## 1. Решения (журнал)

- Скоуп: **C (максимум)** — P1 + P2 + P3 + распил god-файлов + единый конверт ошибок + CI.
- Ломающие изменения: **A (координированная фаза)** — единый релиз backend+web+mobile, без переходной совместимости.
- Проверки: эмулятор `emulator-5556` доступен через `android_*`; Maestro **не используем** (перебор), E2E — через `android_*`.
- Структура плана: **подход 1** — фазы по риску, каждая (кроме ломающей) релизится отдельно.
- Открытые микровопросы (приняты defaults, **[НА РЕВЬЮ]**):
  а) `mobile-e2e.yml` → пометить deprecated со ссылкой на E2E-харнес через `android_*` (сами `.maestro/`-flow оставить как reference);
  б) CSS-бюджет: сначала аудит дублей Mantine/Tailwind; лимит поднимать, только если аудит не уложит в 350 КБ;
  в) `p-limit` как зависимость web — принято, только web (mobile не трогаем).

## 2. Фаза 0 — baseline «до» (0,5 дня, без кода)

Зафиксировать: число тестовых файлов (86/35/43/12), CSS 372 КБ при лимите 350,
топ god-файлов, зелёность CI на master. Дальше все фазы сравниваются с этими цифрами.
Готовность: цифры записаны в журнал релиза.

## 3. Фаза 1 — P1-безопасность backend (S–M, независимый релиз)

- **P1-1 SSRF** (`services/media_loader.go:400-406`): после `ResolveReference` проверять
  `host`+`scheme` против `baseURL`, добавить общий таймаут скачивания. Тест: абсолютный
  чужой URL в ответе loader'а → ошибка, запроса наружу нет.
- **P1-2 pepper кодов** (`repository/device_auth.go:29-32`): поле `pepper` в `DeviceAuthStore`
  (дефолт — `auth.jwt_secret`), HMAC-SHA256 вместо голого SHA-256 для всех хешей кодов.
  6 цифр без изменений. Тест «старый хеш ≠ новый». Миграция не нужна (TTL ≤5 мин, чистит `DeleteExpired`).
- **P1-3 захват админа** (`repository/user.go:41-52`): `config.example.yaml` + README/дока
  (сначала `allowed_emails`, потом открывать регистрацию) + warn-лог на старте при
  `allow_unknown_email: true` и нуле пользователей.
- Готовность: новые тесты зелёные, `backend-lint`/`semgrep` чисто, деплой отдельно.

## 4. Фаза 2 — P1 клиентов + замены библиотек (S, независимый релиз)

- **P1-4** (`web/src/api/transcode.ts:53-54`): условный `refetchInterval` по паттерну
  `useMediaLoaderJobs`. Приёмка: пустая очередь = ноль запросов.
- **P1-5** (`mobile/src/media/source.ts:69`): новый `apiFetchText` в shared с `requestWithRefresh`,
  перевод `fetchAuthedText` на него (same-origin guard сохранить). Тест 401→refresh→повтор.
- **Замена 1**: `web/src/hooks/useDebouncedValue.ts` → `useDebouncedValue` из `@mantine/hooks`
  (уже зависимость, v9.8.2, экспорт проверен), trim — обёрткой на входе.
- **Замена 2**: `createDebouncedValue` + `normalizeSearchQuery` → `shared/core/` (чистый TS,
  правилам shared соответствует; взять сильную mobile-семантику trim+схлопывание).
- **Замена 3**: `uploadSemaphore.ts` + его тест → `p-limit` (sindresorhus, ~415M загрузок/нед,
  zero-dep, ESM). Проверить под Vitest. Только web.
- Готовность: unit зелёные во всех трёх пакетах, `size-limit` не хуже baseline.

## 5. Фаза 3 — все P2 (M, релиз послойно)

Backend: `m.mu` в `snapshot()` (`media_loader.go`); revoke семьи сессий при reuse refresh
(`auth.go:1007-1015`); per-IP cap параллельных upload (`app.go:505,617`).
Web: `enabled: !isSearching` для избранного; сброс `reloadTried` + ретрай зонда
(`AudioPlayerProvider.tsx:197-235`); backoff в `pollJob` (`useUploadQueue.ts:107-156`,
сетевые — повтор со sleep, терминальные — сразу ошибка); аудит CSS-дублей + решение
по бюджету (см. 1б); зафиксировать «Mantine-база, Tailwind-только-layout»; полный Knip-entry.
Mobile/shared: гейты прогресса → `shared/core/progressGates.ts`; сброс shuffle/repeat
при logout; preflight на `/auth/me` вместо `/media` (`upload.ts:486-489`).
Готовность: по каждому пункту — тест или ручная приёмка; CSS в бюджете или лимит поднят осознанно.

## 6. Фаза 4 — ломающая, координированная (M, единый релиз)

Единый конверт успешных ответов API (сейчас голый `fiber.Map` в десятках мест) +
синхронные правки web/mobile. Одна ветка, общий прогон (Playwright + проверки через
`android_*`). Промежуточной совместимости нет. Готовность: e2e зелёный на всех трёх частях.

## 7. Фаза 5 — гигиена и закрытие (S–M)

- P3 пакетом: единый `repoError`; `safeLoaderFilename` = `SanitizeFilename`; инвалидации
  после upload как в `useDeleteMedia`; `tablist` + стрелки в табах; CORS-дефолт
  same-origin; MIME-таблицы mobile — к контракту backend; `SERVER_URL_KEY` — как есть.
- Распил: `App.New` → `registerRoutes/initLimiters/startBackground`; `db.go` → `migrations/`;
  `transcode_queue`, `VideoPage` (Toolbar/Grid/Tabs), `catalog-admin`.
- Тесты: `middleware/security.go` + `admin.go`, стриминг (`download`/`sendfile`),
  план `transcode_ffmpeg`.
- CI: `deslop` в workflows; Semgrep — расширить или задокументировать «двух правил достаточно»;
  Docker smoke; `mobile-e2e.yml` → deprecated (см. 1а).
- E2E-харнес через `android_*` (чек-лист: tabs → search → player → upload) на emulator-5556.
- Готовность плана в целом: метрики Фазы 0 улучшены, CI зелёный, у каждого пункта есть
  тест или пункт харнеса.

## 8. Риски

- Фаза 4 требует заморозки API на время ветки (митигация: короткая ветка, быстрый мерж).
- `p-limit`/Mantine-хук — проверить ESM под Vitest до удаления своего кода (откат — вернуть файл).
- VTT-парсер (`subtitle` от gsantiago) в план **не входит**: только спайк по необходимости,
  WebVTT-поддержка там частичная.

## 9. Следующий шаг

Ревью этого файла → `writing-plans` (детальный план внедрения по фазам).
