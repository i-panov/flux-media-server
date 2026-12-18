import { Card, Group, Text } from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { ChevronRight, Heart } from "lucide-react";
import { useTranslation } from "react-i18next";
import { clickNode, useTVFocusable } from "../tv/tvFocus";

// Вход в отдельный плейлист «Избранное» над общим каталогом.
export function FavoriteAudioLink() {
	const { t } = useTranslation();
	const { targetRef, tvMode } = useTVFocusable<HTMLAnchorElement>(
		"audio-open-favorites",
		clickNode,
	);
	return (
		<Card withBorder padding="sm" radius="md">
			<Link
				ref={targetRef}
				to="/audio/favorites"
				tabIndex={tvMode ? -1 : undefined}
				className="flex items-center justify-between gap-3 no-underline [color:inherit]"
				data-testid="audio-open-favorites"
			>
				<Group gap="sm">
					<Heart size={20} />
					<Text fw={600}>{t("favorites.title")}</Text>
				</Group>
				<ChevronRight size={18} />
			</Link>
		</Card>
	);
}
