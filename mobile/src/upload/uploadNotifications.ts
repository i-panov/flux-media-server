import * as Notifications from "expo-notifications";
import { Platform } from "react-native";
import { t } from "../i18n";
import type { UploadBatchStats } from "./queue";

// Системное уведомление о ходе пачки: паритет с legacy Flutter. Живёт,
// пока идут загрузки; очередь по-прежнему связана с экраном (уход отменяет
// пачку — это отдельное решение, см. useUploadQueue).
const CHANNEL_ID = "uploads";
const NOTIFICATION_TITLE_KEY = "upload.notificationTitle";

let permission: boolean | null = null;
let currentId: string | null = null;

export async function ensureUploadNotifications(): Promise<boolean> {
	if (permission !== null) {
		return permission;
	}
	try {
		const existing = await Notifications.getPermissionsAsync();
		let granted = existing.granted;
		if (!granted) {
			granted = (await Notifications.requestPermissionsAsync()).granted;
		}
		if (granted && Platform.OS === "android") {
			await Notifications.setNotificationChannelAsync(CHANNEL_ID, {
				name: t(NOTIFICATION_TITLE_KEY),
				// Enum реэкспортируется через `export *`, статический анализатор
				// этого не видит (в рантайме значение есть — проверено по build/index.js).
				// eslint-disable-next-line import/namespace
				importance: Notifications.AndroidImportance.LOW,
			});
		}
		permission = granted;
		return granted;
	} catch {
		// Платформа/сборка без уведомлений — тихо работаем без них.
		permission = false;
		return false;
	}
}

export function uploadNotificationBody(stats: UploadBatchStats): string {
	const values = {
		done: stats.done,
		total: stats.total,
		percent: stats.percent ?? 0,
	};
	return stats.percent === null
		? t("upload.notificationWaiting", values)
		: t("upload.notificationProgress", values);
}

export async function showUploadProgress(
	stats: UploadBatchStats,
): Promise<void> {
	if (!(await ensureUploadNotifications())) {
		return;
	}
	try {
		if (currentId !== null) {
			await Notifications.dismissNotificationAsync(currentId);
			currentId = null;
		}
		currentId = await Notifications.scheduleNotificationAsync({
			content: {
				title: t(NOTIFICATION_TITLE_KEY),
				body: uploadNotificationBody(stats),
				sticky: true,
				autoDismiss: false,
				sound: false,
				data: { screen: "upload" },
			},
			trigger: null,
		});
	} catch {
		// Уведомление — индикатор, а не часть контракта загрузки.
	}
}

export async function clearUploadProgress(): Promise<void> {
	if (currentId === null) {
		return;
	}
	const id = currentId;
	currentId = null;
	try {
		await Notifications.dismissNotificationAsync(id);
	} catch {
		// Уже снято системой/пользователем.
	}
}
