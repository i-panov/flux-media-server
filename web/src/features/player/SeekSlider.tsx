import { Group, Slider, Text } from "@mantine/core";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { formatDuration } from "../../core/format";

export function SeekSlider({
	mediaId,
	currentTime,
	duration,
	onSeek,
}: {
	mediaId: number;
	currentTime: number;
	duration: number;
	onSeek: (value: number) => void;
}) {
	// Пока тянем бегунок, показываем его позицию, а не время из элемента:
	// управляемый Slider без onChange не двигается под курсором.
	const [seekPreview, setSeekPreview] = useState<{
		mediaId: number;
		seconds: number;
	} | null>(null);
	// Трек начала драга: если посередине переключился трек (автопереход,
	// очередь), отпускание не должно сикать чужой трек на старую позицию.
	const dragMediaId = useRef<number | null>(null);
	const { t } = useTranslation();
	const maxDuration = Math.max(duration, 1);
	const position = Math.min(currentTime, maxDuration);
	const preview = seekPreview?.mediaId === mediaId ? seekPreview.seconds : null;
	const sliderValue = preview ?? position;
	return (
		<>
			<Slider
				value={sliderValue}
				min={0}
				max={maxDuration}
				step={0.5}
				label={formatDuration(sliderValue)}
				thumbLabel={t("player.seekLabel")}
				onChange={(value) => {
					if (dragMediaId.current === null) {
						dragMediaId.current = mediaId;
					}
					setSeekPreview({ mediaId, seconds: value });
				}}
				onChangeEnd={(value) => {
					const startedId = dragMediaId.current;
					dragMediaId.current = null;
					if (startedId !== null && startedId !== mediaId) {
						setSeekPreview(null);
						return;
					}
					onSeek(value);
					setSeekPreview(null);
				}}
			/>
			<Group justify="space-between">
				<Text size="xs" c="dimmed">
					{formatDuration(sliderValue)}
				</Text>
				<Text size="xs" c="dimmed">
					{formatDuration(duration)}
				</Text>
			</Group>
		</>
	);
}
