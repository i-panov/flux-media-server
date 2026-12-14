-- Baseline текущей схемы Flux Media Server (версия 17).
-- Создаёт все таблицы, индексы и триггеры текущей БД с нуля.
-- На существующих установках версия 17 помечается применённой до запуска
-- миграций (см. migrations.BaselineVersion), поэтому скрипт не выполняется.
-- Все операторы IF NOT EXISTS: повторный запуск безопасен.

-- +goose Up
CREATE TABLE IF NOT EXISTS `artists` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`name_norm` text,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `clip_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`source_media_id` integer NOT NULL,`start_seconds` real,`end_seconds` real,`title` text,`status` text,`progress` real,`error` text,`output_media_id` integer,`transcode_job_id` integer,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `collection_items` (`id` integer PRIMARY KEY AUTOINCREMENT,`collection_id` integer,`media_id` integer,`position` integer DEFAULT 0,`added_at` datetime,CONSTRAINT `fk_collection_items_collection` FOREIGN KEY (`collection_id`) REFERENCES `collections`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_collection_items_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE IF NOT EXISTS `collections` (`id` integer PRIMARY KEY AUTOINCREMENT,`user_id` integer,`name` text,`type` text,`parent_id` integer,`created_at` datetime,`updated_at` datetime,`deleted_at` datetime);

CREATE TABLE IF NOT EXISTS `device_auths` (`id` integer PRIMARY KEY AUTOINCREMENT,`device_id` text,`device_code_hash` text,`user_code_hash` text,`device_name` text,`platform` text,`status` text,`user_id` integer,`expires_at` datetime,`interval_seconds` integer,`approved_at` datetime,`consumed_at` datetime,`created_at` datetime,CONSTRAINT `fk_device_auths_user` FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE IF NOT EXISTS `extract_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`source_media_id` integer,`status` text,`error` text,`media_id` integer,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `favorites` (`id` integer PRIMARY KEY AUTOINCREMENT,`user_id` integer,`media_id` integer,`artist_id` integer,`created_at` datetime,CONSTRAINT `fk_favorites_user` FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_favorites_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_favorites_artist` FOREIGN KEY (`artist_id`) REFERENCES `artists`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `favorite_single_target` CHECK (((media_id IS NULL) <> (artist_id IS NULL))));

CREATE TABLE IF NOT EXISTS `franchise_entries` (`id` integer PRIMARY KEY AUTOINCREMENT,`franchise_id` integer NOT NULL,`work_id` integer,`media_id` integer,`position` integer,`created_at` datetime,CONSTRAINT `fk_franchise_entries_work` FOREIGN KEY (`work_id`) REFERENCES `works`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_franchise_entries_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_franchises_entries` FOREIGN KEY (`franchise_id`) REFERENCES `franchises`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `franchise_entry_target` CHECK (((work_id IS NULL) <> (media_id IS NULL))));

CREATE TABLE IF NOT EXISTS `franchise_tags` (`franchise_id` integer,`tag_id` integer,PRIMARY KEY (`franchise_id`,`tag_id`),CONSTRAINT `fk_franchise_tags_franchise` FOREIGN KEY (`franchise_id`) REFERENCES `franchises`(`id`) ON DELETE CASCADE,CONSTRAINT `fk_franchise_tags_tag` FOREIGN KEY (`tag_id`) REFERENCES `tags`(`id`) ON DELETE CASCADE);

