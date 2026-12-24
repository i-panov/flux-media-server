import { describe, expect, it } from "vitest";
import { sheetAnimationType } from "./appSheetMotion";

describe("AppSheet reduced motion", () => {
	it("обычно открывается slide-up, при reduced motion — без анимации", () => {
		expect(sheetAnimationType(false)).toBe("slide");
		expect(sheetAnimationType(true)).toBe("none");
	});
});
