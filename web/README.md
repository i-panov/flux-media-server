# Flux Web

Веб-клиент медиа-сервера Flux: React 19, TypeScript, Vite, Mantine, TanStack Router/Query.

## Стили

- База — Mantine: тема в `src/theme.ts`, глобальные стили в `src/styles.css`
  (импортирует `@mantine/core/styles.css` целиком).
- Tailwind — в первую очередь layout-утилиты (`flex`, `grid`, `absolute`, отступы,
  размеры, `aspect-*`, `object-*`). Цвета, радиусы и типографика — как правило, из
  Mantine-темы: через пропсы (`radius`, `c`, `truncate`, `ta`) либо через
  `var(--mantine-*)` в arbitrary-значениях (`bg-[var(--mantine-color-body)]`).
  Исключения (осознанные; новые прямые цвета вне этого списка запрещены):
  (а) чёрные подложки/оверлеи видео — `bg-black`, `bg-black/40`, `bg-black/70`
  и `text-white` на них (леттербоксинг видео и оверлеи-бейджи:
  `VideoCard.tsx:114-115,162`, `AudioCard.tsx:66`, `VideoDetailPage.tsx:238`,
  `ClipDialog.tsx:111`);
  (б) статусные цвета иконок — `text-teal-500`, `text-orange-500`, `text-red-500`
  (`UploadItemCard.tsx:37,40,43`);
  (в) базовая типографика оболочки — `text-sm`, `font-medium`, `text-[10px]`
  (`AppLayout.tsx:61,103`).
- Не дублировать: `rounded-*` на Mantine-компонентах, `truncate`, `no-underline`
  и сброс цвета там, где есть Mantine-пропс, — такие дубли вычищаются.
- CSS-бюджет (`size-limit`, `dist/assets/index-*.css`): лимит 390 КБ при факте
  ~378,6 КБ. Структура бандла: ~90% — монолитный бандл Mantine, ~9,5% —
  tree-shaken Tailwind (только используемые утилиты), ~1% — кастомные стили
  и `@mantine/notifications`. Безопасно срезать ~28 КБ до старых 350 КБ
  нечем (аудит 2026-12-08: массовых дублей нет; переход на покомпонентные
  `styles/*.css` Mantine отложен — хрупко без визуальной проверки).
  Поднимать лимит — только осознанно, с замером `ls -la web/dist/assets/`
  после `npm run build` (`npm run size` виснет в этой среде, а флаг
  `size-limit --why` Vite-пресетом не поддерживается).

## Требования

- Node.js 22+

## Команды

```bash
cd web
npm install
npm run dev          # http://localhost:5173
npm run build        # генерация маршрутов, typecheck и сборка
npm run preview      # просмотр собранной версии
npm run lint         # Biome + ESLint
npm run lint:deadcode # Knip
npm run test         # Vitest
npm run test:e2e     # Playwright
npm run test:e2e:proxy # сквозной тест через реальный прокси
npm run size         # бюджеты бандла
```

## Разработка

Бэкенд запускается отдельно на `http://localhost:8080`. Vite проксирует `/api`
на него; адрес можно переопределить переменной `VITE_API_PROXY`:

```bash
VITE_API_PROXY=http://192.168.1.10:8080 npm run dev
```

**Важно для `npm run test:e2e`:** Playwright стабит API в браузере и
рассчитывает, что порт `8080` свободен. Если рядом поднят реальный backend,
незастабленные запросы (например, `/api/progress`) получают настоящий 401,
клиент уходит в refresh → logout — и тесты видят экран логина. Перед
прогоном e2e остановите локальный backend или прогоняйте только `real/`. TV-режим
покрыт спеками `tv-login`, `tv-video`, `tv-artist`, `tv-speed` (включается
`?tv=1` и живёт в `localStorage`).

В продакшене собранный `dist/` отдаёт Go-сервер с того же origin
(`server.web_dist`, по умолчанию `/app/web` в Docker-образе), поэтому
cookie аутентификации остаются first-party, а CORS не нужен. Веб сознательно
поддерживает только same-origin API: `VITE_API_BASE` и отдельный origin
убраны, потому что `SameSite=Lax`-куки кросс-сайт не отправляются.
В `dev` и `preview` запросы идут через Vite-прокси.

## Offline

Web-клиент работает только в streaming-режиме: offline/downloads сознательно
не переносим из Flutter-легаси. Браузерный offline — отдельный проект
(Cache API/OPFS, квоты, управление кэшем), а не часть текущего веба.
В mobile это следующий этап после авторизации.

## Структура

- `src/api/` — клиент API и query-хуки.
- `src/components/` — общие компоненты оболочки.
- `src/features/` — экраны по фичам.
- `src/routes/` — файловые маршруты TanStack Router (`routeTree.gen.ts` генерируется).
- `src/sw.ts` — service worker для PWA.

## Правила

- Общение и комментарии — по-русски.
- Перед правками — skill `code-style`.
- `core` не импортирует DOM, роутер или Mantine: этот код потом переедет в общий пакет для React Native.
