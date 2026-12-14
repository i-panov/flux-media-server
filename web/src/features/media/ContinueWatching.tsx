import {
	ActionIcon,
	Card,
	Group,
	Progress,
	SimpleGrid,
	Stack,
	Text,
	Title,
} from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { Film, RotateCw } from "lucide-react";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import { useMediaReload } from "../../api/media";
import { type ContinueEntry, useContinueWatching } from "../../api/progress";
import { formatDuration } from "../../core/format";
import { clickFirstLink, useTVFocusable } from "../tv/tvFocus";

function ContinueCard({ entry }: { entry: ContinueEntry }) {
	const { t } = useTranslation();
	const media = entry.media;
	const reload = useMediaReload(media.id);
	// ТВ-режим: карточка — spatial-цель, Enter повторяет клик по ссылке.
	const instanceKey = useId().replace(/:/g, "");
	const { targetRef: tvRef, tvMode } = useTVFocusable<HTMLDivElement>(
		`continue-card-${entry.id}-${instanceKey}`,
		clickFirstLink,
	);
	// Превью — кадр видео. Плейсхолдер при пустом URL и окончательно
	// битой картинке выглядит одинаково.
	const hasPreview = media.has_thumbnail && !reload.failed;
	// Длительность прогресса точнее карточки: она пишется плеером.
	const total = entry.duration > 0 ? entry.duration : media.duration;
	const percent = total > 0 ? Math.min(100, (entry.position / total) * 100) : 0;
	return (
		<div ref={tvRef} tabIndex={tvMode ? -1 : undefined} className="relative">
			<Link
				to="/video/$id"
				params={{ id: String(media.id) }}
				className="no-underline [color:inherit]"
			>
				<Card withBorder padding="sm" radius="md">
					<Stack gap="xs">
						<Group gap="sm" wrap="nowrap">
							{hasPreview ? (
								// biome-ignore lint/a11y/noNoninteractiveElementInteractions: onError здесь — ошибка загрузки, а не интеракция.
								<img
									key={reload.nonce}
									src={`/api/media/${media.id}/thumb`}
									alt=""
									loading="lazy"
									onError={reload.handleError}
									className="h-16 w-24 shrink-0 rounded object-cover"
								/>
							) : (
								<div
									aria-hidden="true"
									className="grid h-16 w-24 shrink-0 place-items-center rounded bg-[var(--mantine-color-default-hover)]"
								>
									<Film
										size={20}
										className="text-[var(--mantine-color-dimmed)]"
									/>
								</div>
							)}
							<Stack gap={2} className="min-w-0">
								<Text fw={600} size="sm" lineClamp={2}>
									{media.title}
								</Text>
								<Text size="xs" c="dimmed">
									{t("continue.remaining", {
										time: formatDuration(Math.max(total - entry.position, 0)),
									})}
								</Text>
							</Stack>
						</Group>
						<Progress
							value={percent}
							size="sm"
							radius="xl"
							aria-label={t("continue.progressLabel", {
								position: formatDuration(entry.position),
								duration: formatDuration(total),
							})}
						/>
					</Stack>
				</Card>
			</Link>
			{/* Retry — сосед ссылки: кнопка внутри <a> ломает content model.
			Лежит поверх превью, чтобы не наезжать на название. */}
			{reload.failed && (
				<ActionIcon
					variant="filled"
					size="sm"
					radius="xl"
					aria-label={t("common.retry")}
					className="absolute top-3 left-3"
					onClick={reload.retry}
				>
					<RotateCw size={14} />
				</ActionIcon>
			)}
		</div>
	);
}

// Блок «Продолжить просмотр»: последние начатые и недосмотренные
// видео. Только видео: недослушанный трек поднимается мини-плеером,
// ссылка карточки всегда ведёт на /video/$id. API умеет и type=audio
// (useContinueWatching покрыт тестами), но в UI эта ветка не используется.
// Ошибку запроса не показываем — это вспомогательная секция, основной
// список должен работать и без неё.
export function ContinueWatching({ limit }: { limit?: number }) {
	const { t } = useTranslation();
	const list = useContinueWatching("video");
	const items = (list.data ?? []).slice(0, limit);
	if (items.length === 0) {
		return null;
	}
	return (
		<Stack gap="sm">
			<Title order={2} size="h3">
				{t("continue.watching")}
			</Title>
			<SimpleGrid cols={{ base: 1, sm: 2, md: 3, xl: 4 }} spacing="md">
				{items.map((entry) => (
					<ContinueCard key={entry.id} entry={entry} />
				))}
			</SimpleGrid>
		</Stack>
	);
}
