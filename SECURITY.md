# Политика безопасности

## Поддерживаемые версии

Поддерживается только последний выпущенный релиз. Исправления безопасности
выходят патч-версией для актуальной ветки; более старые версии не получают
обновлений.

## Как сообщить об уязвимости

Не публикуйте уязвимости в открытых issue, pull request, обсуждениях или
других публичных каналах.

Используйте один из приватных каналов:

- GitHub Security Advisories репозитория
  (`Security` → `Report a vulnerability`) — предпочтительный способ;
- либо свяжитесь с владельцем репозитория напрямую, если приватный advisory
  недоступен.

В сообщении опишите версию, шаги воспроизведения и ожидаемое поведение.

## Что не нужно присылать

Не прикладывайте реальные секреты, токены, пароли, приватные ключи, дампы
базы данных и персональные данные пользователей. Для демонстрации достаточно
минимального примера с фиктивными значениями.

## Статический анализ

**Go-линтеры.** `golangci-lint` v2.14.0 (`.golangci.yml`) в профиле
«баги/безопасность»: `errcheck`, `govet`, `staticcheck`, `ineffassign`,
`unused`, `misspell`, `bodyclose`, `noctx`, `nilerr`, `nilnil`,
`errorlint`, `gosec`, `errchkjson`, `exhaustive`, `durationcheck`,
`rowserrcheck`, `sqlclosecheck`. Стилевые линтеры (`revive`, `gocritic`,
`gocyclo`, `funlen`) осознанно не включены: на существующем коде дают
тысячи стилевых замечаний, стиль контролируют `gofmt`/`gci` и
архитектурный `deslop`.

**Зависимости и stdlib.** `make backend-vulncheck` (`govulncheck`) —
шаг CI наравне с линтом; сообщает только о *достижимых* уязвимостях.
Дополнительно `backend/go.mod` закрепляет `toolchain go1.27.4`: на
`go1.27.1` находились 11 достижимых stdlib-CVE (`net/http`,
`crypto/x509`, `crypto/tls`, `os`, `net/textproto`, GO-2026-6603…6859),
после апгрейда — `No vulnerabilities found`.

**TS/JS.** Biome + ESLint (`sonarjs`) + Knip (`lint:deadcode`) для web,
shared и mobile; архитектурный `deslop` — в CI с принятым долгом в
`.deslop-allow.*`.

**Глубокий слой.** CodeQL `security-extended`
(`.github/workflows/codeql.yml`: `go`, `javascript-typescript`).
Поверх него в CI гоняются только 2 локальных правила Semgrep
(`.semgrep/rules/flux.yml`: `flux-no-dynamic-code`,
`flux-inline-http-client`) — быстро и без ложных срабатываний
(на 2026-12-08: 0 находок).

Глубокий слой — CodeQL `security-extended`
(`.github/workflows/codeql.yml`: `go`, `javascript-typescript`).
Поверх него в CI гоняются только 2 локальных правила Semgrep
(`.semgrep/rules/flux.yml`: `flux-no-dynamic-code`,
`flux-inline-http-client`) — быстро и без ложных срабатываний
(на 2026-12-08: 0 находок).

Полные наборы Semgrep (`make semgrep` / `make semgrep-deep`,
реестр-паки поверх локального клона `~/semgrep-rules`) осознанно
НЕ расширяются до CI-gate. Замер 2026-12-08:
109 правил на 551 файл — 21 находка за ~9 мин (> бюджета 5 мин),
состав — аудитно-шумовой, подтверждённых уязвимостей нет:
9× `missing-template-string-indicator` (INFO, ложные),
6× `javascript-confirm` (mobile `catalog-admin.tsx`),
3× `unsafe-dynamic-method` (`packages/shared/src/api/tags.ts`),
по одному `hidden-goroutine` (`app.go`, штатный фон),
`dangerous-exec-command` (`transcode_ffmpeg.go`, вызов ffmpeg
с валидированными аргументами — архитектура, не уязвимость),
`detect-redos` (`format.ts`, ограниченный BCP-47-шаблон).
Живые реестр-паки (`p/secrets` и др.) из изолированной среды
недоступны (таймаут >100 с) — ещё один довод против gate:
на раннере они вносили бы сетевую хрупкость в каждый PR.
Ручной триаж полных наборов — по необходимости через `make semgrep`.

## Зависимости и advisories (2026-12-09)

- **Go**: `backend/go.mod` закрепляет `toolchain go1.27.4`; `make backend-vulncheck`
  (`govulncheck`) — в CI. На 1.27.1 было 11 достижимых stdlib-CVE, на 1.27.4 — ноль.
- **npm (проверено 2026-12-11)**: корневой `npm audit` — 0 advisories во всех
  workspaces (`web`, `mobile`, `@flux/shared`), `npm audit --omit=dev` — 0.
  Dev-транзитивные advisories закрыты: `glob`/`minimatch`/`nanoid`/`basic-ftp`
  через overrides (#73), `@size-limit/preset-app` заменён на `@size-limit/file`
  (в конфиге только бюджеты размера, временны́х нет), поэтому из дерева ушли
  `estimo`, `puppeteer-core`, `chromium-bidi` и `extract-zip`
  (GHSA-7pqw-9j4j-h8q3, GHSA-jmr9-qjv8-65gv — патченной версии нет).
- `overrides.ws = ^8.23.1` в корневом `package.json` закрывает
  memory-exhaustion DoS в `ws@8.22.0` (транзитивно через `@expo/cli`).
- Advisories `cross-spawn` (Windows-only) и `terser` (утечка sourcemap при
  сборке) на 2026-12-09 в дереве не воспроизводятся.

## Что происходит дальше

Владелец подтверждает получение отчёта, оценивает влияние и согласует
публикацию advisory после выхода исправления. Пожалуйста, не раскрывайте
детали уязвимости до публикации.
