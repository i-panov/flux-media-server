import { expect, test } from "@playwright/test";

const VIDEO_DETAIL_URL = /\/video\/1$/;

import {
	stubAuthedSession,
	stubVideoApi,
	stubVideoDownload,
} from "./video-fixtures";

test("клавиатура и reduced motion: «Скачать» отрабатывает с Enter и показывает успех", async ({
	page,
}) => {
	await page.emulateMedia({ reducedMotion: "reduce" });
	await stubAuthedSession(page);
	await stubVideoApi(page);
	await stubVideoDownload(page);
	await page.goto("/video/1");

	const button = page.getByTestId("video-download");
	await expect(button).toBeVisible();
	await button.focus();
	await expect(button).toBeFocused();

	const downloadPromise = page.waitForEvent("download");
	await page.keyboard.press("Enter");
	const download = await downloadPromise;
	expect(download.suggestedFilename()).toBe("film-1.mp4");
	await expect(button).toHaveAttribute("data-state", "success");
	await expect(button).toContainText("Готово");

	const animationDuration = await page.evaluate(() => {
		const probe = document.createElement("div");
		probe.className = "flux-heart-pop";
		document.body.appendChild(probe);
		const value = getComputedStyle(probe).animationDuration;
		probe.remove();
		return value;
	});
	expect(Number.parseFloat(animationDuration)).toBeLessThan(0.01);
});

test("touch: карточка открывается тапом на мобильном вьюпорте", async ({
	browser,
}) => {
	const context = await browser.newContext({
		hasTouch: true,
		viewport: { width: 390, height: 844 },
		locale: "ru-RU",
	});
	const page = await context.newPage();
	await stubAuthedSession(page);
	await stubVideoApi(page);
	await page.goto("/video");

	const card = page.locator('a[href="/video/1"]').first();
	await expect(card).toBeVisible();
	await card.tap();
	await expect(page).toHaveURL(VIDEO_DETAIL_URL);
	await context.close();
});

test("пустой поиск показывает оформленный EmptyState, а не голый текст", async ({
	page,
}) => {
	await stubAuthedSession(page);
	await stubVideoApi(page);
	await page.goto("/video");

	await page.getByLabel("Поиск по названию").fill("небылица");
	await expect(page.getByTestId("video-empty")).toBeVisible();
	await expect(page.getByTestId("video-empty")).toContainText(
		"Попробуйте изменить запрос или сбросить фильтры.",
	);
});
