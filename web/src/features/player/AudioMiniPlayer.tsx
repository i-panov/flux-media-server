import { Group, Progress, Slider, Stack, Text, Tooltip } from "@mantine/core";
import { Link } from "@tanstack/react-router";
import {
	Pause,
	Play,
	SkipBack,
	SkipForward,
	TriangleAlert,
	Volume2,
	X,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { formatDuration } from "../../core/format";
import { FavoriteButton } from "../favorites/FavoriteButton";
import { clickNode, TVActionIcon, useTVFocusable } from "../tv/tvFocus";
import { useAudioPlayer, useAudioPosition } from "./AudioPlayerProvider";
import { CoverImage } from "./CoverImage";
import { useMiniPlayerVisible } from "./useMiniPlayerVisible";

export function AudioMiniPlayer() {
	const { t } = useTranslation();
	const player = useAudioPlayer();
	const { currentTime, duration } = useAudioPosition();
	const visible = useMiniPlayerVisible();
	const { targetRef: openRef, tvMode } = useTVFocusable<HTMLAnchorElement>(
		"audio-mini-open",
		clickNode,
	);
	const current = player.current;
	if (!visible || current === null) {
		return null;
	}
	const artists = current.artists.map((artist) => artist.name).join(", ");
	const progress = duration > 0 ? (currentTime / duration) * 100 : 0;
	return (
		<div className="audio-mini-player border-t border-[var(--mantine-color-default-border)] bg-[var(--mantine-color-body)]">
			<Progress value={Math.min(progress, 100)} size={2} radius={0} />
			<Group gap="sm" wrap="nowrap" px="md" py={6}>
				<Link
					ref={openRef}
					to="/player"
					tabIndex={tvMode ? -1 : undefined}
					className="flex min-w-0 flex-1 items-center gap-3 no-underline [color:inherit]"
				>
					<div className="grid h-10 w-10 shrink-0 place-items-center overflow-hidden rounded bg-[var(--mantine-color-default-hover)]">
						<CoverImage
							src={current.has_cover ? `/api/media/${current.id}/cover` : ""}
							iconSize={18}
						/>
					</div>
					<Stack gap={0} className="min-w-0">
						<Group gap={4} wrap="nowrap" className="min-w-0">
							<Text size="sm" fw={600} truncate>
								{current.title}
							</Text>
							{player.error !== null && (
								<Tooltip label={player.error} withArrow>
									<TriangleAlert
										size={16}
										className="shrink-0 text-[var(--mantine-color-red-6)]"
									/>
								</Tooltip>
							)}
						</Group>
						<Text size="xs" c="dimmed" truncate>
							{artists === "" ? t("common.emptyFallback") : artists}
						</Text>
					</Stack>
				</Link>
				<Text size="xs" c="dimmed" visibleFrom="sm">
					{formatDuration(currentTime)} / {formatDuration(duration)}
				</Text>
				<Group gap={6} wrap="nowrap" visibleFrom="md">
					<Volume2
						size={16}
						className="shrink-0 text-[var(--mantine-color-dimmed)]"
					/>
					<Slider
						aria-label={t("player.volumeLabel")}
						value={player.volume * 100}
						min={0}
						max={100}
						label={`${Math.round(player.volume * 100)}%`}
						thumbLabel={t("player.volumeLabel")}
						onChange={(value) => player.setVolume(value / 100)}
						className="w-[96px]"
						size="xs"
					/>
				</Group>
				<Group gap={4} wrap="nowrap" visibleFrom="sm">
					<FavoriteButton mediaId={current.id} type="audio" />
					<Tooltip label={t("player.previous")} withArrow>
						<TVActionIcon
							focusKey="audio-mini-prev"
							variant="subtle"
							aria-label={t("player.previous")}
							data-testid="player-prev"
							onClick={player.previous}
						>
							<SkipBack size={18} />
						</TVActionIcon>
					</Tooltip>
				</Group>
				<Tooltip
					label={player.playing ? t("player.pause") : t("player.play")}
					withArrow
				>
					<TVActionIcon
						focusKey="audio-mini-toggle"
						variant="filled"
						radius="xl"
						size="lg"
						aria-label={player.playing ? t("player.pause") : t("player.play")}
						data-testid={player.playing ? "player-pause" : "player-play"}
						onClick={player.toggle}
					>
						{player.playing ? (
							<Pause size={18} />
						) : (
							<Play size={18} fill="currentColor" />
						)}
					</TVActionIcon>
				</Tooltip>
				<Group gap={4} wrap="nowrap" visibleFrom="sm">
					<Tooltip label={t("player.next")} withArrow>
						<TVActionIcon
							focusKey="audio-mini-next"
							variant="subtle"
							aria-label={t("player.next")}
							data-testid="player-next"
							onClick={player.next}
						>
							<SkipForward size={18} />
						</TVActionIcon>
					</Tooltip>
				</Group>
				<Tooltip label={t("player.clearQueue")} withArrow>
					<TVActionIcon
						focusKey="audio-mini-close"
						variant="subtle"
						aria-label={t("player.clearQueue")}
						onClick={player.clear}
					>
						<X size={18} />
					</TVActionIcon>
				</Tooltip>
			</Group>
		</div>
	);
}
