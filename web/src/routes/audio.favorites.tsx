import { createFileRoute } from "@tanstack/react-router";
import { FavoriteAudioPage } from "../features/audio/FavoriteAudioPage";

export const Route = createFileRoute("/audio/favorites")({
	component: FavoriteAudioPage,
});
