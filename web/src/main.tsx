import { configureApi, createWebTransport } from "@flux/shared";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { clearSessionData } from "./api/session";
import { clearPersistedQueue } from "./features/player/playerPersistence";
import { getRouter, router } from "./router";
import "./i18n";
import "./styles.css";

// Веб раздаётся Go-сервером с того же origin (см. server.web_dist), поэтому
// API и cookie-сессия first-party. Отдельный API-origin не поддерживаем:
// SameSite=Lax-куки кросс-сайт не отправляются, а медиа-ссылки относительные.
configureApi({
	baseUrl: "/api",
	transport: createWebTransport(),
	onAuthFailure: () => {
		// Refresh-сессия мертва: без этого вкладка остаётся «залогиненной»,
		// а каждый экран показывает ошибки загрузки.
		clearSessionData();
		clearPersistedQueue();
		const current = window.location.pathname + window.location.search;
		void router.navigate({
			to: "/login",
			search: current.startsWith("/login") ? {} : { redirect: current },
		});
	},
});

const rootElement = document.getElementById("root");
if (rootElement === null) {
	throw new Error("Root element not found");
}

createRoot(rootElement).render(
	<StrictMode>
		<RouterProvider router={getRouter()} />
	</StrictMode>,
);
