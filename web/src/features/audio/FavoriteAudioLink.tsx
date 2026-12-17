import { Card, Group, Text } from "@mantine/core";
import { Link } from "@tanstack/react-router";
import { ChevronRight, Heart } from "lucide-react";
import { useTranslation } from "react-i18next";

// Вход в отдельный плейлист «Избранное» над общим каталогом.
export function FavoriteAudioLink() {
	const { t } = useTranslation();
	return (
		<Card withBorder padding="sm" radius="md">
			<Link
				to="/audio/favorites"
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
