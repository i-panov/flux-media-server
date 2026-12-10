---
title: dec-static-analysis — стек статических анализаторов
category: Decisions
summary: Пять слоёв проверок: golangci-lint (bug/security профиль), govulncheck с toolchain go1.27.4, CodeQL extended, локальный Semgrep и архитектурный deslop; стилевые линтеры выключены осознанно
tags: [decision, static-analysis, lint, security, ci]
sources: [src-agents, src-readme]
created: 2026-12-09
updated: 2026-12-10
---

# dec-static-analysis — стек статических анализаторов

**Тип:** reconstructed. Решение собрано по конфигам и CI: `backend/.golangci.yml`, `backend/go.mod`, `.github/workflows/ci.yml`, `.github/workflows/security.yml`, `.github/workflows/codeql.yml`, `Makefile`, `SECURITY.md`.[^1]

## Решение

Проверки разложены по слоям, каждый со своей ценой и назначением:

1. **`golangci-lint` v2.14.0** — профиль «баги/безопасность»: `errcheck`, `govet`, `staticcheck`, `ineffassign`, `unused`, `misspell`, `bodyclose`, `noctx`, `nilerr`, `nilnil`, `errorlint`, `gosec`, `errchkjson`, `exhaustive`, `durationcheck`, `rowserrcheck`, `sqlclosecheck`. В CI гоняется только diff от `origin/master` (`make backend-lint-new`), полный — `make backend-lint`.[^2]
2. **`govulncheck`** — отдельная цель `make backend-vulncheck` и шаг CI; сообщает только о достижимых уязвимостях. [^3]
3. **Toolchain-пин `go1.27.4`** в `backend/go.mod` — закрывает 11 достижимых stdlib-CVE, найденных на 1.27.1 (`net/http`, `crypto/x509`, `crypto/tls`, `os`, `net/textproto`; GO-2026-6603…6859). Docker-образ `golang:1.27-alpine` и CI `go-version: '1.27'` берут последний патч сами, пин выравнивает локальные сборки.[^4]
4. **CodeQL `security-extended`** — глубокий слой для Go и TS/JS; в CI по push/PR/weekly.[^5]
5. **Локальные Semgrep-правила** (2 шт.) в CI плюс архитектурный `deslop` с принятым долгом в `.deslop-allow.*`. Полные наборы Semgrep и `make deslop` локально — по необходимости.[^6]

Для TS/JS клиентов — Biome + ESLint (`sonarjs`) + Knip; mobile добавляет `eslint-config-expo`.

## Почему так

Граница проведена по принципу «находка должна быть actionable». Стилевые линтеры (`revive`, `gocritic`, `gocyclo`, `gocognit`, `funlen`, `varnamelen`) на существующем коде давали тысячи замечаний, поэтому выключены осознанно: стиль контролируют `gofmt`/`gci`, сложность — распил god-функций и `deslop`, а не порог цикломатики.[^2] Полные наборы Semgrep не подняты до CI-gate из-за бюджета времени и сетевой хрупкости (замер: 109 правил / 551 файл — 21 находка за ~9 минут, аудитно-шумовая).[^6]

`govulncheck` добавлен потому, что остальные слои не смотрят CVE в stdlib и зависимостях; первый же прогон нашёл 11 достижимых уязвимостей в Go 1.27.1 — ровно тот класс, который линтеры не видят в принципе.[^4]

## Последствия

- **Плюс:** каждый PR проверяется на баги, утечки ресурсов, CVE и архитектурные деградации — без шума.
- **Плюс:** `sqlclosecheck`/`rowserrcheck` закрывают тихие потери данных в SQLite-профиле, где пул соединений ограничен.
- **Минус:** стилевые вопросы не автоматизированы — их держат ревью и `gofmt`.
- **Минус:** `govulncheck` требует сети к Go vulnerability DB; при офлайн-сборке цель пропускается осознанно.

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — команды статического анализа и их границы
- [[src-readme](pages/src-readme.md)] — проверки перед коммитом

## Related Concepts

- [[mod-backend](pages/mod-backend.md)] — Go-сервис, к которому применяется профиль
- [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)] — SQLite-стек, ради которого включены SQL-линтеры
- [[api-surface](pages/api-surface.md)] — маршруты и middleware, проверяемые мидлварами

[^1]: `backend/.golangci.yml` L7-11 (профиль), `backend/go.mod` L9 (toolchain), `.github/workflows/ci.yml` L40-42, `Makefile` L59-61/L66-67/L87-88, `SECURITY.md` L29-45 — состояние на 2026-12-09.
[^2]: `backend/.golangci.yml` L7-11 — комментарий о намеренно узком bug/security-профиле; список включённых линтеров — L12-31.
[^3]: `Makefile` L66-67 — цель `backend-vulncheck`; `.github/workflows/ci.yml` L40-42 — шаг «Vulnerability check (govulncheck)».
[^4]: `backend/go.mod` L9-13 — `toolchain go1.27.4` с комментарием о CVE; прогон `govulncheck` на 1.27.1 дал 11 достижимых stdlib-уязвимостей, на 1.27.4 — «No vulnerabilities found».
[^5]: `.github/workflows/codeql.yml` L38-41 — `queries: security-extended`, языки `go` и `javascript-typescript`.
[^6]: `SECURITY.md` L29-45 — решение по Semgrep с замером; `Makefile` L87-88 — цель `deslop`; `.deslop-allow.*`.
