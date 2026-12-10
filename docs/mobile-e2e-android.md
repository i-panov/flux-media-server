# Mobile E2E на Android

## Maestro (основной путь)

Maestro CLI — основной инструмент UI-регрессий: 18 flow в `.maestro/`
(`tabs`, `theme`, `video-player`, `audio-queue`, `search`, `trash`,
`upload`, `downloads` и др.).

```bash
# 1. Backend стенда: debug OTP, порт 8080, доступен с эмулятора.
# 2. APK установлен (для эмулятора — x86_64 release/debug).
# 3. Запуск:
make mobile-maestro                 # tabs + theme
make mobile-maestro FLOWS=.maestro/search.yaml   # отдельный flow
# либо напрямую:
SERVER_URL=http://10.0.2.2:8080/api ./scripts/maestro-e2e.sh .maestro/tabs.yaml
```

Особенности окружения:

- `~/.maestro` может быть read-only — скрипт выставляет
  `MAESTRO_OPTS=-Duser.home=<repo>/.maestro-home` (каталог gitignored), иначе
  CLI падает на распаковке зависимостей;
- APK для flow собирается с `EXPO_PUBLIC_API_BASE=http://10.0.2.2:8080/api`,
  чтобы после `clearState` приложение стартовало сконфигурированным и
  показывало `/login` (иначе открывается пустой `/server`);
- медиа-зависимые flow требуют подготовленной библиотеки: `scripts/seed-e2e-media.sh`
  копирует фикстуру в каталог видео, затем backend перезапускается со
  `scanner.enabled: true` (скан на старте);
- trash-flow требуют сидированной коллекции (списка коллекций в UI нет):
  `SEED_COLLECTION_ID=$(python3 scripts/seed-e2e-collection.py)` — скрипт
  идемпотентен (сносит одноимённый остаток прошлого прогона) и печатает id;
  `maestro-e2e.sh` пробрасывает его в flow через `-e SEED_COLLECTION_ID`.
  Коллекция открывается диплинком `flux://collections/<id>` (expo-router,
  scheme `flux`); навигация в корзину — через настройки (`settings-trash`),
  в загрузки — через `settings-downloads`. Экрана «Библиотеки» в приложении
  нет (удалён в 3f73959), flow на его id (`library-*`) переписаны.

Статус: 2026-12-10 все 18 flow прогнаны локально на `emulator-5556`
(два захода: базовый 6/18 выявил stale-селекторы под удалённый экран
«Библиотеки», повторный после чинок — 18/18);
CI-workflow `.github/workflows/mobile-e2e.yml` остаётся ручным
(`workflow_dispatch`, нужен KVM/эмулятор).

## Android TV

ТВ-приложение — тот же APK (`react-native-tvos`, `Platform.isTV`), но вход
идёт через device-code/QR, а навигация пультом. Покрытие — 4 flow:

| Flow | Что проверяет |
|---|---|
| `tv-login.yaml` | QR-экран → «Sign in with email» (`tv-qr-otp`) → OTP → TV-список |
| `tv-list.yaml` | preferred focus на первой строке, D-pad Down/Up, Center открывает |
| `tv-video.yaml` | D-pad Center открывает видео, seek с пульта (±10 c), play/pause, Back |
| `tv-favorites.yaml` | избранное на ТВ-деталях и возврат в список |

Стенд:

```bash
scripts/create-tv-avd.sh                  # AVD tv36 из system-images;android-36;android-tv
ANDROID_SDK_ROOT=$PWD/.android-sdk .android-sdk/emulator/emulator -avd tv36 \
  -no-window -no-snapshot -gpu swiftshader_indirect -noaudio -no-boot-anim
adb -s emulator-5554 install -r mobile/android/app/build/outputs/apk/release/app-release.apk
ANDROID_SERIAL=emulator-5554 PLATFORM=android ./scripts/maestro-e2e.sh .maestro/tv-login.yaml
```

Ограничения среды (проверено на android-tv эмуляторе):

- **медиа-клавиши:** одиночная `KEYCODE_MEDIA_PLAY_PAUSE` до приложения не
  доходит (её забирает MediaSession), а раздельные `KEYCODE_MEDIA_PLAY` и
  `KEYCODE_MEDIA_PAUSE` доходят. Раньше `useTVVideoRemote` понимал только
  `playPause`, поэтому на пультах с раздельными кнопками медиа-клавиши
  молчали — исправлено (`play`/`pause`/`longPlayPause`), маппинг покрыт
  `useTVVideoRemote.test.ts`, доставка проверена `adb shell input keyevent`.
  Maestro не умеет раздельные клавиши, поэтому в `tv-video.yaml` play/pause —
  тап по OSD, а seek — D-pad (он доходит и проверяется);
