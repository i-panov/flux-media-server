import { signStreams } from "@flux/shared";
import { Button } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { Check, Download } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Media } from "../../core/media";
import { usePrefersReducedMotion } from "../../hooks/usePrefersReducedMotion";
import { downloadFilename } from "./downloadFilename";

type DownloadState = "idle" | "loading" | "success";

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
	const reducedMotion = usePrefersReducedMotion();
	const [state, setState] = useState<DownloadState>("idle");
	const resetTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

	useEffect(
		() => () => {
			if (resetTimer.current !== null) clearTimeout(resetTimer.current);
		},
		[],
	);

	const download = async () => {
		if (state !== "idle") {
			return;
		}
		if (resetTimer.current !== null) {
			clearTimeout(resetTimer.current);
			resetTimer.current = null;
		}
		setState("loading");
		try {
			const signed = await signStreams([media.id]);
			const source = signed[media.id];
			if (source === undefined) {
				throw new Error("stream sign returned no url");
			}
			// URL подписанного стрима должен быть относительным или того же
			// origin: чужой href не должен открываться по клику.
			const target = new URL(source.url, window.location.origin);
			if (target.origin !== window.location.origin) {
				throw new Error("stream url origin mismatch");
			}
			const anchor = document.createElement("a");
			anchor.href = `${target.pathname}${target.search}`;
			anchor.download = downloadFilename(media);
			anchor.rel = "noopener";
			anchor.style.display = "none";
			document.body.appendChild(anchor);
			anchor.click();
			anchor.remove();
			setState("success");
			resetTimer.current = setTimeout(() => {
				resetTimer.current = null;
				setState("idle");
			}, 1800);
		} catch {
			setState("idle");
			notifications.show({
				message: t("common.downloadError"),
				color: "red",
			});
		}
	};

	return (
		<Button
			variant="light"
			color={state === "success" ? "teal" : undefined}
			loading={state === "loading"}
			disabled={state === "loading"}
			aria-busy={state === "loading"}
			data-state={state}
			leftSection={
				state === "success" ? (
					<Check
						size={16}
						className={reducedMotion ? undefined : "flux-status-pop"}
					/>
				) : (
					<Download size={16} />
				)
			}
			onClick={() => {
				void download();
			}}
			data-testid={testID}
		>
			{state === "success" ? t("common.downloaded") : label}
		</Button>
	);
}
