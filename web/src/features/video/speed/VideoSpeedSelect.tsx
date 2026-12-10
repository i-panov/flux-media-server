import { Group, Select, Text } from "@mantine/core";
import { useTranslation } from "react-i18next";
import { VIDEO_RATES } from "./videoRate";

// Компактный выбор скорости под плеером. В ТВ-режиме не рендерится:
// там управление идёт пультом через OSD.
export function VideoSpeedSelect({
	value,
	onChange,
}: {
	value: string;
	onChange: (value: string | null) => void;
}) {
	const { t } = useTranslation();
	return (
		<Group gap="xs" align="center" mt="xs">
			<Text size="sm" c="dimmed">
				{t("video.speed")}
			</Text>
			<Select
				size="xs"
				w={92}
				aria-label={t("video.speed")}
				value={value}
				onChange={onChange}
				allowDeselect={false}
				data={VIDEO_RATES.map((rate) => ({ value: rate, label: `${rate}×` }))}
			/>
		</Group>
	);
}
