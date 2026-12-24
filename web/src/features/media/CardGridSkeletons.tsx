import { SimpleGrid, Skeleton, Stack } from "@mantine/core";
import { useTVFocusable } from "../tv/tvFocus";

const GRID_SKELETON_COUNT = 12;

// Скелетоны повторяют геометрию карточек: тот же aspect ratio и те же
// две строки подписи, поэтому при загрузке сетка не прыгает.
export function CardGridSkeletons({
	count = GRID_SKELETON_COUNT,
	square = false,
	textLines = 1,
}: {
	count?: number;
	square?: boolean;
	textLines?: 0 | 1 | 2;
}) {
	// Скелетон — тоже цель пульта: пока данные грузятся (в т.ч. 1-2 с),
	// фокус должен быть на чём-то, а после подмены route-focus переедет
	// на первую карточку.
	const { targetRef, tvMode } =
		useTVFocusable<HTMLDivElement>("content-skeleton");
	const aspectRatio = square ? "1 / 1" : "16 / 9";
	return (
		<SimpleGrid
			ref={targetRef}
			tabIndex={tvMode ? -1 : undefined}
			cols={{ base: 2, sm: 3, md: 4, lg: 5, xl: 6 }}
			spacing="md"
		>
			{Array.from({ length: count }, (_, index) => (
				// biome-ignore lint/suspicious/noArrayIndexKey: skeleton placeholder
				<Stack key={index} gap="xs">
					<div style={{ aspectRatio }}>
						<Skeleton h="100%" w="100%" radius="md" />
					</div>
					{textLines >= 1 && <Skeleton height={14} width="80%" radius="sm" />}
					{textLines >= 2 && <Skeleton height={12} width="50%" radius="sm" />}
				</Stack>
			))}
		</SimpleGrid>
	);
}
