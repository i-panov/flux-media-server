/* global localStorage, window, document */
// CSP запрещает inline-скрипты, а схема темы должна быть выставлена до
// первой отрисовки — иначе будет вспышка темы.
(() => {
	try {
		const stored = localStorage.getItem("mantine-color-scheme-value");
		const dark = window.matchMedia("(prefers-color-scheme: dark)").matches;
		const scheme =
			stored === "light" || stored === "dark"
				? stored
				: dark
					? "dark"
					: "light";
		document.documentElement.setAttribute(
			"data-mantine-color-scheme",
			scheme,
		);
	} catch {
		// Приватный режим или отключённое хранилище: Mantine выберет
		// схему сам, вспышка темы не критична.
	}
})();
