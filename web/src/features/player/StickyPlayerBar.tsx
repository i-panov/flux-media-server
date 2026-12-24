import { ActionIcon, Stack, Text } from "@mantine/core";
import { Pause, Play } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useAudioPlayer } from "./AudioPlayerProvider";
import { CoverImage } from "./CoverImage";

// Компактный sticky-бар: при прокрутке длинных текстов/очереди плеер
// остаётся под рукой (паттерн Suno mini-player collapse).
export function StickyPlayerBar({
	title,
	artists,
	coverSrc,
}: {
	title: string;
	artists: string;
	coverSrc: string;
}) {
	const { t } = useTranslation();
	const player = useAudioPlayer();
	return (
		<div
			className="flux-player-sticky flex items-center gap-3 rounded-lg border border-[var(--mantine-color-default-border)] bg-[var(--mantine-color-body)]/95 px-3 py-2 backdrop-blur-sm"
			data-testid="player-sticky-controls"
		>
			<div className="grid h-9 w-9 shrink-0 place-items-center overflow-hidden rounded bg-[var(--mantine-color-default-hover)]">
				<CoverImage src={coverSrc} iconSize={16} />
			</div>
			<Stack gap={0} className="min-w-0 flex-1">
				<Text size="sm" fw={600} truncate>
					{title}
				</Text>
				<Text size="xs" c="dimmed" truncate>
					{artists}
				</Text>
			</Stack>
			<ActionIcon
				variant="filled"
				radius="xl"
				size="lg"
				aria-label={player.playing ? t("player.pause") : t("player.play")}
				data-testid={
					player.playing ? "player-sticky-pause" : "player-sticky-play"
				}
				onClick={player.toggle}
			>
				{player.playing ? (
					<Pause size={18} />
				) : (
					<Play size={18} fill="currentColor" />
				)}
			</ActionIcon>
		</div>
	);
}
