# Phase 1 (Backend P1) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Устранить три P1-безопасности backend (SSRF media-loader, голый SHA-256 кодов, захват админа) с тестами и зелёными воротами, независимым релизом backend.

**Architecture:** P1-1 уже внедрён (коммит `653d221`) и в плане отмечен выполненным. Остаток: P1-2 (pepper через HMAC, конфиг → репозиторий → хендлеры) и P1-3 (только доки + warn-лог, поведения API не меняет). Каждый таск — TDD: падающий тест → минимальный код → зелёные тесты → коммит.

**Tech Stack:** Go 1.27, Fiber, GORM, SQLite (CGO). Команды из корня репозитория, если не сказано иное. В этой песочнице `~/.cache` read-only — к тестам добавлять `GOCACHE=/tmp/gocache-flux`; на обычной машине переменная не нужна.

---

## File Structure

- Modify: `backend/internal/config/config.go` — поле `DevicePepper`, env `FLUX_DEVICE_PEPPER`, дефолт = `jwt_secret`.
- Test: `backend/internal/config/config_test.go` — дефолт, явное значение, env.
- Modify: `backend/internal/repository/device_auth.go` — поле `pepper`, HMAC, метод `HashCode`, удалить голый `HashDeviceCode`.
- Modify: `backend/internal/repository/interfaces.go` — `HashCode` в интерфейс `DeviceAuthRepository`.
- Modify: `backend/internal/repository/device_auth_test.go` — конструктор с pepper, `store.HashCode`, новый тест HMAC.
- Modify: `backend/internal/handlers/auth.go` — 5 вызовов на `h.deviceAuthRepo.HashCode`.
- Modify: `backend/internal/app/app.go` — pepper в конструктор; warn P1-3 + helper.
- Test: `backend/internal/app/app_test.go` — таблица warn.
- Modify: `backend/configs/config.example.yaml`, `README.md` — инструкция P1-3.
- Done (reference): `backend/internal/services/media_loader.go`, `backend/internal/services/media_loader_ssrf_test.go` — коммит `653d221`.

---

## Task 0: P1-1 SSRF — уже выполнено

Шаг внедрён и принят: helper `resolveLoaderDownloadURL`, `downloadTimeout` 30 мин, `CheckRedirect` same-host, 5 тестов, `go test ./internal/...` зелёный, `golangci-lint` 0 issues, Semgrep 0 findings, коммит `653d221`. Действий не требует. Дальнейшие таски его не трогают.

---

### Task 1: `DevicePepper` в конфиге

**Files:**
- Modify: `backend/internal/config/config.go:51-61` (структура), `:177-188` (env), `:210-224` (дефолты)
- Test: `backend/internal/config/config_test.go` (добавить 2 функции)

- [ ] **Step 1: Write the failing test**

Добавить в конец `backend/internal/config/config_test.go`:

```go
func TestLoadDevicePepperDefaultsToJWTSecret(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	yamlContent := `
server:
  env: "dev"
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
  smtp:
    host: "smtp.test.com"
    port: 587
    username: "test@test.com"
    password: "test-pass"
    from: "Test <test@test.com>"
`
	require.NoError(t, os.WriteFile(configPath, []byte(yamlContent), 0644))
	cfg, err := Load(configPath)
	require.NoError(t, err)
	require.Equal(t, "test-secret-that-is-at-least-32-chars", cfg.Auth.DevicePepper)
}

func TestLoadDevicePepperExplicitAndEnv(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	yamlContent := `
server:
  env: "dev"
database:
  path: "./test.db"
auth:
  jwt_secret: "test-secret-that-is-at-least-32-chars"
  device_pepper: "explicit-pepper-value"
  smtp:
    host: "smtp.test.com"
    port: 587
    username: "test@test.com"
    password: "test-pass"
    from: "Test <test@test.com>"
`
	require.NoError(t, os.WriteFile(configPath, []byte(yamlContent), 0644))
	cfg, err := Load(configPath)
	require.NoError(t, err)
	require.Equal(t, "explicit-pepper-value", cfg.Auth.DevicePepper)

	t.Setenv("FLUX_DEVICE_PEPPER", "env-pepper-value")
	cfg, err = Load(configPath)
	require.NoError(t, err)
	require.Equal(t, "env-pepper-value", cfg.Auth.DevicePepper)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/config/ -run 'TestLoadDevicePepper' -count=1 -v`
