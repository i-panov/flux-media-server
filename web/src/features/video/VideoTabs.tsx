import { Button, Group } from "@mantine/core";
import { setFocus } from "@noriginmedia/norigin-spatial-navigation";
import { useTranslation } from "react-i18next";
import { useTVFocusable } from "../tv/tvFocus";

export type VideoTab =
	| "films"
	| "videos"
	| "series"
	| "film_series"
	| "franchises";

function VideoTabButton({
	focusKey,
	value,
	onSelect,
	active,
	onDown,
	children,
}: {
	focusKey: string;
	value: VideoTab;
	onSelect: (value: VideoTab) => void;
	active: boolean;
	onDown: () => boolean;
	children: React.ReactNode;
}) {
	const { targetRef, tvMode } = useTVFocusable<HTMLButtonElement>(
		focusKey,
		() => onSelect(value),
		(direction) => {
			if (direction === "down") {
				return onDown();
			}
			const order: VideoTab[] = [
				"videos",
				"films",
				"series",
				"film_series",
				"franchises",
			];
			const index = order.indexOf(value);
			const target =
				direction === "right"
					? order[index + 1]
					: direction === "left"
						? order[index - 1]
						: undefined;
			if (target === undefined) {
				return false;
			}
			void setFocus(`video-tab-${target}`);
			return true;
		},
	);
	return (
		<Button
			ref={targetRef}
			role="tab"
			aria-selected={active}
			variant={active ? "filled" : "default"}
			onClick={() => onSelect(value)}
			onKeyDown={(event) => {
				// В TV-режиме стрелками владеет spatial-навигация (onArrowPress выше),
				// DOM-хендлер — только keyboard-a11y вне TV.
				if (tvMode) return;
				if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
				event.preventDefault();
				const order: VideoTab[] = [
					"videos",
					"films",
					"series",
					"film_series",
					"franchises",
				];
				const index = order.indexOf(value);
				const target =
					event.key === "ArrowRight" ? order[index + 1] : order[index - 1];
				if (target === undefined) return;
				void setFocus(`video-tab-${target}`);
			}}
		>
			{children}
		</Button>
	);
}

export function VideoTabs({
	tab,
	onSelect,
	onDown,
}: {
	tab: VideoTab;
	onSelect: (value: VideoTab) => void;
	onDown: () => boolean;
}) {
	const { t } = useTranslation();
	return (
		<div className="-mx-1 overflow-x-auto px-1">
			<Group
				role="tablist"
				aria-label={t("catalog.tabs")}
				gap="xs"
				wrap="nowrap"
				w="max-content"
			>
				<VideoTabButton
					focusKey="video-tab-videos"
					value="videos"
					onSelect={onSelect}
					active={tab === "videos"}
					onDown={onDown}
				>
					{t("catalog.videos")}
				</VideoTabButton>
				<VideoTabButton
					focusKey="video-tab-films"
					value="films"
					onSelect={onSelect}
					active={tab === "films"}
					onDown={onDown}
				>
					{t("catalog.films")}
				</VideoTabButton>
				<VideoTabButton
					focusKey="video-tab-series"
					value="series"
					onSelect={onSelect}
					active={tab === "series"}
					onDown={onDown}
				>
					{t("catalog.series")}
				</VideoTabButton>
				<VideoTabButton
					focusKey="video-tab-film-series"
					value="film_series"
					onSelect={onSelect}
					active={tab === "film_series"}
					onDown={onDown}
				>
					{t("catalog.filmSeriesPlural")}
				</VideoTabButton>
				<VideoTabButton
					focusKey="video-tab-franchises"
					value="franchises"
					onSelect={onSelect}
					active={tab === "franchises"}
					onDown={onDown}
				>
					{t("catalog.franchises")}
				</VideoTabButton>
			</Group>
		</div>
	);
}
