// Package migrations содержит ad-hoc миграции схемы, которые AutoMigrate
// выполнить не может (замена неверных индексов, дедупликация данных,
// удаление колонок/таблиц). Вынесен из backend/internal/repository/db.go
// (Task 5.8): в db.go остались InitDB/AutoMigrate/триггеры/индексы/сиды/
// guardLegacyCatalogSchema + тонкий диспетчер RunMigrationsWithRoots.
//
// Каждая версия выполняется в своей транзакции: DDL в SQLite транзакционен,
// обрыв внутри версии откатывается целиком. Обрыв между версиями безопасен:
// следующая версия продолжит с записанной schema_migrations.
//
// Поведение и порядок версий 1:1 с исходником; логика не менялась,
// только runMigrationsVN переименованы в экспортируемые RunVN.
package migrations

// LegacyVersion — последняя ad-hoc версия до перехода на goose.
const LegacyVersion int64 = 16

// BaselineVersion — SQL-baseline текущей схемы (00017_baseline_current_schema.sql).
// На существующих установках помечается применённой без выполнения SQL.
const BaselineVersion int64 = 17

// LatestVersion — номер последней миграции. Тесты сверяют с ним число
// строк в schema_migrations после прогона на чистой базе.
const LatestVersion uint = uint(BaselineVersion)