- D-pad Center нажимает то, что в фокусе. В OSD фокус теперь явно задан:
  у play/pause стоит `hasTVPreferredFocus`, иначе после исчезновения
  play-оверлея фокус не был определён и Center мог попасть в «Restart».
  В списке фокус проверяем селектором `focused: true`.

## Кросс-платформенность и CI

Один и тот же набор flow работает на Android и iOS: в `.maestro/` нет
платформенных команд (`pressKey`, `back`, `addMedia`), только id/текст и
тапы. Отличается лишь адрес стенда, который передаётся через `-e`:

| Платформа | SERVER_URL | Запуск |
|---|---|---|
| Android-эмулятор | `http://10.0.2.2:8080/api` | `make mobile-maestro` |
| iOS-симулятор | `http://localhost:8080/api` | `PLATFORM=ios ./scripts/maestro-e2e.sh .maestro/tabs.yaml` |
| Физическое устройство | LAN-адрес сервера | как выше, без `PLATFORM` |

CI `.github/workflows/mobile-e2e.yml` содержит два ручных job:

- **`maestro-android`** — эмулятор + debug APK + Metro, flow `tabs`/`theme`;
- **`maestro-ios`** (experimental, `workflow_dispatch` + input `ios`) —
  `macos-15`, `expo prebuild -p ios`, `pod install`, `xcodebuild -sdk
  iphonesimulator`, boot симулятора, тот же Maestro-набор. macOS-минуты
  бесплатны для публичных репозиториев. **На раннере не проверялся**:
  имена схемы/симулятора (`Flux`, `iPhone 16`) могут потребовать правки.

Что ещё умеет Maestro и куда это ложится:

- **Android TV** — `pressKey: Remote Dpad Up/Down/Left/Right/Center`, то есть
  TV-режим можно гонять на TV-AVD отдельным flow (не сделано);
- **Web** — Maestro умеет браузеры (`-p web`, `--headless`, `--screen-size`),
  но для web уже есть Playwright (252 unit + e2e), дублировать не планируем;
- **Условия по платформе** (`runFlow: when: platform: iOS`) позволяют держать
  различия в одном flow, когда они появятся (системные диалоги, back).

Локально проверены на Android: `tabs`, `theme`, `video-detail`,
`video-player` (2026-12-10). Остальные flow требуют подготовленных данных
(аудио, коллекции, загрузка, корзина).

## Ручной харнес через `android_*` (fallback)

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

# 3. Тестовый конфиг: копия backend/configs/config.example.yaml.
# Оригинал config.yaml (gitignored) не трогаем.
cp backend/configs/config.example.yaml backend/data/e2e-tmp/config.yaml
# Далее в копии правим ключи (см. требования ниже).

# 4. Запуск (из корня репо):
./backend/data/e2e-tmp/flux-server -config ./backend/data/e2e-tmp/config.yaml
curl -s http://127.0.0.1:8080/api/health
# {"data":{"status":"ok","version":"1.0.40"}}
```

Требования к тестовому конфигу (все проверены чтением
`backend/configs/config.example.yaml` и `backend/internal/config/config.go`):

- `auth.jwt_secret`: сгенерировать командой `openssl rand -base64 48`.
  Длина **не менее 32 символов обязательна**: `config.go` отвергает более
  короткий секрет ошибкой `jwt_secret must be at least 32 characters`,
  сервер в этом случае не стартует.
- `server.debug: true` — OTP возвращается в ответе `request-code`.
- `server.env: "dev"`, `auth.allow_unknown_email: true` — первый
  зарегистрировавшийся на пустом инстансе становится админом (ожидаемо).
- `server.cors_origins`: оставить пустым. Стенд ходит на backend напрямую
  (`http://10.0.2.2:8080` с эмулятора / `http://127.0.0.1:8080` с хоста,
  в т.ч. через `adb reverse`), это same-origin доступ — CORS не нужен.
  Пустое значение означает «same-origin only, middleware не регистрируем».
- Детерминированный стенд — фоновые задачи выключены:
  `scanner.enabled: false`, `scanner.watch_enabled: false`.
- Все файловые пути — абсолютные, внутри `backend/data/e2e-tmp/`:
  `database.path`, `media.video_path`, `media.audio_path`,
  `media.image_path`, `media.thumbnail_path`, `storage.originals_dir`,
  `storage.temp_dir`. Порт — `server.port: 8080`.

Замечания стенда:

- `ffmpeg`/`ffprobe` в этой среде **отсутствуют** (сервер так и пишет в лог:
  `extract queue: ffmpeg/ffprobe not in PATH`). Поэтому видео/аудио для
  списков не засевались; jpg/png как мем — валидный путь: `image` —
  первоклассный тип медиа (`media.image_path`, `type=image` в API списков),
  а пустые состояния списков video/audio — валидные чек-поинты пустого
  состояния UI.
