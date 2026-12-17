module flux

go 1.27.0

// 1.27.4 закрывает stdlib-уязвимости 1.27.1 (net/http, crypto/x509,
// crypto/tls, os, net/textproto; GO-2026-6603…6859), 1.27.5 — GO-2026-7037…7052
// (net/http, mime/multipart, encoding/json и др.). Docker-образ
// golang:1.27-alpine и CI-джобы с go-version '1.27' и так берут
// последний патч, а этот директив выравнивает локальные сборки.
toolchain go1.27.5

require (
	github.com/corona10/goimagehash v1.1.0
	github.com/dhowden/tag v0.0.0-20240417053706-3d75831295e8
	github.com/fsnotify/fsnotify v1.10.1
	github.com/gofiber/fiber/v2 v2.52.16
	github.com/golang-jwt/jwt/v5 v5.4.0
	github.com/mattn/go-sqlite3 v1.14.54
	github.com/pressly/goose/v3 v3.30.2
	github.com/stretchr/testify v1.12.1
	github.com/valyala/fasthttp v1.83.0
	gopkg.in/vansante/go-ffprobe.v2 v2.3.1
	gopkg.in/yaml.v3 v3.0.1
	gorm.io/driver/sqlite v1.6.0
	gorm.io/gorm v1.31.2
)

require (
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/mattn/go-colorable v0.1.16 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mattn/go-runewidth v0.0.32 // indirect
	github.com/mfridman/interpolate v0.2.0 // indirect
	github.com/molecule-man/go-brrr v1.3.2-0.20261101111244-7f3bd1ff320b // indirect
	github.com/nfnt/resize v0.0.0-20180221191011-83c6a9932646 // indirect
	github.com/philhofer/fwd v1.2.1 // indirect
	github.com/stretchr/objx v0.5.3 // indirect
	github.com/tinylib/msgp v1.6.5 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)
