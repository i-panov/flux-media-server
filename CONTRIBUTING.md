# Как контрибьютить

## Перед pull request

Все проверки должны проходить локально.

Из корня репозитория:

```bash
npm ci
(cd backend && go test ./internal/... -count=1)
(cd web && npm run typecheck && npm run lint && npm run test && npm run lint:deadcode)
npm run test -w @flux/shared
npm run typecheck -w mobile && npm run lint -w mobile && npm run test -w mobile
(cd mobile && EXPO_OFFLINE=1 npx expo install --check)
```

Для изменений, затрагивающих несколько пакетов, удобно использовать корневые
скрипты `npm run test`, `npm run typecheck` и `npm run lint` — они вызывают
одноимённые скрипты shared, web и mobile.

E2E web (`(cd web && npm run test:e2e)`) и production build
(`(cd web && npm run build)`) прогоняются перед крупными изменениями web.
Mobile E2E — ручной workflow `.github/workflows/mobile-e2e.yml`,
в обычный CI он не входит.

## Стиль кода

- Следуйте конвенциям соседнего кода: структура, именование, форматирование.
- Backend: Go, `gofmt`/`gci`, интерфейсы в `services/interfaces.go` и
  `repository/interfaces.go`, ошибки API — через `response.Error`.
- Web/mobile/shared: Biome + ESLint/`eslint-config-expo`, TypeScript без
  ослабления правил. Запросы — только через `apiFetch`/`CoreFetcher`, не
  через сырой `fetch` в компонентах.
- Не добавляйте зависимости без необходимости и обоснования.
- Общий код для web и mobile живёт в `packages/shared`; платформенные
  различия передаются через `AuthTransport`/`KeyValueStore`.

Подробности архитектуры и команд — в [`AGENTS.md`](AGENTS.md).

## Границы репозитория

- Legacy-каталог `frontend/` (Flutter) не развивается. Он оставлен только как
  справочник функций; новые изменения туда не принимаются.
- Планы, отчёты о ревью и архитектурные решения — в [`docs/`](docs/README.md).
  `docs/superpowers/` — локальный архив, он не коммитится.

## Коммиты и PR

Один PR — одна логичная задача. В описании укажите, что изменено и какие
проверки прогнаны. Секреты, `.env`, ключи и дампы данных в репозиторий не
попадают.
