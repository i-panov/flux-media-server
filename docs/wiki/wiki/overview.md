---
title: Overview
tags: [overview, synthesis]
sources: [src-readme, src-agents, src-fixes-2026-11-25, src-device-code-auth]
updated: 2026-12-12
---

# Flux Media Server — Overview

> Эволюционирующий синтез всего, что есть в вики. Обновляется `wiki-ingest`, когда источники меняют понимание системы.

## Current Understanding

Flux — self-hosted медиа-сервер из четырёх частей: Go-бэкенд, React web-клиент, Expo mobile-клиент и платформенно-нейтральный пакет `packages/shared`, который держит контракты для обоих клиентов. Legacy-клиент на Flutter удалён (2026-12-09) — его функции перенесены в web и mobile, а неперенесённые паритетные гэпы зафиксированы в `docs/frontend-legacy-parity-2026-12-09.md`.

Система устроена вокруг одного принципа: **вся предметная логика и все API-контракты живут в shared, а клиенты отличаются только платформенными примитивами** — транспортом аутентификации (`AuthTransport`), хранилищем состояния (`KeyValueStore`), UI и файловой системой. Backend — единственный владелец данных: Fiber-хендлеры делегируют в сервисы, сервисы — в репозитории, схема эволюционирует ad-hoc миграциями с версией в `schema_migrations`, а фоновую работу выполняют очереди upload/transcode/extract, стартующие после валидации каталогов.

Клиенты расходятся осознанно, а не случайно: offline/downloads реализованы только в mobile, потому что это отдельная модель данных (локальный индекс, лимит кеша, экспорт), а web сознательно остаётся тонким клиентом с API строго same-origin. Версионирование разнесено по пакетам: backend `1.0.x` в `cmd/server/main.go`, web и mobile — patch в `package.json`, mobile дополнительно синхронизирует `app.json` и `version-code`.

Поверх этой архитектуры лежит слой защит, добавленный итерацией ревью 2026-11-25: **целостность библиотеки** (relink вместо удаления при дедупе по хэшу, sweep не хоронит живое медиа, абсолютные пути и миграция v14), **поколение сессии** (refresh старого поколения не пишет токены, поздний 401 не стирает свежие) и **сужение DoS-поверхности** (write-лимитер по пользователю на все мутации, тело 512 КБ / auth 64 КБ, отдельный бюджет обложек, семафор на клипы). Характерная черта этого слоя — ошибки доступа к файлам нигде не трактуются как «файла нет»: ни в sweep, ни в relink.

Файл попадает в библиотеку двумя разными путями: аудио обслуживает upload-очередь, которая сама создаёт запись, а видео нормализуется в карантине транскодом, и запись создаёт уже сканер — см. [[flow-upload-to-library](pages/flow-upload-to-library.md)].

Вход в систему двухрежимный: OTP по email и device-code с QR для ТВ и устройств без клавиатуры. Второй режим — это не отдельная авторизация, а способ провести устройство через ту же выдачу токенов: сервер хранит только HMAC-SHA256-хэши кодов с серверным pepper, код одноразовый (`approved → consumed` атомарно), подтверждение требует уже авторизованной сессии, а опрос вынесен на отдельный лимит, чтобы трёхсекундный интервал не упирался в общий auth-лимит.

Документация честно фиксирует непроверенное: 18 Maestro-flow ни разу не прогонялись, ручной Android e2e-workflow не запускался, background audio/PiP/offline в mobile подтверждены только кодом и unit-тестами, реальный ТВ не проверялся.

## Open Questions

- Как откатываются ad-hoc миграции и что происходит при частично применённой миграции? ([[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)])
- Где проходит граница для новой логики, которой нужны и чистота, и платформенное API? ([[dec-shared-first](pages/dec-shared-first.md)])
- Пересматривалось ли решение об отсутствии offline в web? ([[dec-web-no-offline](pages/dec-web-no-offline.md)])
- Как ведут себя ретраи очередей при повторных сбоях (сколько попыток, что с файлом между ними) — в документах не описано; сами статусы уже разобраны в [[flow-upload-to-library](pages/flow-upload-to-library.md)].
- Почему release-notes mobile упоминаются под тремя разными версиями (0.1.33 / 0.1.36 / 0.1.44)? Дрейф метаданных документации, не влияет на код.
- Что происходит при коллизии хвостов путей в миграции v14 — двух файлов с одинаковым относительным путём в разных корнях? ([[dec-content-path-v14](pages/dec-content-path-v14.md)])
- Есть ли инвариант, проверяющий, что каждый новый мутирующий роут покрыт write-лимитером или осознанно исключён? ([[dec-write-limiter](pages/dec-write-limiter.md)])
- Есть ли прямой сигнал «транскод завершён» → скан, или появление видео в библиотеке всегда ждёт периодического прохода? ([[flow-upload-to-library](pages/flow-upload-to-library.md)])

## Key Entities / Concepts

**Модули:** [[mod-backend](pages/mod-backend.md)], [[mod-web](pages/mod-web.md)], [[mod-mobile](pages/mod-mobile.md)], [[mod-shared](pages/mod-shared.md)].

**Решения:** [[dec-shared-first](pages/dec-shared-first.md)], [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)], [[dec-web-no-offline](pages/dec-web-no-offline.md)], [[dec-session-epoch](pages/dec-session-epoch.md)], [[dec-write-limiter](pages/dec-write-limiter.md)], [[dec-content-path-v14](pages/dec-content-path-v14.md)].

**API:** [[api-surface](pages/api-surface.md)], [[api-auth-device](pages/api-auth-device.md)].

**Потоки:** [[flow-device-code-auth](pages/flow-device-code-auth.md)], [[flow-upload-to-library](pages/flow-upload-to-library.md)].

**Источники:** [[src-readme](pages/src-readme.md)], [[src-agents](pages/src-agents.md)], [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)], [[src-device-code-auth](pages/src-device-code-auth.md)].

**Обслуживание:** [[lint-2026-11-30](pages/lint-2026-11-30.md)] — отчёт плановой проверки здоровья вики.
