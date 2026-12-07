import pLimit from "p-limit";
import { describe, expect, it } from "vitest";

describe("upload concurrency limit", () => {
	it("p-limit импортируется и держит лимит", async () => {
		const limit = pLimit(2);
		let active = 0;
		let maxActive = 0;
		const run = () =>
			limit(async () => {
				active += 1;
				maxActive = Math.max(maxActive, active);
				await new Promise((r) => setTimeout(r, 10));
				active -= 1;
			});
		await Promise.all([run(), run(), run()]);
		expect(maxActive).toBe(2);
	});
});
