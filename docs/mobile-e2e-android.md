# Mobile E2E (Android) — чек-лист smoke и харнес через android_*-инструменты

Ветка: `feat/phase-5-hygiene`. Backend: `1.0.40` (`GET /api/health`).
Дата прогона: 2026-12-08. Эмулятор: `emulator-5556`
(`sdk_gphone64_x86_64`, Android API уровня эмулятора по умолчанию).

> Статус прогона 2026-12-08: **DONE_WITH_CONCERNS**.
> Backend-часть харнеса — зелёная. Device-часть — **BLOCKED**:
> установленный APK собран только под `arm64-v8a`, на x86_64-эмуляторе
> приложение падает в `onCreate` (SoLoader: `couldn't find DSO to load:
> libreactnative.so`). Это тот самый fallback из плана (старый arm64-APK
> от 4 декабря не встаёт на x86_64-эмулятор) — зафиксирован логом краша,
> а не предположением.

## 1. Подготовка стенда

Эмулятор ходит на хост через `10.0.2.2`, поэтому backend слушает `0.0.0.0:8080`,
а mobile в настройках сервера указывает `http://10.0.2.2:8080`.

```bash
# 1. Эмулятор виден?
# (инструмент android_device list)
# List of devices attached
# emulator-5556  device product:sdk_gphone64_x86_64 ...

# 2. Backend ветки: сборка (CGO обязателен для mattn/go-sqlite3).
# GOCACHE по умолчанию (~/.cache/go-build) в этой среде read-only —
# подменяем на каталог внутри workspace.
export PATH=$PATH:/usr/local/go/bin
export GOCACHE=$PWD/backend/data/e2e-tmp/gocache  # backend/data/ в .gitignore
cd backend && CGO_ENABLED=1 go build -o data/e2e-tmp/flux-server ./cmd/server

# 3. Тестовый конфиг: копия backend/configs/config.example.yaml с правками:
#    server.env: "dev", server.debug: true (OTP возвращается в ответе),
#    длинный auth.jwt_secret, auth.allow_unknown_email: true,
#    абсолютные пути database.path / media.* / storage.* в backend/data/e2e-tmp/,
#    порт 8080. Оригинал config.yaml (gitignored) не трогаем.

# 4. Запуск (из корня репо):
./backend/data/e2e-tmp/flux-server -config ./backend/data/e2e-tmp/config.yaml
curl -s http://127.0.0.1:8080/api/health
# {"data":{"status":"ok","version":"1.0.40"}}
```

Замечания стенда:

- `ffmpeg`/`ffprobe` в этой среде **отсутствуют** (сервер так и пишет в лог:
  `extract queue: ffmpeg/ffprobe not in PATH`). Поэтому видео/аудио для
  списков не засевались; jpg/png как мем — валидный путь (план это допускает),
  пустые состояния списков — валидные чек-поинты.
- Первый зарегистрировавшийся пользователь на пустом инстансе с
  `allow_unknown_email: true` становится админом — это ожидаемо.

## 2. Чек-лист mobile smoke

| #   | Шаг (план, Task 5.17)                              | Как проверяется (device)                                  | Статус 2026-12-08 |
| --- | -------------------------------------------------- | --------------------------------------------------------- | ----------------- |
| D1  | Старт приложения                                   | `android_app start app.lib.flux/.MainActivity`, скриншот  | **BLOCKED** — нативный краш (см. §4) |
| D2  | Табы видны (video/audio/memes/settings)            | `android_ui` — нижняя навигация                           | **BLOCKED** (зависит от D1) |
| D3  | Поиск + сортировка списков                         | ввести `q`, переключить asc/desc, `android_ui`            | **BLOCKED** (зависит от D1) |
| D4  | Плеер: play / pause / seek                         | открыть медиа, кнопки плеера, seek-бар                    | **BLOCKED** (зависит от D1) |
| D5  | Upload с прогрессом                                | экран upload, прогресс-бар, появление в списке            | **BLOCKED** (зависит от D1) |
| D6  | Лог без крашей приложения                          | `android_log --crash`, отсутствие `FATAL EXCEPTION: app.lib.flux` | **FAIL** — краш есть (см. §4) |
| B1  | health                                             | `GET /api/health` → `{"status":"ok"}`                     | ✅ `1.0.40` |
| B2  | auth: request-code → verify-code → me               | debug-OTP из ответа, Bearer-токен, `GET /api/auth/me`     | ✅ |
| B3  | Списки video / audio / image (пустые = валидно)    | `GET /api/media?type=…&limit=24&offset=0&sort=desc`        | ✅ `total:0` × 3 |
| B4  | Поиск + сортировка (пустой запрос)                 | `GET /api/media?type=video&q=zxqtest&sort=asc`            | ✅ `total:0` |
| B5  | Upload мема + опрос прогресса (`/media/uploads/:id`) | `POST /api/media/upload` (multipart `file=@…png`) → `done`, `media.id=1` | ✅ |
| B6  | Списки после upload: мем в `type=image`            | повтор B3 для image → 1 элемент                           | ✅ |
| B7  | Поиск находит залитое (`q=icon`)                   | `GET /api/media?type=image&q=icon` → 1 элемент            | ✅ |
| B8  | Детали + 404 для несуществующего id                | `GET /api/media/1` → 200; `GET /api/media/9999` → 404     | ✅ |
| B9  | Стрим мема (аналог источника плеера)               | `GET /api/media/1/stream` → 200 `image/png`, 157747 байт  | ✅ |
| B10 | Избранное и корзина (табы Favorites/Trash)         | `POST /api/media/1/favorite` → 201; `GET /api/favorites` — элемент есть; `GET /api/trash` — пусто | ✅ |
| B11 | Лог сервера без паник/5xx за прогон                | access-лог: только ожидаемые 404 (пробы); `panic`/`fatal` нет | ✅ (с оговоркой §3) |

