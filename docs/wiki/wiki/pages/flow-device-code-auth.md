---
title: flow-device-code-auth — вход по коду с ТВ
category: Flows
summary: Сквозной поток device-code/QR: выдача кода, подтверждение с другого устройства, опрос токена, появление в списке устройств и отзыв
tags: [flow, auth, device-code, qr, tv, session]
sources: [src-device-code-auth]
created: 2026-11-30
updated: 2026-12-12
---

# flow-device-code-auth — вход по коду с ТВ

## Description

Поток решает одну задачу: дать устройству без удобного ввода (ТВ, приставка) полноценную сессию, не заставляя пользователя набирать email и OTP пультом. Участвуют три стороны: **неавторизованное устройство**, **сервер** и **уже авторизованный клиент** пользователя (телефон или десктоп).[^1]

## Шаги

1. **Устройство запрашивает код:** `POST /api/auth/device/code` с `{device_name, platform}`. В ответ приходят `device_code`, `user_code`, `verification_uri`, `verification_uri_complete`, `expires_in`, `interval`.[^2]
2. **Устройство показывает** QR (в нём `verification_uri_complete`) и короткий `user_code`.[^3]
3. **Пользователь подтверждает** на уже авторизованном телефоне или десктопе: открывает `/activate?code=...` либо вводит код вручную.[^4]
4. **Устройство опрашивает** `POST /api/auth/device/token` с `device_code`; состояния — `pending`, `ok`, `expired`.[^5]
5. **Устройство появляется** в «Активных устройствах», и сессию можно отозвать.[^6]

## Состояния и переходы

- `pending` — код выдан, но никто не подтвердил: устройство продолжает опрос с интервалом `interval`.[^5]
- `ok` — подтверждение есть, выдаются access/refresh.[^5]
- `expired` — и TTL истёк, и код уже израсходован: переход `approved → consumed` атомарный, поэтому повторный опрос после успешной выдачи даёт `expired`, а не вторую пару токенов.[^7]
- TTL задаётся `auth.code_expiry` и не может быть меньше 120 секунд.[^7]

## Кто что проверяет

- **Сервер** хранит только HMAC-SHA256-хэши `device_code` и `user_code` с серверным pepper, а сырые коды отдаёт один раз — при создании. Утечка базы не даёт возможности подтвердить чужой код.[^8]
- **Подтверждение требует авторизованной сессии:** подтвердить код без входа нельзя, поэтому «подтверждающий» всегда аутентифицирован.[^9]
- **Токены в QR не попадают:** там только URL активации и код.[^10]
- **Опрос ограничен отдельно** — 120/мин на IP, чтобы трёхсекундный интервал не упирался в общий auth-лимит.[^11]

## Что происходит с устройством после успеха

Refresh-токены ротируются, а метаданные устройства (имя, платформа) переезжают в новую запись, `last_used_at` обновляется.[^12] Имя по умолчанию — браузер и ОС из User-Agent (для native — модель и платформа); `device_id` стабилен на установку или браузер, поэтому повторные входы группируются в одно устройство, а имена делаются уникальными в рамках пользователя суффиксами `(2)`, `(3)`.[^13]

Logout удаляет только сессии текущего устройства; полный logout выполняется лишь тогда, когда клиент не прислал refresh или куку.[^14]

## Участники во всех клиентах

- **Web:** `/login` → «Войти по QR-коду»; `/activate` показывает имя и платформу; `/settings` — список устройств и отзыв.[^15]
- **Android TV:** при `Platform.isTV` логин сразу открывает QR и код, OTP остаётся кнопкой «Войти по email». Проверено на эмуляторе: QR отрисован, код подтверждён с web, сессия создана, TV сразу переходит в библиотеку.[^16]
- **Mobile:** `/activate` по deep link или коду; в настройках — «Активные устройства» и отзыв. На TV deep link подтверждения скрыт, потому что профиль read-only.[^17]

## Где поток ломается (по отчётам)

- Refresh, выпущенный до logout или смены сервера, не должен записывать токены — этим занимается поколение сессии, иначе вход по коду открывал бы ту же гонку, что и OTP.[^18]
- В production `server.public_url` надо задать явно: иначе QR строится от scheme+Host запроса и в LAN-сценарии указывает не туда, куда нужно.[^19]

