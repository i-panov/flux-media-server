import { Alert, Button, Code, Group, Loader, Stack, Text } from "@mantine/core";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { DeviceCodeResponse } from "../../api/auth";
import { pollDeviceCode } from "../../api/auth";
import { getWebDeviceId } from "../../api/deviceId";
import {
	adoptSessionUser,
	useCreateDeviceCodeMutation,
} from "../../api/session";
import { QrCode } from "./QrCode";

// QR-вход для ТВ/приставки: показываем QR и короткий код, опрашиваем
// сервер, пока пользователь не подтвердит вход на телефоне/десктопе.
export function DeviceQrLogin() {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const { redirect: redirectTo } = useSearch({ from: "/login" });
	const create = useCreateDeviceCodeMutation();
	const [data, setData] = useState<DeviceCodeResponse | null>(null);
	const [status, setStatus] = useState<
		"loading" | "waiting" | "expired" | "error"
	>("loading");
	const startedRef = useRef(false);

	const start = useCallback(() => {
		setStatus("loading");
		create.mutate(
			{ deviceId: getWebDeviceId(), deviceName: "Web TV", platform: "web-tv" },
			{
				onSuccess: (result) => {
					setData(result);
					setStatus("waiting");
				},
				onError: () => setStatus("error"),
			},
		);
	}, [create]);

	useEffect(() => {
		if (startedRef.current) return;
		startedRef.current = true;
		start();
	}, [start]);

	useEffect(() => {
		if (data === null || status !== "waiting") return;
		let cancelled = false;
		let timer: ReturnType<typeof setTimeout> | undefined;
		let failures = 0;
		const tick = async () => {
			try {
				const result = await pollDeviceCode(data.device_code);
				if (cancelled) return;
				if (result.status === "ok") {
					failures = 0;
					adoptSessionUser(result.user);
					if (redirectTo !== undefined) {
						try {
							const target = new URL(redirectTo, window.location.origin);
							if (target.origin === window.location.origin) {
								window.location.assign(
									`${target.pathname}${target.search}${target.hash}`,
								);
								return;
							}
						} catch {
							// fallback ниже
						}
					}
					void navigate({ to: "/video" });
					return;
				}
				if (result.status === "pending") {
					failures = 0;
					timer = setTimeout(() => void tick(), data.interval * 1000);
					return;
				}
				setStatus(result.status === "expired" ? "expired" : "error");
			} catch {
				if (cancelled) return;
				failures += 1;
				if (failures >= 5) {
					setStatus("error");
					return;
				}
				// Транзиентный обрыв/429/5xx опроса не должен обрывать QR-вход:
				// пробуем на следующем тике, а не создаём новый код.
				timer = setTimeout(() => void tick(), data.interval * 1000);
			}
		};
		timer = setTimeout(() => void tick(), data.interval * 1000);
		return () => {
			cancelled = true;
			if (timer !== undefined) clearTimeout(timer);
		};
	}, [data, status, navigate, redirectTo]);

	if (status === "loading" || create.isPending) {
		return (
			<Stack align="center" gap="sm" py="md">
				<Loader />
				<Text size="sm" c="dimmed">
					{t("auth.qrLoading")}
				</Text>
			</Stack>
		);
	}

	if (status === "error" || data === null) {
		return (
			<Alert color="red" variant="light">
				{t("auth.qrError")}
			</Alert>
		);
	}

	if (status === "expired") {
		return (
			<Stack align="center" gap="sm">
				<Alert color="yellow" variant="light">
					{t("auth.qrExpired")}
				</Alert>
				<Button onClick={start}>{t("auth.qrRetry")}</Button>
			</Stack>
		);
	}

	return (
		<Stack align="center" gap="sm">
			<QrCode
				value={data.verification_uri_complete}
				label={t("auth.qrLabel")}
			/>
			<Text size="sm" c="dimmed" ta="center">
				{t("auth.qrHint")}
			</Text>
			<Group gap="xs">
				<Text size="sm">{t("auth.qrCode")}</Text>
				<Code fz="lg" data-testid="device-user-code">
					{data.user_code}
				</Code>
			</Group>
			<Text size="xs" c="dimmed" ta="center">
				{data.verification_uri}
			</Text>
			<Button variant="subtle" size="xs" onClick={start}>
				{t("auth.qrRetry")}
			</Button>
		</Stack>
	);
}