- Первый зарегистрировавшийся пользователь на пустом инстансе с
  `allow_unknown_email: true` становится админом — это ожидаемо.

## 2. Чек-лист mobile smoke

| #   | Шаг (Task 5.17: `docs/plans/2026-12-07-phase-5-hygiene.md`) | Как проверяется (device)                                  | Статус 2026-12-08 |
| --- | ----------------------------------------------------------- | --------------------------------------------------------- | ----------------- |
| D1  | Старт приложения                                            | `android_app start app.lib.flux/.MainActivity`, скриншот  | **BLOCKED** — нативный краш (см. §4) |
| D2  | Табы видны (video/audio/memes/settings)                     | `android_ui` — нижняя навигация                           | **BLOCKED** (зависит от D1) |
| D3  | Поиск + сортировка списков                                  | ввести `q`, переключить asc/desc, `android_ui`            | **BLOCKED** (зависит от D1) |
| D4  | Плеер: play / pause / seek                                  | открыть медиа, кнопки плеера, seek-бар                    | **BLOCKED** (зависит от D1) |
| D5  | Upload с прогрессом                                         | экран upload, прогресс-бар, появление в списке            | **BLOCKED** (зависит от D1) |
| D6  | Лог без крашей приложения                                   | `android_log --crash`, отсутствие `FATAL EXCEPTION: app.lib.flux` | **FAIL** — краш есть (см. §4) |
| B1  | health                                                      | `GET /api/health` → `{"status":"ok"}`                     | ✅ `1.0.40` |
| B2  | auth: request-code → verify-code → me                        | debug-OTP из ответа, Bearer-токен, `GET /api/auth/me`     | ✅ |
| B3  | Списки video / audio / image (пустые = валидно)             | `GET /api/media?type=…&limit=24&offset=0&sort=desc`        | ✅ `total:0` × 3 |
| B4  | Поиск + сортировка (пустой запрос)                          | `GET /api/media?type=video&q=zxqtest&sort=asc`            | ✅ `total:0` |
| B5  | Upload мема + опрос прогресса (`/media/uploads/:id`)        | `POST /api/media/upload` (multipart `file=@…png`) → `done`, `media.id=1` | ✅ |
| B6  | Списки после upload: мем в `type=image`                     | повтор B3 для image → 1 элемент                           | ✅ |
| B7  | Поиск находит залитое (`q=icon`)                            | `GET /api/media?type=image&q=icon` → 1 элемент            | ✅ |
| B8  | Детали + 404 для несуществующего id                         | `GET /api/media/1` → 200; `GET /api/media/9999` → 404     | ✅ |
| B9  | Стрим мема (аналог источника плеера)                        | `GET /api/media/1/stream` → 200 `image/png`, 157747 байт  | ✅ |
| B10 | Избранное и корзина (табы Favorites/Trash)                  | `POST /api/media/1/favorite` → 201; `GET /api/favorites` — элемент есть; `GET /api/trash` — пусто | ✅ |
| B11 | Лог сервера без паник/5xx за прогон                         | access-лог: только ожидаемые 404 (пробы); `panic`/`fatal` нет | ✅ (с оговоркой §3) |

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
  1. Собрать debug-APK с ABI `x86_64` для эмулятора. Точное имя ABI —
     `x86_64` (как в job «Build debug APK (x86_64)» файла
     `.github/workflows/mobile-e2e.yml`), не `x86_64-v8a`:
     ```bash
     cd mobile/android && ORG_GRADLE_PROJECT_reactNativeArchitectures=x86_64 ./gradlew assembleDebug
     ```
     Нужны JDK 17+ (проверено на JDK 21) + Android SDK/NDK локально.
     Если `~/.gradle` read-only (как в песочнице), wrapper не сможет писать
     lock-файл дистрибутива — запускать распакованный Gradle напрямую,
     кеши в writable-каталог (лишние 120 МБ дистрибутива не качаются):
     ```bash
     GRADLE_USER_HOME=/tmp/gradle-home \
       /home/ilya/.gradle/wrapper/dists/gradle-9.4.1-bin/*/gradle-9.4.1/bin/gradle \
       -p mobile/android assembleDebug \
       -PreactNativeArchitectures=x86_64
     ```
     Сборка с нуля тянет сотни МБ зависимостей и компилирует натив —
     закладывать десятки минут; прерывание не портит `android/`. Каталог `mobile/android/`
     генерируется командой `npx expo prebuild --platform android` и в git
     не входит (проверено: `git ls-files mobile/android` пуст); если
     каталога нет — сначала выполнить prebuild из `mobile/`, затем сборку.
     Выходной путь APK: `mobile/android/app/build/outputs/apk/debug/app-debug.apk`.
     Установить через `android_app install <путь к APK>` и повторить D1.
     Сборка с нуля по таймбоку (1ч+) в этом прогоне не запускалась сознательно.
  2. Либо прогнать на ARM-эмуляторе/физическом устройстве, где arm64-APK
     запускается.
