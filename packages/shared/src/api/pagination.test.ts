import { describe, expect, it } from "vitest";
import { z } from "zod";
import { pageQuery, parsePaged } from "./pagination";

const item = z.object({ id: z.number() });

describe("parsePaged", () => {
	it("разворачивает постраничный конверт бэкенда", () => {
		const page = parsePaged(item, {
			items: [{ id: 1 }, { id: 2 }],
			total: 7,
			limit: 2,
			offset: 2,
		});
		expect(page.items.map((row) => row.id)).toEqual([1, 2]);
		expect(page.total).toBe(7);
		expect(page.offset).toBe(2);
	});

	it("принимает голый массив старого сервера", () => {
		const page = parsePaged(item, [{ id: 1 }]);
		expect(page.items).toEqual([{ id: 1 }]);
		expect(page.total).toBe(1);
		expect(page.limit).toBe(1);
		expect(page.offset).toBe(0);
	});
});

describe("pageQuery", () => {
	it("собирает limit/offset и пустую строку без параметров", () => {
		expect(pageQuery()).toBe("");
		const full = pageQuery(20, 40);
		expect(full).toContain("limit=20");
		expect(full).toContain("offset=40");
		expect(pageQuery(undefined, 5)).toBe("?offset=5");
	});
});
