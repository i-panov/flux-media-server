import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { enqueueUpload, fetchUploadJob } from "../../api/upload";
import { useUploadQueue } from "./useUploadQueue";

vi.mock("../../api/upload", () => ({
	enqueueUpload: vi.fn(),
	fetchUploadJob: vi.fn(),
	cancelUploadJob: vi.fn(),
}));

const enqueueMock = vi.mocked(enqueueUpload);
const fetchMock = vi.mocked(fetchUploadJob);

function makeClient(): QueryClient {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
	});
	client.setQueryData(["media", "video"], [{ id: 1 }]);
	client.setQueryData(["collections"], []);
	client.setQueryData(["favorites"], []);
	client.setQueryData(["progress"], []);
	return client;
}

afterEach(() => {
	vi.clearAllMocks();
});

describe("useUploadQueue invalidateList", () => {
	it("после done инвалидированы collections/favorites/progress", async () => {
		enqueueMock.mockResolvedValueOnce({ jobId: 1, jobType: "upload" });
		fetchMock.mockResolvedValueOnce({ id: 1, status: "done" });
		const queryClient = makeClient();
		const wrapper = ({ children }: { children: ReactNode }) => (
			<QueryClientProvider client={queryClient}>
				{children}
			</QueryClientProvider>
		);

		const { result } = renderHook(() => useUploadQueue("video", null), {
			wrapper,
		});

		await act(async () => {
			result.current.addFiles([
				new File(["x"], "a.mp4", { type: "video/mp4" }),
			]);
		});
		await waitFor(() => {
			expect(result.current.items[0]?.status).toBe("done");
		});

		expect(
			queryClient.getQueryState(["media", "video"])?.isInvalidated,
		).toBe(true);
		expect(queryClient.getQueryState(["collections"])?.isInvalidated).toBe(
			true,
		);
		expect(queryClient.getQueryState(["favorites"])?.isInvalidated).toBe(
			true,
		);
		expect(queryClient.getQueryState(["progress"])?.isInvalidated).toBe(
			true,
		);
	});
});
