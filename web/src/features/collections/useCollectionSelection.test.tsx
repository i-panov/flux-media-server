import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useCollectionSelection } from "./useCollectionSelection";

function renderSelection(collectionId: number) {
	return renderHook(({ id }: { id: number }) => useCollectionSelection(id), {
		initialProps: { id: collectionId },
	});
}

describe("useCollectionSelection", () => {
	it("по умолчанию ничего не выбрано и модалка закрыта", () => {
		const { result } = renderSelection(1);

		expect(result.current.selectedIds.size).toBe(0);
		expect(result.current.bulkMoveOpened).toBe(false);
	});

	it("сохраняет выбор и открытую модалку между рендерами", () => {
		const { result, rerender } = renderSelection(1);

		act(() => {
			result.current.setSelectedIds(new Set([1, 2]));
			result.current.setBulkMoveOpened(true);
		});

		expect(result.current.selectedIds).toEqual(new Set([1, 2]));
		expect(result.current.bulkMoveOpened).toBe(true);

		rerender({ id: 1 });

		expect(result.current.selectedIds).toEqual(new Set([1, 2]));
		expect(result.current.bulkMoveOpened).toBe(true);
	});

	it("сбрасывает выбор при смене коллекции", () => {
		const { result, rerender } = renderSelection(1);

		act(() => {
			result.current.setSelectedIds(new Set([1, 2]));
			result.current.setBulkMoveOpened(true);
		});
		expect(result.current.selectedIds.size).toBe(2);
		expect(result.current.bulkMoveOpened).toBe(true);

		rerender({ id: 2 });

		expect(result.current.selectedIds.size).toBe(0);
		expect(result.current.bulkMoveOpened).toBe(false);
	});

	it("не сбрасывает выбор при повторном рендере той же коллекции", () => {
		const { result, rerender } = renderSelection(1);

		act(() => {
			result.current.setSelectedIds(new Set([3]));
		});

		rerender({ id: 1 });
		rerender({ id: 1 });

		expect(result.current.selectedIds).toEqual(new Set([3]));
	});
});
