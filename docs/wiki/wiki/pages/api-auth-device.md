---
title: api-auth-device — эндпоинты device-code
category: APIs
summary: Поверхность входа по коду и управления устройствами: два публичных роута с лимитерами, четыре под access-токеном, плюс переименование устройства
tags: [api, auth, device-code, endpoints, rate-limit]
sources: [src-device-code-auth]
created: 2026-11-30
updated: 2026-12-12
---

# api-auth-device — эндпоинты device-code

## Description

Поверхность входа по коду делится на две части: **публичные** роуты, которые обслуживают неавторизованное устройство, и **авторизованные**, которые обслуживают подтверждающий клиент и управление устройствами.[^1] Публичных ровно два, и оба закрыты лимитерами с разными бюджетами: создание кода идёт под общим auth-лимитом, а опрос — под отдельным 120/мин, чтобы трёхсекундный интервал не упирался в общий порог.[^2]

## Поверхность

| Метод | Путь | Доступ | Лимитер |
|---|---|---|---|
| POST | `/api/auth/device/code` | публично | общий auth-лимит[^2] |
| POST | `/api/auth/device/token` | публично | отдельный, 120/мин на IP[^2] |
| POST | `/api/auth/device/inspect` | access token | лимитер подтверждения |
| POST | `/api/auth/device/approve` | access token | лимитер подтверждения |
| GET | `/api/auth/devices` | access token | — |
| DELETE | `/api/auth/devices/:device_id` | access token | write-лимитер (`api.Use`)[^5] |
| PATCH | `/api/auth/devices/:device_id` | access token | write-лимитер (`api.Use`)[^5] |

Первые шесть строк — из документа[^1]; седьмая (`PATCH`, переименование устройства) в таблице документа отсутствует, но зарегистрирована в коде рядом с остальными. Расхождение по имени параметра тоже есть: в документе `:id`, в коде `:device_id`.

## Инварианты

- **`/api/auth/device/code` и `/device/token` — единственные публичные из этой группы;** всё остальное требует access-токен.[^1]
- **Общий инвариант авторизации проверяется тестом:** обход всех зарегистрированных `/api`-роутов требует 401 без токена, кроме health и публичного auth.[^3] Именно поэтому список публичных маршрутов — это не «намерение», а проверяемое свойство.
- **Ответы с токенами одноразовые:** `device_code` и `user_code` возвращаются сырыми только при создании, в базе лежат их HMAC-SHA256-хэши с серверным pepper (дефолт — `jwt_secret`, опция `device_pepper`).[^4]
- **Истёкшие записи не накапливаются:** фоновый проход приложения удаляет записи `device_auths` с `expires_at` в прошлом независимо от статуса (раньше удалялись только `pending`/`approved`, и `consumed`-записи оставались навсегда). Список устройств строится по `refresh_tokens`, поэтому такие записи никому не нужны.

> Verified ~2026-12: `auth.Post("/device/code", lim.auth, ...)` и `auth.Post("/device/token", lim.device, ...)` — `backend/internal/app/routes.go`; `api.Get("/auth/devices")`, `api.Delete("/auth/devices/:device_id")`, `api.Patch("/auth/devices/:device_id")`, `api.Post("/auth/device/inspect"|"/approve", lim.deviceApprove, ...)` — там же. Чистка — `DeviceAuthStore.DeleteExpired` + `purgeExpiredAuth` в `backend/internal/app/background.go`.

## Appearances in Sources

- [[src-device-code-auth](pages/src-device-code-auth.md)] — таблица эндпоинтов и правила доступа
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — инвариант авторизации и write-лимитер

## Related Concepts

- [[flow-device-code-auth](pages/flow-device-code-auth.md)] — как эти эндпоинты складываются в поток
- [[dec-write-limiter](pages/dec-write-limiter.md)] — общая политика лимитов на мутации
- [[mod-backend](pages/mod-backend.md)] — регистрация маршрутов и middleware

[^1]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Endpoint'ы» L20-27 — таблица методов, путей и доступа
[^2]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Endpoint'ы» L22-23 и §«Безопасность» L40-41 — "публично, auth rate limit", "публично, отдельный лимит 120/мин", "Poll имеет отдельный лимит 120/мин на IP"
[^3]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Второй проход» L125-126 — "тест обходит все зарегистрированные `/api`-роуты и требует 401 без токена (кроме health и публичного auth)"
[^4]: HMAC-SHA256 с серверным pepper — `backend/internal/repository/device_auth.go` L34-44 (`HashDeviceCodeWithPepper`, `DeviceAuthStore.HashCode`); pepper из `auth.jwt_secret` или `auth.device_pepper` (`backend/internal/config/config.go` L60-62). Изначально — голый SHA-256: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L31-32.
[^5]: write-лимитер — общий `api.Use` в `backend/internal/app/routes.go`: все методы кроме GET/HEAD/OPTIONS, с исключениями upload/extract/cover/clip; см. [[dec-write-limiter](pages/dec-write-limiter.md)].