- До этого D1–D6 остаются заблокированными; B1–B11 покрывают все
  потребляемые mobile контракты со стороны сервера.

## 5. Повторяемость

1. Поднять стенд по §1 (конфиг — копия `config.example.yaml` с правками:
   сгенерированный `jwt_secret`, пустой `cors_origins`, выключенный сканер,
   абсолютные пути в `backend/data/e2e-tmp/`).
2. Прогнать B1–B11 curl'ами ниже (email любой, OTP придёт в ответе
   благодаря `debug: true`; эмиттер запросов ходит на `http://127.0.0.1:8080`
   с хоста, эмулятор — на `http://10.0.2.2:8080`). Токен один раз сохраняется
   в переменную окружения `TOKEN` и переиспользуется всеми вызовами
   с `Authorization: Bearer $TOKEN`.

   ```bash
   BASE=http://127.0.0.1:8080
   EMAIL=e2e-mobile@local.test

   # B1. health.
   curl -s $BASE/api/health
   # {"data":{"status":"ok","version":"1.0.40"}}

   # B2. auth: запросить код (debug-OTP вернётся в ответе) и обменять на токен.
   CODE=$(curl -s -X POST $BASE/api/auth/request-code \
     -H 'Content-Type: application/json' \
     -d '{"email":"'"$EMAIL"'"}' \
     | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['code'])")
   TOKEN=$(curl -s -X POST $BASE/api/auth/verify-code \
     -H 'Content-Type: application/json' \
     -d '{"email":"'"$EMAIL"'","code":"'"$CODE"'"}' \
     | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['token'])")

   # B2 (продолжение). me.
   curl -s $BASE/api/auth/me -H "Authorization: Bearer $TOKEN"

   # B3. Списки video / audio / image (пустые = валидно).
   curl -s "$BASE/api/media?type=video&limit=24&offset=0&sort=desc" -H "Authorization: Bearer $TOKEN"
   curl -s "$BASE/api/media?type=audio&limit=24&offset=0&sort=desc" -H "Authorization: Bearer $TOKEN"
   curl -s "$BASE/api/media?type=image&limit=24&offset=0&sort=desc" -H "Authorization: Bearer $TOKEN"

   # B4. Поиск + сортировка (пустой запрос — валиден).
   curl -s "$BASE/api/media?type=video&q=zxqtest&limit=24&offset=0&sort=asc" -H "Authorization: Bearer $TOKEN"

   # B5. Upload мема + опрос прогресса (первый пользователь — админ, см. §1).
   curl -s -X POST $BASE/api/media/upload \
     -H "Authorization: Bearer $TOKEN" \
     -F file=@mobile/assets/icon.png
   # {"data":{"job_id":1,"job_type":"upload"}}
   curl -s $BASE/api/media/uploads/1 -H "Authorization: Bearer $TOKEN"
   # ... "status":"done","media":{"id":1,...}

   # B6. Список image после upload — 1 элемент.
   curl -s "$BASE/api/media?type=image&limit=24&offset=0&sort=desc" -H "Authorization: Bearer $TOKEN"

   # B7. Поиск находит залитое.
   curl -s "$BASE/api/media?type=image&q=icon&limit=24&offset=0&sort=desc" -H "Authorization: Bearer $TOKEN"

   # B8. Детали + 404 для несуществующего id.
   curl -s $BASE/api/media/1 -H "Authorization: Bearer $TOKEN"
   curl -s -o /dev/null -w '%{http_code}\n' $BASE/api/media/9999 -H "Authorization: Bearer $TOKEN"
   # 404

   # B9. Стрим мема (аналог источника плеера).
   curl -s -o /dev/null -w '%{http_code} %{content_type} %{size_download}\n' \
     $BASE/api/media/1/stream -H "Authorization: Bearer $TOKEN"
   # 200 image/png 157747

   # B10. Избранное и корзина (табы Favorites/Trash).
   curl -s -X POST $BASE/api/media/1/favorite -H "Authorization: Bearer $TOKEN"
   # 201
   curl -s $BASE/api/favorites -H "Authorization: Bearer $TOKEN"
   curl -s $BASE/api/trash -H "Authorization: Bearer $TOKEN"
   # {"data":{"collections":[],"media":[]}}
   ```

3. Когда появится x86_64-сборка или ARM-девайс — прогнать D1–D6:
   старт → табы в `android_ui` → поиск `q` + toggle asc/desc →
   плеер play/pause/seek → upload с опросом `/media/uploads/:id` →
   `android_log --crash` без `FATAL EXCEPTION: app.lib.flux`
   (любой такой краш = блокер релиза).
4. Скриншоты складывать через `android_screenshot` и указывать пути в отчёте.
