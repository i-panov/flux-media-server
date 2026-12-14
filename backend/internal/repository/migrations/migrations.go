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

// LatestVersion — номер последней миграции. repository.RunMigrationsWithRoots
// обязан выполнять версии 1…LatestVersion без пропусков: тесты сверяют
// с ним число строк в schema_migrations после прогона на чистой базе.
const LatestVersion uint = 16
