import { expect, test } from "@playwright/test";
import { stubAuthedSession, stubVideoApi } from "./video-fixtures";

// Скорость видео: паритет с legacy Flutter и mobile. Проверяем, что выбор
// применяется к <video> и переживает повторное открытие страницы.
test("видео: скорость меняется и запоминается между открытиями", async ({
	page,
}) => {
	await stubAuthedSession(page);
	await stubVideoApi(page);
	await page.goto("/video/1");

	const video = page.locator("video");
	await expect(video).toBeVisible();

	const rateSelect = page.getByRole("combobox", { name: "Скорость" });
	await rateSelect.click();
	await page.getByRole("option", { name: "1.5×" }).click();

	await expect
		.poll(() =>
			video.evaluate((el) => Number((el as HTMLVideoElement).playbackRate)),
		)
		.toBe(1.5);
	expect(
		await page.evaluate(() => localStorage.getItem("flux.video.rate")),
	).toBe("1.5");

	// Повторное открытие: сохранённый выбор применяется к новому <video>.
	await page.reload();
	await expect(rateSelect).toHaveValue("1.5×");
	await expect
		.poll(() =>
			page
				.locator("video")
				.evaluate((el) => Number((el as HTMLVideoElement).playbackRate)),
		)
		.toBe(1.5);
});
