---
title: README — обзор проекта и запуск
category: Sources
summary: Корневой README: три клиента, требования, быстрый старт, Docker, media-loader, конфигурация и проверки
tags: [source, readme, overview, setup]
sources: [src-readme]
created: 2026-11-30
updated: 2026-11-30
---

# README — обзор проекта и запуск

**Source:** `raw/README.md` — снимок корневого `README.md` из рабочего дерева на 2026-11-30. Относительно коммита `47735e1` в нём есть одна незакоммиченная правка: требование `Go **1.25**` исправлено на `Go **1.27**`.
**Date ingested:** 2026-11-30
**Type:** document (README)

## Summary

Корневой README задаёт рамку проекта: self-hosted медиа-сервер для стриминга видео и аудио, состоящий из Go-бэкенда, web-клиента на React и mobile-клиента на Expo; legacy `frontend/` на Flutter оставлен только как справочник функций.[^1] Документ отвечает на вопросы «что готово», «что нужно для запуска» и «как развернуть», а не «почему система устроена так» — архитектурная часть живёт в [[src-agents](pages/src-agents.md)].

Статус клиентов описан таблицей: web — «основной, production-ready», mobile — «основные функции паритета», Flutter — «не развивается».[^2] Отдельно и честно перечислены ограничения: в web нет offline/downloads, скорости/PiP и пользовательского скачивания видео,[^3] а 18 Maestro-flow для mobile «ни разу не прогонялись».[^4]

Операционная часть покрывает требования (Go 1.27 + CGO, Node >=22, ffmpeg/ffprobe в `PATH`),[^5] быстрый старт для трёх частей, Docker с портом `8080` внутри контейнера и `${HOST_PORT:-8095}` на хосте,[^6] серверное скачивание через media-loader, конфигурацию и набор проверок перед коммитом.

## Key Takeaways

- **Состав системы:** три клиента над одним API; общий код вынесен в `packages/shared`.[^7]
- **Запуск backend:** `go run ./cmd/server -config configs/config.yaml`, API по умолчанию на `http://127.0.0.1:8080`.[^8]
- **Запуск web:** `npm run dev -w web`, Vite на `:5173` с проксированием `/api` на `:8080`.[^9]
- **Запуск mobile:** `npx expo start`; при первом запуске адрес сервера задаётся на публичном экране `/server`, вход — OTP по email, в `debug` код возвращается в ответе.[^10]
- **Docker:** контекст — корень репозитория, внутри контейнера порт `8080`, данные в `/app/data`, медиа — каталог библиотеки rw.[^6]
- **Память при загрузке:** HTTP-движок буферизует тело в RAM, одна загрузка занимает до `server.max_upload_size` (2 ГБ в примере); при нехватке памяти лимит надо уменьшить.[^11]
- **Лицензия не зафиксирована:** файла лицензии в репозитории нет.[^12]

## Entities & Concepts

- [[mod-backend](pages/mod-backend.md)] — Go API, очереди, сканер, SQLite
- [[mod-web](pages/mod-web.md)] — React 19 + Vite + Mantine + TanStack
- [[mod-mobile](pages/mod-mobile.md)] — Expo + expo-router
- [[mod-shared](pages/mod-shared.md)] — платформенно-нейтральный TS-пакет
- [[dec-web-no-offline](pages/dec-web-no-offline.md)] — почему в web нет offline/downloads
- [[dec-sqlite-cgo](pages/dec-sqlite-cgo.md)] — SQLite через CGO-драйвер

## Relation to Other Wiki Pages

README — входная точка: он даёт операционную картину, а [[src-agents](pages/src-agents.md)] — структурную. Следующий по времени документ — [[src-fixes-2026-11-25](pages/src-fixes-2026-11-25.md)]: он фиксирует итерацию исправлений поверх описанного здесь состояния и подтверждает тот же пробел с Maestro. Содержательных расхождений между README и AGENTS не найдено; единственное заметное — версия mobile-release-notes, которая в README указана как `0.1.44`, а в AGENTS как `0.1.36` (это дрейф метаданных документации, а не конфликт о системе).

## Оценка README (пробелы)

Раздел «Документация» (L175–194) отстал от `docs/`: в нём нет `docs/device-code-auth-2026-11-12.md` и `docs/fixes-2026-11-25.md`, которые `docs/README.md` помечает как актуальные, и нет `docs/icon-concepts/`. Остальное покрытие README корректно: все восемь ссылок на документы из списка существуют, требования и команды совпадают с [[src-agents](pages/src-agents.md)]. Правку списка я не вносил — это изменение README, а не вики.

[^1]: raw/README.md §вступление L3-5 — "Self-hosted медиа-сервер для стриминга видео и аудио: Go-бэкенд, web-клиент на React и mobile-клиент на Expo. Legacy `frontend/` на Flutter не развивается и оставлен только как справочник функций."
[^2]: raw/README.md §«Что готово» L11-13 — "**Web** | основной, production-ready", "**Mobile** | основные функции паритета", "**Legacy Flutter** | не развивается"
[^3]: raw/README.md §«Что готово» L15-16 — "Ограничения web: нет offline/downloads, скорости/PiP и пользовательского скачивания видео."
[^4]: raw/README.md §«Что готово» L19-21 — "18 Maestro-flow лежат в корневом `.maestro/`, но ни разу не прогонялись"
[^5]: raw/README.md §«Требования» L27-30 — "Go **1.27** и CGO (SQLite `mattn/go-sqlite3`)", "Node **>=22**, npm workspaces", "`ffmpeg`/`ffprobe` в `PATH`"
[^6]: raw/README.md §«Docker» L105-106 — "Внутри контейнера — порт `8080`, на хосте — `${HOST_PORT:-8095}`", "Данные: `/app/data`; медиа — каталог библиотеки (rw)."
[^7]: raw/README.md §вступление L3-5 — "Go-бэкенд, web-клиент на React и mobile-клиент на Expo"; состав общего кода — raw/AGENTS.md §вступление L6 — "Общий код — `packages/shared`."
[^8]: raw/README.md §«Backend» L40-47 — "go run ./cmd/server -config configs/config.yaml", "API по умолчанию: `http://127.0.0.1:8080`."
[^9]: raw/README.md §«Web» L51-55 — "npm run dev -w web", "Vite: `http://127.0.0.1:5173`, `/api` проксируется на `:8080`."
[^10]: raw/README.md §«Mobile» L60-67 — "При первом запуске укажите адрес сервера на публичном экране `/server`", "Вход — OTP по email; в `debug`-режиме код возвращается в ответе."
[^11]: raw/README.md §«Память при загрузке» L145-147 — "HTTP-движок буферизует тело загрузки в RAM. Одна загрузка занимает до `server.max_upload_size` (2 ГБ в примере); при нехватке памяти уменьшите лимит."
[^12]: raw/README.md §«Лицензия» L196-198 — "Файл лицензии в репозитории отсутствует; уточните условия у владельца."
