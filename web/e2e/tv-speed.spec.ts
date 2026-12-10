import { expect, test } from "@playwright/test";
import { stubAuthedSession, stubVideoApi } from "./video-fixtures";

const VIDEO_DETAIL_PATTERN = /\/video\/1(\?|$)/;

// ТВ-режим web: OSD вместо нативных контролов, селектор скорости видео
// (`VideoSpeedSelect`) намеренно не рендерится — на пульте его неудобно
// менять, а OSD не перегружали. Тест страхует условие `!tvMode`: если его
// уберут, в ТВ-режиме появится комбобокс «Скорость».
//
// Режим включается через `?tv=1` и живёт в localStorage, поэтому идём через
// список (как остальные tv-тесты), а не прямо на деталь.
test("ТВ: селектор скорости скрыт, OSD на месте", async ({ page }) => {
	await stubAuthedSession(page);
	await stubVideoApi(page);
	await page.goto("/video?tv=1");
	await page.getByRole("link", { name: "Первый фильм" }).click();
	await expect(page).toHaveURL(VIDEO_DETAIL_PATTERN);

	await expect(page.getByTestId("tv-video-osd")).toBeVisible();
	await expect(page.locator("video")).not.toHaveAttribute("controls", "");
	await expect(page.getByRole("combobox", { name: "Скорость" })).toHaveCount(0);
});