Expected: FAIL — `cfg.Auth.DevicePepper` undefined (не компилируется) или пусто.

- [ ] **Step 3: Write minimal implementation**

В `backend/internal/config/config.go`:

(a) Поле структуры (после `AllowUnknownEmail`):
```go
	AllowedEmails     []string   `yaml:"allowed_emails"`
	AllowUnknownEmail bool       `yaml:"allow_unknown_email"`
	// DevicePepper — секрет для HMAC хэшей device/user кодов. Пусто —
	// используется jwt_secret (дефолт выставляется в Load ниже).
	DevicePepper      string     `yaml:"device_pepper"`
	SMTP              SMTPConfig `yaml:"smtp"`
```

(b) Env-оверрайд (после блока `FLUX_SMTP_PASSWORD`):
```go
	if v := os.Getenv("FLUX_DEVICE_PEPPER"); v != "" {
		cfg.Auth.DevicePepper = v
	}
```

(c) Дефолт (после блока `MaxOTPEntries`, рядом с остальными auth-дефолтами):
```go
	if cfg.Auth.DevicePepper == "" {
		cfg.Auth.DevicePepper = cfg.Auth.JWTSecret
	}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/config/ -count=1`
Expected: PASS (включая старые `TestLoadConfig`, `loadcheck`).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/config/config.go backend/internal/config/config_test.go
git commit -m "feat(config): device_pepper для HMAC хэшей кодов, дефолт jwt_secret"
```

---

### Task 2: HMAC в репозитории и тесты

**Files:**
- Modify: `backend/internal/repository/device_auth.go` (структура, конструктор, хэш, удалить старый)
- Modify: `backend/internal/repository/interfaces.go` (метод в интерфейс)
- Modify: `backend/internal/repository/device_auth_test.go` (конструктор, вызовы, новый тест)

- [ ] **Step 1: Write the failing test**

Заменить оба конструктора в `device_auth_test.go` (`TestDeviceAuthApproveConsume`,
`TestDeviceAuthRejectsExpiredAndPendingConsume`):
`NewDeviceAuthRepository(db)` → `NewDeviceAuthRepository(db, "test-pepper")`,
все `HashDeviceCode(` → `store.HashCode(`. Добавить новую функцию:

```go
func TestHashDeviceCodeWithPepper(t *testing.T) {
	a := HashDeviceCodeWithPepper("123456", "pepper-one")
	b := HashDeviceCodeWithPepper("123456", "pepper-one")
	require.Equal(t, a, b)

	c := HashDeviceCodeWithPepper("123456", "pepper-two")
	require.NotEqual(t, a, c)

	// legacy: голый SHA-256 считаем локально — продуктовой функции больше нет.
	sum := sha256.Sum256([]byte("123456"))
	legacy := hex.EncodeToString(sum[:])
	require.NotEqual(t, legacy, a)
	require.Len(t, a, 64)
}
```

Добавить в импорты теста `"crypto/sha256"` и `"encoding/hex"`.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/repository/ -run 'TestHashDeviceCodeWithPepper|TestDeviceAuth' -count=1`
Expected: FAIL — не компилируется (`HashDeviceCodeWithPepper`, `HashCode`, конструктор с 2 аргументами не существуют).

- [ ] **Step 3: Write minimal implementation**

В `backend/internal/repository/device_auth.go`:

(a) Импорт: добавить `"crypto/hmac"` (остальные `crypto/sha256`, `encoding/hex` уже есть).

(b) Структура и конструктор:
```go
type DeviceAuthStore struct {
	db     *gorm.DB
	pepper string
}

func NewDeviceAuthRepository(db *gorm.DB, pepper string) *DeviceAuthStore {
	return &DeviceAuthStore{db: db, pepper: pepper}
}
```

(c) Заменить функцию `HashDeviceCode` на:
```go
// HashDeviceCodeWithPepper — HMAC-SHA256 с серверным pepper. Pepper не лежит
// в БД, поэтому дамп БД без конфига для офлайн-брутфорса бесполезен.
func HashDeviceCodeWithPepper(raw, pepper string) string {
	mac := hmac.New(sha256.New, []byte(pepper))
	mac.Write([]byte(raw))
	return hex.EncodeToString(mac.Sum(nil))
}

// HashCode считает хэш с pepper инстанса: хендлеры не трогают секрет напрямую.
func (r *DeviceAuthStore) HashCode(raw string) string {
	return HashDeviceCodeWithPepper(raw, r.pepper)
}
```

Старую `HashDeviceCode` удалить целиком.

(d) В `backend/internal/repository/interfaces.go`, в интерфейс `DeviceAuthRepository` добавить строку:
```go
	HashCode(raw string) string
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/repository/ -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/repository/device_auth.go backend/internal/repository/interfaces.go backend/internal/repository/device_auth_test.go
git commit -m "feat(security): HMAC-SHA256 с pepper для device/user кодов"
```

---

### Task 3: Хендлеры и wiring

**Files:**
- Modify: `backend/internal/handlers/auth.go` (5 точек)
- Modify: `backend/internal/app/app.go:283` (1 строка)

- [ ] **Step 1: Replace the five call sites**

1. Создание пары кодов:
```go
		_, err = h.deviceAuthRepo.Create(
			c.UserContext(),
			repository.HashDeviceCode(deviceCode),
			repository.HashDeviceCode(userCode),
```
→
```go
		_, err = h.deviceAuthRepo.Create(
			c.UserContext(),
			h.deviceAuthRepo.HashCode(deviceCode),
			h.deviceAuthRepo.HashCode(userCode),
```

2. `InspectDevice`:
```go
	hash := repository.HashDeviceCode(code)
```
→
```go
	hash := h.deviceAuthRepo.HashCode(code)
```

3. `ApproveDevice`: та же замена, что в п.2 (своя копия строки в функции).

4. `DeviceToken`:
```go
	record, err := h.deviceAuthRepo.FindByDeviceCode(ctx, repository.HashDeviceCode(req.DeviceCode))
```
→
```go
	record, err := h.deviceAuthRepo.FindByDeviceCode(ctx, h.deviceAuthRepo.HashCode(req.DeviceCode))
```

5. `app.go`:
```go
	deviceAuthRepo := repository.NewDeviceAuthRepository(db)
```
→
```go
	deviceAuthRepo := repository.NewDeviceAuthRepository(db, cfg.Auth.DevicePepper)
```

Импорт `repository` в `auth.go` остаётся (ошибки `ErrDeviceCodeInvalid`/`ErrDeviceCodeConsumed`, типы в сигнатурах). Проверить: `grep -rn "HashDeviceCode(" backend/internal --include="*.go"` обязан вернуть пусто.

- [ ] **Step 2: Run build and package tests**

Run:
```bash
cd backend && go build ./... && go test ./internal/handlers/ ./internal/app/ -count=1
```
Expected: PASS. Если handler-тесты device-flow падают из-за pepper — смотреть текст ошибки: легитимная причина только `HashCode` на несуществующем репозитории в тестовом конструкте (моки `DeviceAuthRepository` отсутствуют — проверено grep: только реальные использования).

- [ ] **Step 3: Commit**

```bash
git add backend/internal/handlers/auth.go backend/internal/app/app.go
git commit -m "feat(security): хендлеры считают хэши кодов через pepper инстанса"
```

---

### Task 4: P1-3 — доки и warn-лог

**Files:**
- Modify: `backend/configs/config.example.yaml` (комментарий)
- Modify: `README.md` (1 bullet)
- Modify: `backend/internal/app/app.go` (helper + вызов после settings-блока)
- Test: `backend/internal/app/app_test.go` (таблица)

- [ ] **Step 1: Write the failing test**

Добавить в `backend/internal/app/app_test.go` (тот же пакет, что `app.go`):
```go
func TestShouldWarnOpenRegistration(t *testing.T) {
	cases := map[string]struct {
		allow bool
		count int64
		want  bool
	}{
		"open and empty warns":     {allow: true, count: 0, want: true},
		"open with users is quiet": {allow: true, count: 3, want: false},
		"closed and empty is quiet": {allow: false, count: 0, want: false},
		"closed with users is quiet": {allow: false, count: 5, want: false},
	}
	for name, tc := range cases {
		require.Equal(t, tc.want, shouldWarnOpenRegistration(tc.allow, tc.count), name)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/app/ -run TestShouldWarnOpenRegistration -count=1`
Expected: FAIL — `shouldWarnOpenRegistration` undefined.

- [ ] **Step 3: Write minimal implementation**

(a) В `backend/internal/app/app.go`, рядом с конструктором (перед `func New` или сразу после), добавить:
```go
// shouldWarnOpenRegistration — true, когда открытая регистрация грозит отдать
// админа первому встречному: в БД ещё нет ни одного пользователя.
func shouldWarnOpenRegistration(allowUnknownEmail bool, userCount int64) bool {
	return allowUnknownEmail && userCount == 0
}
```

(b) Вызов — после settings-блока (`SetAutoCleanup`), перед очередью загрузок:
```go
	// Открытая регистрация на пустом инстансе отдаёт админа первому
	// зарегистрировавшемуся. Предупреждение, не фатал: старт продолжается.
	if count, err := userRepo.Count(context.Background()); err == nil {
		if shouldWarnOpenRegistration(cfg.Auth.AllowUnknownEmail, count) {
			log.Printf("auth: WARNING: allow_unknown_email is enabled but no users exist yet — the first registered user will become admin; set allowed_emails first")
		}
	}
```

Перед шагом убедиться, что в `app.go` переменная называется `userRepo` и интерфейс имеет `Count`:
```bash
grep -n "userRepo :=\|userRepo =" backend/internal/app/app.go | head -3
grep -n "Count(ctx" backend/internal/repository/interfaces.go backend/internal/repository/user.go
```

(c) `backend/configs/config.example.yaml` — заменить комментарий:
```yaml
  # allow_unknown_email: true lets ANYONE register an account. The first
  # registered user becomes admin. Restrict this in production.
```
→
```yaml
  # Порядок настройки нового инстанса:
  #   1) впишите свои email в allowed_emails выше;
  #   2) перезапустите и зарегистрируйте первого пользователя (станет админом);
  #   3) только при необходимости откройте allow_unknown_email: true.
  # На пустом инстансе с allow_unknown_email: true админа заберёт ПЕРВЫЙ
  # зарегистрировавшийся — кто угодно. В проде не открывайте без allowed_emails.
```

(d) `README.md`, секция «Конфигурация», после bullet про `jwt_secret` добавить:
```markdown
- `auth.allowed_emails` — сначала впишите свои email и создайте первого
  пользователя (он станет админом), и только потом при необходимости
  открывайте `auth.allow_unknown_email`.
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/app/ -count=1`
Expected: PASS. Ручная приёмка (в CI не автоматизируется): старт с `allow_unknown_email: true` на пустой БД → warn в логе; после первого пользователя → тишина.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/app/app.go backend/internal/app/app_test.go backend/configs/config.example.yaml README.md
git commit -m "docs(security): порядок настройки админа + warn при открытой регистрации"
```

---

### Task 5: Ворота Фазы 1

- [ ] **Step 1: Full backend suite**

Run: `cd backend && go test ./internal/... -count=1`
Expected: все пакеты `ok`.

- [ ] **Step 2: Lint**

Run: `cd backend && golangci-lint run ./...`
Expected: `0 issues` (ворнинги про read-only cache окружения игнорировать).

- [ ] **Step 3: Semgrep (бинарник `~/.local/bin/semgrep`, нужен writable HOME)**

Run: `HOME=/tmp/sghome semgrep scan --metrics=off --config .semgrep/rules backend/internal/config backend/internal/repository backend/internal/handlers backend/internal/app`
Expected: `0 findings`.

- [ ] **Step 4: Журнал релиза**

Зафиксировать в сообщении релиза: старые device-хэши инвалидируются ≤5 мин (штатно); текст warn-лога P1-3; backend деплоится отдельно от клиентов.

---

## Self-Review (выполнено автором плана)

1. **Spec coverage:** P1-1 → Task 0 (done); P1-2 → Tasks 1–3; P1-3 → Task 4; ворота → Task 5. Пункт спека «удалить старую HashDeviceCode» покрыт Task 2(c).
2. **Placeholder scan:** слов TBD/TODO/«аналогично» без кода нет; все правки показаны кодом; места с проверкой (`userRepo`, пакет теста) снабжены точными grep-командами.
3. **Type consistency:** `HashCode(raw string) string` одинаково в интерфейсе, реализации и вызовах; `NewDeviceAuthRepository(db, pepper)` — в репозитории, тестах и `app.go`; `shouldWarnOpenRegistration(bool, int64) bool` — в коде и тесте.
