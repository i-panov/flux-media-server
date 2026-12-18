import { signStreams } from "@flux/shared";
import { Button } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { Media } from "../../core/media";
import { downloadFilename } from "./downloadFilename";

// Скачивание оригинала файлом: прямая <a href="/api/media/:id/stream">
// не обновляет истёкшую access-куку (refresh живёт только в apiFetch),
// поэтому сначала получаем signed URL через POST /media/stream-sign —
// он ходит через apiFetch/refresh и не требует куки на самом стриме.
export function DownloadMediaButton({
	media,
	label,
	testID,
}: {
	media: Media;
	label: string;
	testID?: string;
}) {
	const { t } = useTranslation();
	const [busy, setBusy] = useState(false);

	const download = async () => {
		if (busy) {
			return;
		}
		setBusy(true);
		try {
			const signed = await signStreams([media.id]);
			const source = signed[media.id];
			if (source === undefined) {
				throw new Error("stream sign returned no url");
			}
			const anchor = document.createElement("a");
			anchor.href = source.url;
			anchor.download = downloadFilename(media);
			anchor.rel = "noopener";
			anchor.style.display = "none";
			document.body.appendChild(anchor);
			anchor.click();
			anchor.remove();
		} catch {
			notifications.show({
				message: t("common.downloadError"),
				color: "red",
			});
		} finally {
			setBusy(false);
		}
	};

	return (
		<Button
			variant="light"
			loading={busy}
			disabled={busy}
			onClick={() => {
				void download();
			}}
			data-testid={testID}
		>
			{label}
		</Button>
	);
}
