---
title: api-surface — поверхность API
category: APIs
summary: 126 маршрутов в app.go: порядок middleware, группы, лимитеры по бюджетам и инварианты публичных путей
tags: [api, routes, middleware, rate-limit, fiber]
sources: [src-agents, src-fixes-2026-11-25, src-device-code-auth]
created: 2026-11-30
updated: 2026-12-10
---

# api-surface — поверхность API

> Структурные утверждения этой страницы сверены с кодом (`backend/internal/app/app.go`, коммит `f9c77e9`) и помечены маркером Verified, а не сносками: код — живой источник, и номера строк в нём дрейфуют. Сноски остаются за утверждениями, которые есть в документах.

## Description

Вся поверхность API собирается в одном месте — composition root `app.go`: там создаётся Fiber-приложение, регистрируется цепочка middleware, затем публичная группа `/api/auth`, защищённая группа `/api` и её подгруппы.[^1] Всего регистрируется **126 маршрутов**: 44 GET, 36 POST, 26 DELETE, 19 PUT, 1 PATCH.

## Порядок middleware

Порядок важен, потому что каждый слой полагается на предыдущий:

1. **`fiberrecover`** — паника в хендлере не роняет процесс.
2. **`RequestID`** — кладёт `request_id` в заголовок и `Locals`, чтобы лог писал его первой колонкой.
3. **`SecurityHeaders`** — CSP, HSTS (только на HTTPS и только за доверенным прокси), `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`.
4. **`requestLogger`** — свой логгер вместо `middleware/logger`: IP берётся через `getClientIP` с учётом `trusted_proxies`, а не из `c.IP()`.
5. **Страховка по телу запроса** — `chunked`/streamed запросы (`ContentLength == -1`) отклоняются 413, а `Content-Length` больше `maxAPIBodySize` — тоже 413; upload/cover исключены по предикату пути.
6. **CORS** — origins из конфига, по умолчанию `*`; `AllowCredentials` включается только если origin не `*`.

Лимитеры тела работают не здесь, а в `HeaderReceived`: fasthttp буферизует тело целиком до хендлера, поэтому лимит выбирается по заголовкам ещё до чтения.[^2]

> Verified ~2026-11: `fiberApp.Use(fiberrecover.New())`, `middleware.RequestID()`, `middleware.SecurityHeaders(trustedProxies)`, `requestLogger`, тело-страховка, `cors.New(...)`, `fiberApp.Get("/api/health", ...)` — в этом порядке в `backend/internal/app/app.go`.

## Формат успешных ответов

Все успешные JSON-ответы упакованы в конверт `{"data": ...}` (`response.OK`; 201/202 — тот же конверт с сохранением статуса). Ошибки — голый `{"error"}` без конверта. Бинарь/ассеты (`SendFile`) и `text/vtt` — вне конверта. Клиенты разворачивают конверт через shared `apiFetch`, zod-схемы валидируют внутренность. С 2026-12: shared 0.2.0.

## Группы

| Группа | Маршрутов | Доступ |
|---|---|---|
| `/api/auth` (публичная группа) | 6 | публично, все под лимитерами[^3] |
| `/auth/*` в защищённой группе | 7 | access token (подтверждение, устройства) |
| `/api` (ядро) | 55 | access token |
| `/api/admin` | 17 | access token + `RequireAdmin` |
| `/api/media` | 19 | access token |
| `/api/works` | 10 | access token |
| `/api/franchises` | 8 | access token |
| `/api/progress`, `/api/metadata`, `/api/artists` | по 3 | access token |

> Verified ~2026-11: `auth := fiberApp.Group("/api/auth")`, `api := fiberApp.Group("/api", middleware.AuthMiddleware(jwtService))`, `admin := api.Group("/admin", requireAdmin)` и подгруппы `media`, `progress`, `metadata`, `artist`, `works`, `franchises` — в `app.go`.

## Лимитеры

- **`authRateLimiter`** — из конфига (`rate_limiter.max`, по умолчанию 10 на 60 с); покрывает `request-code`, `verify-code`, `device/code`. Без него шестизначный OTP можно было бы перебирать внутри его TTL.[^3]
- **`deviceRateLimiter`** — 120/мин, только `device/token`: опрос идёт каждые 3 секунды и общий лимит его бы душил.[^4]
- **`deviceApproveLimiter`** — 20/мин на ручной ввод кода (`device/inspect`, `device/approve`).
- **`uploadRateLimiter`, `writeRateLimiter`, `extractRateLimiter`, `coverRateLimiter`, `readRateLimiter`, `refreshRateLimiter`** — отдельные бюджеты; их значения заданы рядом в `app.go:724-807`, а `write_max`/`write_expiration` настраиваются.[^5]

> Verified ~2026-11: `limiter.New(...)` для auth/device/approve/upload/write/extract/cover/read/refresh — `backend/internal/app/app.go`.

## Инварианты поверхности

- **Статические пути регистрируются раньше параметрических:** `media.Get("/bulk")` стоит до `media.Get("/:id")`, хотя Fiber отдаёт приоритет статике — явный порядок исключает сюрпризы при рефакторинге.
- **Публичных маршрутов вне `/api/auth` нет:** инвариант проверяется тестом, который обходит все зарегистрированные `/api`-роуты и требует 401 без токена, кроме health и публичного auth.[^6]
- **Мутации в защищённой группе проходят write-лимитер,** кроме upload/extract/cover/clip — у них свои бюджеты, и двойного списания токена не происходит.[^5]
- **Тело JSON ограничено `maxAPIBodySize`,** а настоящий лимит загрузки (`MaxUploadSize`) применяется к upload-роутам; обложки имеют отдельный лимит 12 МБ (`maxCoverBodySize`), а не общий `max_upload_size` — остаточный риск ограничен `Concurrency` и upload-лимитером.[^2]

## Appearances in Sources

- [[src-agents](pages/src-agents.md)] — `app.go` как composition root, регистрация маршрутов
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — инвариант авторизации, лимиты тела и write-лимитер
- [[src-device-code-auth](pages/src-device-code-auth.md)] — публичная часть `/api/auth`

## Related Concepts

- [[api-auth-device](pages/api-auth-device.md)] — детальная поверхность входа по коду
- [[dec-write-limiter](pages/dec-write-limiter.md)] — политика лимитов на мутации
- [[flow-device-code-auth](pages/flow-device-code-auth.md)] — поток, который использует отдельный лимитер опроса
- [[mod-backend](pages/mod-backend.md)] — слои и lifecycle
- [[flow-upload-to-library](pages/flow-upload-to-library.md)] — один из потоков поверх этой поверхности

[^1]: [[src-agents](pages/src-agents.md)] §«Архитектура» L143 — "`app/app.go` — DI, маршруты, lifecycle (composition root)"
[^2]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«DoS и устойчивость» L52-55 — "Части multipart >16 МиБ fasthttp сбрасывает в `os.TempDir()` ещё до хендлера... поздняя проверка места убрана как неэффективная."
[^3]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Endpoint'ы» L22 — "публично, auth rate limit"
[^4]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L40-41 — "Poll имеет отдельный лимит 120/мин на IP: 3-секундный интервал не упирается в общий auth-лимит."
[^5]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«DoS и устойчивость» L49-51 — "middleware в группе `/api` покрывает все POST/PUT/DELETE, кроме upload/extract/cover/clip, у которых свои бюджеты"
[^6]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Второй проход» L125-126 — "тест обходит все зарегистрированные `/api`-роуты и требует 401 без токена (кроме health и публичного auth)"