> Verified ~2026-12: публичные роуты `auth.Post("/device/code")` и `auth.Post("/device/token")` зарегистрированы в `backend/internal/app/routes.go`; хэши кодов — `DeviceCodeHash`/`UserCodeHash` в `models/device_auth.go`; истёкшие записи чистит фоновый проход (`purgeExpiredAuth`).

## Appearances in Sources

- [[src-device-code-auth](pages/src-device-code-auth.md)] — flow, эндпоинты, безопасность, конфиг, клиенты
- [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] — поколение сессии и ротация refresh

## Related Concepts

- [[api-auth-device](pages/api-auth-device.md)] — поверхность эндпоинтов этого потока
- [[dec-session-epoch](pages/dec-session-epoch.md)] — защита от гонки refresh, на которую опирается выдача
- [[mod-web](pages/mod-web.md)] — `/activate` и `/login`
- [[mod-mobile](pages/mod-mobile.md)] — `/activate` и устройства
- [[mod-backend](pages/mod-backend.md)] — хендлеры, лимитеры, JWT

[^1]: [[src-device-code-auth](pages/src-device-code-auth.md)] §вступление L3-4 — "Новый способ входа для ТВ и устройств без удобной клавиатуры."
[^2]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Flow» L8-10 — "`POST /api/auth/device/code` с `{device_name, platform}`. В ответ приходят `device_code`, `user_code`, `verification_uri`, `verification_uri_complete`, `expires_in`, `interval`."
[^3]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Flow» L11 — "ТВ показывает QR (`verification_uri_complete`) и короткий `user_code`."
[^4]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Flow» L12-13 — "Пользователь на уже авторизованном телефоне/десктопе открывает `/activate?code=...` (или вводит код) и подтверждает устройство."
[^5]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Flow» L14-15 — "ТВ опрашивает `POST /api/auth/device/token` с `device_code`. `pending` → ждать, `ok` → access/refresh, `expired` → новый код."
[^6]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Flow» L16 — "Устройство появляется в «Активных устройствах»; сессию можно отозвать."
[^7]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L33-34 — "TTL — `auth.code_expiry` (минимум 120 секунд), код одноразовый: `approved → consumed` атомарно, повторный poll получает `expired`."
[^8]: HMAC-SHA256 с серверным pepper — `backend/internal/repository/device_auth.go` L34-44; pepper из `auth.jwt_secret` или `auth.device_pepper` (`backend/internal/config/config.go` L60-62). Изначально — голый SHA-256: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L31-32.
[^9]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L38-39 — "Подтверждение требует авторизованную сессию; чужой код без сессии не подтвердить."
[^10]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L37 — "Токены не попадают в QR; QR содержит только URL активации и код."
[^11]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L40-41 — "Poll имеет отдельный лимит 120/мин на IP: 3-секундный интервал не упирается в общий auth-лимит."
[^12]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L42-43 — "Refresh-токены ротируются; метаданные устройства (имя, платформа) переезжают в новую запись, `last_used_at` обновляется."
[^13]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L46-50 — "`device_id` стабилен на установку/браузер, поэтому повторные входы группируются в одно устройство", "при совпадении сервер добавляет `(2)`, `(3)`"
[^14]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Безопасность» L51-52 — "Logout удаляет только сессии текущего устройства; полный logout — только если клиент не прислал refresh/куку."
[^15]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Клиенты» L67-68 — "Web: `/login` → «Войти по QR-коду»; `/activate` — подтверждение с показом имени/платформы; `/settings` — список устройств и отзыв."
[^16]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Клиенты» L69-72 — "При `Platform.isTV` логин сразу открывает QR + код; OTP остаётся кнопкой «Войти по email»."
[^17]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Клиенты» L73-75 — "Mobile: `/activate` — подтверждение по deep link/коду; в настройках «Активные устройства» и отзыв; на TV deep link подтверждения скрыт (read-only профиль)."
[^18]: [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)] §«Сессия и авторизация» L33-37 — "refresh старого поколения не пишет токены после logout/смены сервера"
[^19]: [[src-device-code-auth](pages/src-device-code-auth.md)] §«Конфиг» L56-58 — "Если пуст, используется scheme+Host запроса (удобно для LAN/dev)."