Контракты выше — ровно те, что потребляет mobile:
списки — `useVideoList`/`useAudioList`/`useImageList` (`mobile/src/api/media.ts`)
через shared `fetchMediaList` (`packages/shared/src/core/media.ts`,
`GET /media?type=&q=&limit=&offset=&sort=`); детали — `useMedia`
(`GET /media/:id`); upload — `POST /api/media/upload` + опрос
`/api/media/uploads/:id`; плеер — `streamPath` (`/media/:id/stream`,
`mobile/src/media/source.ts`).

## 3. Результаты backend-прогона 2026-12-08 (детали)

- `POST /api/auth/request-code {"email":"e2e-mobile@local.test"}` →
  `{"data":{"code":"280099","message":"Code sent successfully"}}`.
- `POST /api/auth/verify-code` → `token` (263 символа) + `refresh_token`;
  `user: {id:1, is_admin:true}` — первый пользователь стал админом, ожидаемо.
- Пустые списки video/audio/image и поиск `q=zxqtest` → `total:0` (валидно).
- Upload `mobile/assets/icon.png` (157747 байт, `image/png`, поле `file`):
  `{"data":{"job_id":1,"job_type":"upload"}}`; первый же опрос
  `GET /api/media/uploads/1` → `status: done`, `media: {id:1, title:"icon",
  type:"image", file_size:157747}`.
- `GET /api/media?type=image` и `?q=icon` — по 1 элементу; `GET /api/media/1`
  — 200; `GET /api/media/9999` — 404; `GET /api/media/1/stream` —
  `200 image/png 157747`; `GET /api/media/1/thumb` — **404**:
  превью не сгенерировано, т.к. нет ffmpeg (`thumb: ffmpeg image …:
  executable file not found in $PATH`, плюс `width:0,height:0` у записи —
  ffprobe тоже отсутствует). Для smoke некритично (клиент покажет
  заглушку), но на стенде с видео/аудио без ffmpeg делать нечего —
  фиксирую как concern.
- `POST /api/media/1/favorite` → 201; `GET /api/favorites` — элемент есть;
  `GET /api/trash` — `{"collections":[],"media":[]}`.
- Лог сервера: паник и `FATAL` нет; 5xx нет; 404 только от intentional-проб
  (`/media/9999`, `/media/1/thumb`).

Артефакты прогона (вне git, пути для отчёта):

- Скриншот эмулятора после попытки старта: `/home/ilya/Public/flux-launch-01.png`
  (домашний экран — приложение не открылось, что согласуется с крашем).
- Временный стенд лежал в `backend/data/e2e-tmp/` (gitignored, после прогона
  удалён: бинарь, `config.yaml`, БД, логи, токен).

## 4. BLOCKED: почему device-шаги не выполнены

- Установлен пакет `app.lib.flux` (единственный сторонний пакет на эмуляторе).
  APK `mobile/android/app/build/outputs/apk/release/app-release.apk`
  (42 МБ, 4 декабря) содержит **только** `lib/arm64-v8a/*.so`
  (`libreactnative.so`, Hermes и др.), `lib/x86_64` отсутствует.
- Старт `app.lib.flux/.MainActivity` на `emulator-5556` (x86_64) → мгновенный
  нативный краш в `MainApplication.onCreate`, лог `android_log --crash`:

  ```text
  E/AndroidRuntime(20285): FATAL EXCEPTION: main
  E/AndroidRuntime(20285): Process: app.lib.flux, PID: 20285
  E/AndroidRuntime(20285): ou5: couldn't find DSO to load: libreactnative.so
  E/AndroidRuntime(20285):   SoSource 0: ApplicationSoSource[.../lib/arm64 flags = 0]
  E/AndroidRuntime(20285):   SoSource 1: DirectApkSoSource[.../base.apk!/lib/x86_64]
  E/AndroidRuntime(20285):   Native lib dir: [...]/lib/arm64
  ```

  Рантайм ищет `lib/x86_64` в APK, его там нет — несовместимость ABI,
  а не баг приложения. Краш произошёл до любого JS-кода, поэтому скриншот
  показывает просто домашний экран.

- Что разблокирует device-шаги (на выбор, по возрастанию цены):
  1. Собрать APK с `x86_64` ABI для эмулятора
     (`ORG_GRADLE_PROJECT_reactNativeArchitectures=x86_64-v8a` из
     `mobile/android`, нужен JDK 17 + SDK/NDK локально) — сборка с нуля
     по таймбоку (1ч+) в этом прогоне не запускалась сознательно.
  2. Либо прогнать на ARM-эмуляторе/физическом устройстве, где arm64-APK
     запускается.
- До этого D1–D6 остаются заблокированными; B1–B11 покрывают все
  потребляемые mobile контракты со стороны сервера.

## 5. Повторяемость

1. Поднять стенд по §1 (конфиг — копия `config.example.yaml` с правками).
2. Прогнать B1–B11 curl'ами из §2–§3 (email любой, OTP придёт в ответе
   благодаря `debug: true`; эмулятор ходит на `http://10.0.2.2:8080`).
3. Когда появится x86_64-сборка или ARM-девайс — прогнать D1–D6:
   старт → табы в `android_ui` → поиск `q` + toggle asc/desc →
   плеер play/pause/seek → upload с опросом `/media/uploads/:id` →
   `android_log --crash` без `FATAL EXCEPTION: app.lib.flux`
   (любой такой краш = блокер релиза).
4. Скриншоты складывать через `android_screenshot` и указывать пути в отчёте.
