import { MantineProvider } from "@mantine/core";
import { fireEvent, render, screen } from "@testing-library/react";
import { Film } from "lucide-react";
import { describe, expect, it, vi } from "vitest";
import { EmptyState } from "./EmptyState";

describe("EmptyState", () => {
	it("показывает иконку, описание и действие", () => {
		const onAction = vi.fn();
		render(
			<MantineProvider>
				<EmptyState
					icon={Film}
					title="Пока пусто"
					description="Загрузите файлы"
					actionLabel="Повторить"
					onAction={onAction}
					testID="empty-demo"
				/>
			</MantineProvider>,
		);
		expect(screen.getByTestId("empty-demo")).toBeInTheDocument();
		expect(screen.getByText("Пока пусто")).toBeInTheDocument();
		expect(screen.getByText("Загрузите файлы")).toBeInTheDocument();
		fireEvent.click(screen.getByRole("button", { name: "Повторить" }));
		expect(onAction).toHaveBeenCalledTimes(1);
	});
});