CREATE TABLE IF NOT EXISTS `franchises` (`id` integer PRIMARY KEY AUTOINCREMENT,`name` text,`description` text,`cover_url` text,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `import_episodes` (`id` integer PRIMARY KEY AUTOINCREMENT,`import_id` integer,`season` integer,`episode` integer,`title` text,`status` text,`error` text,`media_id` integer,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `import_jobs` (`id` integer PRIMARY KEY AUTOINCREMENT,`source_url` text,`scope` text,`title` text,`series_id` text,`quality` text,`format` text,`status` text,`stage` text,`error` text,`work_id` integer,`episodes_total` integer,`episodes_done` integer,`episodes_error` integer,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `lyrics` (`id` integer PRIMARY KEY AUTOINCREMENT,`media_id` integer,`lyrics_text` text,`translation` text,`sync_data` text,`source` text,`created_at` datetime,`updated_at` datetime,CONSTRAINT `fk_lyrics_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE IF NOT EXISTS `media` (`id` integer PRIMARY KEY AUTOINCREMENT,`title` text,`filename` text,`year` integer,`description` text,`type` text,`video_kind` text,`album` text,`album_artist` text,`composer` text,`track_number` integer,`disc_number` integer,`genre` text,`duration` integer,`width` integer,`height` integer,`file_path` text,`file_size` integer,`file_hash` text,`phash` integer,`source_hash` text,`quick_hash` text,`view_count` integer,`cover_attempted` numeric NOT NULL DEFAULT false,`source_url` text,`source_media_id` integer,`clip_source_media_id` integer,`created_at` datetime,`updated_at` datetime,`deleted_at` datetime,`auto_trashed` numeric DEFAULT false);

CREATE TABLE IF NOT EXISTS `media_artists` (`media_id` integer,`artist_id` integer,`position` integer DEFAULT 0,PRIMARY KEY (`media_id`,`artist_id`),CONSTRAINT `fk_media_artists_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_media_artists_artist` FOREIGN KEY (`artist_id`) REFERENCES `artists`(`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE IF NOT EXISTS `media_tags` (`media_id` integer,`tag_id` integer,PRIMARY KEY (`media_id`,`tag_id`),CONSTRAINT `fk_media_tags_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE,CONSTRAINT `fk_media_tags_tag` FOREIGN KEY (`tag_id`) REFERENCES `tags`(`id`) ON DELETE CASCADE);

CREATE TABLE IF NOT EXISTS `refresh_tokens` (`id` integer PRIMARY KEY AUTOINCREMENT,`user_id` integer,`token` text,`expires_at` datetime,`created_at` datetime,`device_id` text,`device_name` text,`platform` text,`last_used_at` datetime,CONSTRAINT `fk_refresh_tokens_user` FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE IF NOT EXISTS `seasons` (`id` integer PRIMARY KEY AUTOINCREMENT,`work_id` integer NOT NULL,`season_number` integer NOT NULL,`title` text,`position` integer,`created_at` datetime,`updated_at` datetime,CONSTRAINT `fk_seasons_work` FOREIGN KEY (`work_id`) REFERENCES `works`(`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE IF NOT EXISTS `settings` (`key` text,`value` text,`updated_at` datetime,PRIMARY KEY (`key`));

CREATE TABLE IF NOT EXISTS `subtitles` (`id` integer PRIMARY KEY AUTOINCREMENT,`media_id` integer,`lang` text,`path` text,`created_at` datetime,`updated_at` datetime,CONSTRAINT `fk_subtitles_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE IF NOT EXISTS `tags` (`id` integer PRIMARY KEY AUTOINCREMENT,`tag_group` text NOT NULL,`slug` text NOT NULL,`name` text,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `thumbnail_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`media_id` integer NOT NULL,`kind` text NOT NULL,`status` text NOT NULL,`error` text,`attempts` integer,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `transcode_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`source_path` text,`filename` text,`source_hash` text,`status` text,`progress` integer,`speed` real,`error_msg` text,`attempts` integer,`media_id` integer,`duration_secs` real,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `upload_tasks` (`id` integer PRIMARY KEY AUTOINCREMENT,`file_path` text,`filename` text,`media_type` text,`status` text,`error` text,`media_id` integer,`file_hash` text,`force` numeric,`duplicate_media_id` integer,`duplicate_title` text,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `users` (`id` integer PRIMARY KEY AUTOINCREMENT,`email` text,`is_admin` numeric DEFAULT false,`created_at` datetime,`updated_at` datetime);

CREATE TABLE IF NOT EXISTS `watch_progresses` (`id` integer PRIMARY KEY AUTOINCREMENT,`user_id` integer,`media_id` integer,`position` integer,`reported_duration` integer,`completed` numeric,`updated_at` datetime,CONSTRAINT `fk_watch_progresses_user` FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_watch_progresses_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE ON UPDATE CASCADE);

CREATE TABLE IF NOT EXISTS `work_items` (`id` integer PRIMARY KEY AUTOINCREMENT,`work_id` integer,`season_id` integer,`media_id` integer NOT NULL,`position` integer,`episode_number` integer,`created_at` datetime,CONSTRAINT `fk_work_items_media` FOREIGN KEY (`media_id`) REFERENCES `media`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_work_items_work` FOREIGN KEY (`work_id`) REFERENCES `works`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_work_items_season` FOREIGN KEY (`season_id`) REFERENCES `seasons`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `work_item_media_positive` CHECK (media_id > 0),CONSTRAINT `work_item_target` CHECK (((work_id IS NULL) <> (season_id IS NULL))));

CREATE TABLE IF NOT EXISTS `work_tags` (`work_id` integer,`tag_id` integer,PRIMARY KEY (`work_id`,`tag_id`),CONSTRAINT `fk_work_tags_work` FOREIGN KEY (`work_id`) REFERENCES `works`(`id`) ON DELETE CASCADE,CONSTRAINT `fk_work_tags_tag` FOREIGN KEY (`tag_id`) REFERENCES `tags`(`id`) ON DELETE CASCADE);

CREATE TABLE IF NOT EXISTS `works` (`id` integer PRIMARY KEY AUTOINCREMENT,`kind` text NOT NULL,`title` text,`description` text,`cover_url` text,`year` integer,`created_at` datetime,`updated_at` datetime,CONSTRAINT `work_kind` CHECK (kind IN ('series','film_series')));

CREATE UNIQUE INDEX IF NOT EXISTS `idx_artists_name_norm` ON `artists`(`name_norm`);

CREATE INDEX IF NOT EXISTS `idx_clip_tasks_source_media_id` ON `clip_tasks`(`source_media_id`);

CREATE INDEX IF NOT EXISTS `idx_clip_tasks_status` ON `clip_tasks`(`status`);

CREATE INDEX IF NOT EXISTS `idx_collection_items_media_id` ON `collection_items`(`media_id`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_collection_media` ON `collection_items`(`collection_id`,`media_id`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_collection_position` ON `collection_items`(`collection_id`,`position`);

CREATE INDEX IF NOT EXISTS `idx_collections_deleted_at` ON `collections`(`deleted_at`);

CREATE INDEX IF NOT EXISTS `idx_collections_parent` ON `collections`(`parent_id`);

CREATE INDEX IF NOT EXISTS `idx_collections_type` ON `collections`(`type`);

CREATE INDEX IF NOT EXISTS `idx_collections_user_id` ON `collections`(`user_id`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_device_auths_device_code_hash` ON `device_auths`(`device_code_hash`);

CREATE INDEX IF NOT EXISTS `idx_device_auths_device_id` ON `device_auths`(`device_id`);

CREATE INDEX IF NOT EXISTS `idx_device_auths_expires_at` ON `device_auths`(`expires_at`);

CREATE INDEX IF NOT EXISTS `idx_device_auths_status` ON `device_auths`(`status`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_device_auths_user_code_hash` ON `device_auths`(`user_code_hash`);

CREATE INDEX IF NOT EXISTS `idx_device_auths_user_id` ON `device_auths`(`user_id`);

CREATE INDEX IF NOT EXISTS `idx_extract_tasks_media_id` ON `extract_tasks`(`media_id`);

CREATE INDEX IF NOT EXISTS `idx_extract_tasks_source_media_id` ON `extract_tasks`(`source_media_id`);

CREATE INDEX IF NOT EXISTS `idx_extract_tasks_status` ON `extract_tasks`(`status`);

CREATE UNIQUE INDEX IF NOT EXISTS idx_franchise_entries_media
			ON franchise_entries(franchise_id, media_id) WHERE media_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS `idx_franchise_entries_media_id` ON `franchise_entries`(`media_id`);

CREATE INDEX IF NOT EXISTS `idx_franchise_entries_position` ON `franchise_entries`(`franchise_id`,`position`);

CREATE UNIQUE INDEX IF NOT EXISTS idx_franchise_entries_work
			ON franchise_entries(franchise_id, work_id) WHERE work_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS `idx_franchise_entries_work_id` ON `franchise_entries`(`work_id`);

CREATE INDEX IF NOT EXISTS `idx_franchise_tags_tag_id` ON `franchise_tags`(`tag_id`);

CREATE INDEX IF NOT EXISTS `idx_franchises_name` ON `franchises`(`name`);

CREATE INDEX IF NOT EXISTS `idx_import_episodes_import_id` ON `import_episodes`(`import_id`);

CREATE INDEX IF NOT EXISTS `idx_import_episodes_status` ON `import_episodes`(`status`);

CREATE INDEX IF NOT EXISTS `idx_import_jobs_status` ON `import_jobs`(`status`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_lyrics_media_id` ON `lyrics`(`media_id`);

CREATE INDEX IF NOT EXISTS `idx_media_clip_source_media_id` ON `media`(`clip_source_media_id`);

CREATE INDEX IF NOT EXISTS `idx_media_deleted_at` ON `media`(`deleted_at`);

CREATE INDEX IF NOT EXISTS `idx_media_file_hash` ON `media`(`file_hash`);

CREATE INDEX IF NOT EXISTS `idx_media_file_path` ON `media`(`file_path`);

CREATE INDEX IF NOT EXISTS `idx_media_filename` ON `media`(`filename`);

CREATE INDEX IF NOT EXISTS `idx_media_quick_hash` ON `media`(`quick_hash`);

CREATE INDEX IF NOT EXISTS `idx_media_source_hash` ON `media`(`source_hash`);

CREATE INDEX IF NOT EXISTS `idx_media_source_media_id` ON `media`(`source_media_id`);

CREATE INDEX IF NOT EXISTS `idx_media_tags_tag_id` ON `media_tags`(`tag_id`);

CREATE INDEX IF NOT EXISTS `idx_media_title` ON `media`(`title`);

CREATE INDEX IF NOT EXISTS `idx_media_type` ON `media`(`type`);

CREATE INDEX IF NOT EXISTS `idx_media_video_kind` ON `media`(`video_kind`);

CREATE INDEX IF NOT EXISTS `idx_media_year` ON `media`(`year`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_progress_user_media` ON `watch_progresses`(`user_id`,`media_id`);

CREATE INDEX IF NOT EXISTS `idx_progress_user_updated` ON `watch_progresses`(`user_id`,`updated_at`);

CREATE INDEX IF NOT EXISTS `idx_refresh_tokens_device_id` ON `refresh_tokens`(`device_id`);

CREATE INDEX IF NOT EXISTS `idx_refresh_tokens_expires_at` ON `refresh_tokens`(`expires_at`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_refresh_tokens_token` ON `refresh_tokens`(`token`);

CREATE INDEX IF NOT EXISTS `idx_refresh_tokens_user_id` ON `refresh_tokens`(`user_id`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_seasons_work_number` ON `seasons`(`work_id`,`season_number`);

CREATE INDEX IF NOT EXISTS `idx_seasons_work_position` ON `seasons`(`work_id`,`position`);

CREATE INDEX IF NOT EXISTS `idx_subtitles_media_id` ON `subtitles`(`media_id`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_subtitles_media_lang` ON `subtitles`(`media_id`,`lang`);

CREATE INDEX IF NOT EXISTS `idx_tags_group` ON `tags`(`tag_group`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_tags_group_slug` ON `tags`(`tag_group`,`slug`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_thumbnail_task` ON `thumbnail_tasks`(`media_id`,`kind`);

CREATE INDEX IF NOT EXISTS `idx_thumbnail_tasks_status` ON `thumbnail_tasks`(`status`);

CREATE INDEX IF NOT EXISTS `idx_transcode_tasks_media_id` ON `transcode_tasks`(`media_id`);

CREATE INDEX IF NOT EXISTS `idx_transcode_tasks_source_hash` ON `transcode_tasks`(`source_hash`);

CREATE INDEX IF NOT EXISTS `idx_transcode_tasks_source_path` ON `transcode_tasks`(`source_path`);

CREATE INDEX IF NOT EXISTS `idx_transcode_tasks_status` ON `transcode_tasks`(`status`);

CREATE INDEX IF NOT EXISTS `idx_upload_tasks_file_hash` ON `upload_tasks`(`file_hash`);

CREATE INDEX IF NOT EXISTS `idx_upload_tasks_file_path` ON `upload_tasks`(`file_path`);

CREATE INDEX IF NOT EXISTS `idx_upload_tasks_media_id` ON `upload_tasks`(`media_id`);

CREATE INDEX IF NOT EXISTS `idx_upload_tasks_media_type` ON `upload_tasks`(`media_type`);

CREATE INDEX IF NOT EXISTS `idx_upload_tasks_status` ON `upload_tasks`(`status`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_user_artist` ON `favorites`(`user_id`,`artist_id`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_user_media` ON `favorites`(`user_id`,`media_id`);

CREATE UNIQUE INDEX IF NOT EXISTS `idx_users_email` ON `users`(`email`);

CREATE INDEX IF NOT EXISTS `idx_work_items_media_id` ON `work_items`(`media_id`);

CREATE UNIQUE INDEX IF NOT EXISTS idx_work_items_season_media
			ON work_items(season_id, media_id) WHERE season_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS `idx_work_items_season_position` ON `work_items`(`season_id`,`position`);

CREATE UNIQUE INDEX IF NOT EXISTS idx_work_items_work_media
			ON work_items(work_id, media_id) WHERE work_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS `idx_work_items_work_position` ON `work_items`(`work_id`,`position`);

CREATE INDEX IF NOT EXISTS `idx_work_tags_tag_id` ON `work_tags`(`tag_id`);

CREATE INDEX IF NOT EXISTS `idx_works_kind` ON `works`(`kind`);

CREATE INDEX IF NOT EXISTS `idx_works_title` ON `works`(`title`);

CREATE INDEX IF NOT EXISTS `idx_works_year` ON `works`(`year`);

-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS media_clip_source_delete AFTER DELETE ON media
				FOR EACH ROW BEGIN
					UPDATE media SET clip_source_media_id = NULL WHERE clip_source_media_id = OLD.id;
				END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS media_clip_source_insert BEFORE INSERT ON media
				FOR EACH ROW WHEN NEW.clip_source_media_id IS NOT NULL AND NOT EXISTS (
				SELECT 1 FROM media WHERE id = NEW.clip_source_media_id)
				BEGIN SELECT RAISE(ABORT, 'media_clip_source_missing'); END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS media_clip_source_update BEFORE UPDATE OF clip_source_media_id ON media
				FOR EACH ROW WHEN NEW.clip_source_media_id IS NOT OLD.clip_source_media_id AND NEW.clip_source_media_id IS NOT NULL AND NOT EXISTS (
				SELECT 1 FROM media WHERE id = NEW.clip_source_media_id)
				BEGIN SELECT RAISE(ABORT, 'media_clip_source_missing'); END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS media_source_delete AFTER DELETE ON media
				FOR EACH ROW BEGIN
					UPDATE media SET source_media_id = NULL WHERE source_media_id = OLD.id;
				END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS media_source_insert BEFORE INSERT ON media
				FOR EACH ROW WHEN NEW.source_media_id IS NOT NULL AND NOT EXISTS (
				SELECT 1 FROM media WHERE id = NEW.source_media_id)
				BEGIN SELECT RAISE(ABORT, 'media_source_missing'); END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS media_source_update BEFORE UPDATE OF source_media_id ON media
				FOR EACH ROW WHEN NEW.source_media_id IS NOT OLD.source_media_id AND NEW.source_media_id IS NOT NULL AND NOT EXISTS (
				SELECT 1 FROM media WHERE id = NEW.source_media_id)
				BEGIN SELECT RAISE(ABORT, 'media_source_missing'); END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS media_video_kind_insert BEFORE INSERT ON media
		FOR EACH ROW WHEN (
		(NEW.type = 'video' AND (NEW.video_kind IS NULL OR NEW.video_kind NOT IN ('movie','episode')))
		OR (NEW.type IS NOT NULL AND NEW.type <> 'video' AND NEW.video_kind IS NOT NULL)
		OR (NEW.type IS NULL AND NEW.video_kind IS NOT NULL)
	)
		BEGIN SELECT RAISE(ABORT, 'media_video_kind'); END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS media_video_kind_update
		BEFORE UPDATE OF type, video_kind ON media
		FOR EACH ROW WHEN (NEW.type IS NOT OLD.type OR NEW.video_kind IS NOT OLD.video_kind)
			AND (
		(NEW.type = 'video' AND (NEW.video_kind IS NULL OR NEW.video_kind NOT IN ('movie','episode')))
		OR (NEW.type IS NOT NULL AND NEW.type <> 'video' AND NEW.video_kind IS NOT NULL)
		OR (NEW.type IS NULL AND NEW.video_kind IS NOT NULL)
	)
		BEGIN SELECT RAISE(ABORT, 'media_video_kind'); END;
-- +goose StatementEnd
