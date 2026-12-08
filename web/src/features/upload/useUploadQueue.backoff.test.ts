import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchUploadJob } from "../../api/upload";
import { pollJob } from "./useUploadQueue";

vi.mock("../../api/upload", () => ({
	fetchUploadJob: vi.fn(),
	cancelUploadJob: vi.fn(),
	enqueueUpload: vi.fn(),
}));

const fetchMock = vi.mocked(fetchUploadJob);

type Ctx = Parameters<typeof pollJob>[0];
type Job = Parameters<typeof pollJob>[1];

function makeCtx(isCurrent: () => boolean) {
	return {
		item: {
			key: "1-a.mp4",
			file: new File(["x"], "a.mp4"),
			type: "video",
			status: "processing",
			progress: null,
			error: "",
			duplicate: null,
			job: { id: 1, kind: "upload" },
			collectionError: "",
		} as Ctx["item"],
		force: false,
		token: 1,
		limit: undefined as unknown as Ctx["limit"],
		shouldAbort: () => false,
		isCurrent,
		update: vi.fn(),
		invalidateList: vi.fn(),
		addToCollection: vi.fn().mockResolvedValue(""),
		addToTarget: vi.fn().mockResolvedValue(""),
		rememberJob: vi.fn(),
		forgetJob: vi.fn(),
	};
}

const JOB: Job = { id: 1, kind: "upload" };

afterEach(() => {
	vi.useRealTimers();
	vi.clearAllMocks();
});

describe("pollJob backoff", () => {
	it("два сетевых сбоя, затем done", async () => {
		vi.useFakeTimers();
		fetchMock
			.mockRejectedValueOnce(new Error("network down"))
			.mockRejectedValueOnce(new Error("network down"))
			.mockResolvedValueOnce({ id: 1, status: "done" });
		const ctx = makeCtx(() => true);

		const pending = pollJob(ctx, JOB);
		await vi.advanceTimersByTimeAsync(30_000);
		await pending;

		expect(fetchMock).toHaveBeenCalledTimes(3);
		expect(ctx.update).toHaveBeenLastCalledWith({
			status: "done",
			progress: 100,
			collectionError: "",
		});
		expect(ctx.forgetJob).toHaveBeenCalledTimes(1);
	});

	it("done вызывает invalidateList с типом элемента", async () => {
		fetchMock.mockResolvedValueOnce({ id: 1, status: "done" });
		const ctx = makeCtx(() => true);

		await pollJob(ctx, JOB);

		expect(ctx.invalidateList).toHaveBeenCalledTimes(1);
		expect(ctx.invalidateList).toHaveBeenCalledWith("video");
	});

	it("error-статус завершается одним выходом без ретраев", async () => {
		fetchMock.mockResolvedValueOnce({ id: 1, status: "error", error: "boom" });
		const ctx = makeCtx(() => true);

		await pollJob(ctx, JOB);

		expect(fetchMock).toHaveBeenCalledTimes(1);
		expect(ctx.update).toHaveBeenCalledTimes(1);
		expect(ctx.update).toHaveBeenCalledWith({
			status: "error",
			progress: null,
			error: "boom",
		});
	});

	it("отмена во время backoff возвращается без update", async () => {
		vi.useFakeTimers();
		fetchMock.mockRejectedValue(new Error("network down"));
		let current = true;
		const ctx = makeCtx(() => current);

		const pending = pollJob(ctx, JOB);
		// Даём первому опросу упасть и уйти в backoff-паузу.
		await vi.advanceTimersByTimeAsync(0);
		expect(fetchMock).toHaveBeenCalledTimes(1);
		current = false;
		await vi.advanceTimersByTimeAsync(30_000);
		await pending;

		expect(fetchMock).toHaveBeenCalledTimes(1);
		expect(ctx.update).not.toHaveBeenCalled();
		expect(ctx.forgetJob).not.toHaveBeenCalled();
	});
});
