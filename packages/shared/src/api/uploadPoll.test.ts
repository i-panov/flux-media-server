import { describe, expect, it, vi } from "vitest";
import { pollUploadStatus } from "./uploadPoll";

describe("pollUploadStatus", () => {
	it("повторяет транзиентные сбои и доходит до терминального статуса", async () => {
		const fetchOnce = vi
			.fn()
			.mockRejectedValueOnce(new Error("offline"))
			.mockResolvedValueOnce({ status: "processing" })
			.mockResolvedValueOnce({ status: "done" });
		const result = await pollUploadStatus(fetchOnce, {
			intervalMs: 1,
			maxRetries: 3,
			isTerminal: (value: { status: string }) => value.status === "done",
		});
		expect(result).toEqual({ kind: "value", value: { status: "done" } });
		expect(fetchOnce).toHaveBeenCalledTimes(3);
	});

	it("после исчерпания попыток возвращает exhausted, не теряя задание", async () => {
		const fetchOnce = vi.fn().mockRejectedValue(new Error("offline"));
		const result = await pollUploadStatus(fetchOnce, {
			intervalMs: 1,
			maxRetries: 2,
			isTerminal: () => true,
		});
		expect(result.kind).toBe("exhausted");
		expect(fetchOnce).toHaveBeenCalledTimes(3);
	});

	it("останавливается по shouldStop", async () => {
		const fetchOnce = vi.fn().mockResolvedValue({ status: "processing" });
		const result = await pollUploadStatus(fetchOnce, {
			intervalMs: 1,
			shouldStop: () => true,
			isTerminal: () => false,
		});
		expect(result).toEqual({ kind: "stopped" });
		expect(fetchOnce).not.toHaveBeenCalled();
	});
});
