const fs = require("node:fs");
const path = require("node:path");
const { withAndroidManifest, withDangerousMod } = require("@expo/config-plugins");

// Паритет с Flutter: домашний сервер может отдавать HTTPS с
// самоподписанным сертификатом. Android доверяет только системным CA,
// поэтому добавляем user-хранилище в trust-anchors и подключаем
// network-security-config к приложению. Пользователь один раз ставит
// сертификат сервера как CA (Настройки → Безопасность → Шифрование).
// Плагин намеренно НЕ отключает проверку сертификатов целиком.
// Доверяем user-CA только для локальных адресов и явно заданного сервера
// (EXPO_PUBLIC_API_BASE / FLUX_TRUSTED_SELF_SIGNED_HOSTS): глобальный
// user-CA в base-config доверял бы любому установленному CA для всех
// доменов. Android domain-config не поддерживает CIDR, поэтому для
// произвольного LAN-IP с самоподписанным сертификатом укажите его в env.
function trustedHosts() {
	const hosts = new Set(["localhost", "10.0.2.2"]);
	const extra = process.env.FLUX_TRUSTED_SELF_SIGNED_HOSTS ?? "";
	for (const raw of extra.split(",")) {
		const host = raw.trim();
		if (host !== "") hosts.add(host);
	}
	const base = process.env.EXPO_PUBLIC_API_BASE ?? "";
	if (base !== "") {
		try {
			const { hostname } = new URL(base);
			if (hostname !== "") hosts.add(hostname);
		} catch {
			// Некорректный env не должен ломать prebuild.
		}
	}
	return [...hosts];
}

function networkSecurityConfig() {
	const domains = trustedHosts()
		.map(
			(host) => `        <domain includeSubdomains="true">${host}</domain>`,
		)
		.join("\n");
	return `<?xml version="1.0" encoding="utf-8"?>
<network-security-config>
    <base-config cleartextTrafficPermitted="true">
        <trust-anchors>
            <certificates src="system" />
        </trust-anchors>
    </base-config>
    <domain-config cleartextTrafficPermitted="true">
${domains}
        <domain includeSubdomains="true">local</domain>
        <trust-anchors>
            <certificates src="system" />
            <certificates src="user" />
        </trust-anchors>
    </domain-config>
</network-security-config>
`;
}

module.exports = function withSelfSignedTrust(config) {
	const withManifest = withAndroidManifest(config, (cfg) => {
		const application = cfg.modResults.manifest.application?.[0];
		if (application) {
			application.$["android:networkSecurityConfig"] =
				"@xml/network_security_config";
		}
		return cfg;
	});

	return withDangerousMod(withManifest, [
		"android",
		async (cfg) => {
			const dir = path.join(
				cfg.modRequest.projectRoot,
				"android",
				"app",
				"src",
				"main",
				"res",
				"xml",
			);
			fs.mkdirSync(dir, { recursive: true });
			fs.writeFileSync(
				path.join(dir, "network_security_config.xml"),
				networkSecurityConfig(),
			);
			return cfg;
		},
	]);
};
