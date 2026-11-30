import { describe, expect, it } from "vitest";
import { errorMessage, resolveErrorMessage } from "./appError";

describe("errorMessage", () => {
	it("возвращает текст ошибки", () => {
		expect(errorMessage(new Error("boom"))).toBe("boom");
	});

	it("пустой текст остаётся пустым", () => {
		expect(errorMessage(new Error("   "))).toBe("");
	});

	it("для не-Error возвращает пустую строку", () => {
		expect(errorMessage("boom")).toBe("");
	});
});

describe("resolveErrorMessage", () => {
	it("берёт текст ошибки", () => {
		expect(resolveErrorMessage(new Error("boom"), "Ошибка")).toBe("boom");
	});

	it("подставляет fallback для пустого текста", () => {
		expect(resolveErrorMessage(new Error("   "), "Ошибка")).toBe("Ошибка");
	});

	it("подставляет fallback для не-Error", () => {
		expect(resolveErrorMessage("boom", "Ошибка")).toBe("Ошибка");
	});
});
