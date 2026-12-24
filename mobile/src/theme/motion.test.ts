import { describe, expect, it } from "vitest";
import { getThemeTokens, motion, reducedDuration } from "./tokens";

describe("mobile motion tokens", () => {
	it("системный reduced motion обнуляет длительность перехода", () => {
		expect(reducedDuration(motion.base, true)).toBe(0);
		expect(reducedDuration(motion.base, false)).toBe(motion.base);
	});

	it("тайминги положительные и одинаковы для обеих тем", () => {
		expect(motion.fast).toBeLessThan(motion.base);
		expect(motion.base).toBeLessThan(motion.settle);
		expect(motion.pressScale).toBeLessThan(1);
		expect(getThemeTokens("light").motion).toBe(getThemeTokens("dark").motion);
	});
});
