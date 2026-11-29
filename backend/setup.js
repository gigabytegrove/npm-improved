import { afterActivation } from "./lib/update-activation.js";
import { installPlugins } from "./lib/certbot.js";
import { startInstanceSecurityReconciler } from "./internal/instance-security.js";
import { startDynamicDNS } from "./lib/dynamic-dns.js";
import internalDisasterRecovery from "./internal/disaster-recovery.js";
import utils from "./lib/utils.js";
import { setup as logger } from "./logger.js";
import authModel from "./models/auth.js";
import certificateModel from "./models/certificate.js";
import settingModel from "./models/setting.js";
import userModel from "./models/user.js";
import userPermissionModel from "./models/user_permission.js";

export const isSetup = async () => {
	const row = await userModel.query().select("id").where("is_deleted", 0).first();
	return row?.id > 0;
};

/**
 * Creates a default admin users if one doesn't already exist in the database
 *
 * @returns {Promise}
 */
const setupDefaultUser = async () => {
	const initialAdminEmail = process.env.INITIAL_ADMIN_EMAIL;
	const initialAdminPassword = process.env.INITIAL_ADMIN_PASSWORD;

	// This will only create a new user when there are no active users in the database
	// and the INITIAL_ADMIN_EMAIL and INITIAL_ADMIN_PASSWORD environment variables are set.
	// Otherwise, users should be shown the setup wizard in the frontend.
	// I'm keeping this legacy behavior in case some people are automating deployments.

	if (!initialAdminEmail || !initialAdminPassword) {
		return Promise.resolve();
	}

	const userIsetup = await isSetup();
	if (!userIsetup) {
		// Create a new user and set password
		logger.info("Creating configured initial administrator.");

		const data = {
			is_deleted: 0,
			email: initialAdminEmail,
			name: "Administrator",
			nickname: "Admin",
			avatar: "",
			roles: ["admin"],
		};

		const user = await userModel.query().insertAndFetch(data);

		await authModel.query().insert({
			user_id: user.id,
			type: "password",
			secret: initialAdminPassword,
			meta: {},
		});

		await userPermissionModel.query().insert({
			user_id: user.id,
			visibility: "all",
			proxy_hosts: "manage",
			redirection_hosts: "manage",
			dead_hosts: "manage",
			streams: "manage",
			access_lists: "manage",
			certificates: "manage",
		});
		logger.info("Initial admin setup completed");
	}
};

/**
 * Creates default settings if they don't already exist in the database
 *
 * @returns {Promise}
 */
const setupDefaultSettings = async () => {
	const defaults = [
		{
			id: "default-site",
			name: "Default Site",
			description: "What to show when Nginx is hit with an unknown Host",
			value: "congratulations",
			meta: {},
		},
		{
			id: "certificate-lifecycle",
			name: "Certificate Lifecycle",
			description: "Controls quarantine and automatic cleanup of unused certificates",
			value: "enabled",
			meta: {
				unused_retention_days: 30,
				purge_custom_certificates: true,
			},
		},
		{
			id: "http-protection",
			name: "HTTP Protection",
			description: "Controls request-rate, connection, and slow-client protection for HTTP hosts",
			value: "standard",
			meta: {
				trusted_networks: [],
			},
		},
	];

	for (const setting of defaults) {
		const row = await settingModel.query().select("id").where({ id: setting.id }).first();
		if (!row?.id) {
			await settingModel.query().insert(setting);
			logger.info(`Default setting added: ${setting.id}`);
		}
	}
};

/**
 * Installs all Certbot plugins which are required for an installed certificate
 *
 * @returns {Promise}
 */
const setupCertbotPlugins = async () => {
	const certificates = await certificateModel.query().where("is_deleted", 0).andWhere("provider", "letsencrypt");

	if (certificates?.length) {
		const plugins = [];

		certificates.map((certificate) => {
			if (certificate.meta && certificate.meta.dns_challenge === true) {
				if (plugins.indexOf(certificate.meta.dns_provider) === -1) {
					plugins.push(certificate.meta.dns_provider);
				}

				// Deliberately does NOT write the DNS credentials file here any more.
				//
				// It used to, so that a later `certbot renew` would find the path recorded in its
				// renewal config. The effect was that every backend restart rewrote a plaintext
				// DNS provider API token for every DNS-01 certificate, and left it there.
				//
				// internalCertificate now writes that file immediately before it runs certbot and
				// removes it again afterwards, so there is exactly one writer and the credential
				// is on disk only for the length of a certbot run. Recreating the files at boot
				// would put every one of them straight back.
			}
			return true;
		});

		await installPlugins(plugins);

		if (plugins.length) {
			logger.info(`Added Certbot plugins ${plugins.join(", ")}`);
		}
	}
};

/**
 * Starts a timer to call run the logrotation binary every two days
 * @returns {Promise}
 */
const setupLogrotation = () => {
	const intervalTimeout = 1000 * 60 * 60 * 24 * 2; // 2 days

	const runLogrotate = async () => {
		try {
			await utils.exec("logrotate /etc/logrotate.d/nginx-proxy-manager");
			logger.info("Logrotate completed.");
		} catch (e) {
			logger.warn(e);
		}
	};

	logger.info("Logrotate Timer initialized");
	setInterval(runLogrotate, intervalTimeout);
	// And do this now as well
	return runLogrotate();
};

/**
 * Starts encrypted local disaster-recovery backups when explicitly configured.
 *
 * The passphrase is supplied only through NPM_BACKUP_PASSPHRASE and is never
 * written to the database. Backups are retained under /data/backups where the
 * native recovery console can retrieve them even when the Node API is unhealthy.
 */
const setupDisasterRecoveryBackups = () => {
	const config = internalDisasterRecovery.getScheduledBackupConfig();
	if (!config.enabled) {
		logger.info("Scheduled disaster-recovery backups are disabled");
		return Promise.resolve();
	}

	const intervalMs = config.intervalHours * 60 * 60 * 1000;
	let running = false;
	const run = async () => {
		if (running) return;
		running = true;
		try {
			const result = await internalDisasterRecovery.runScheduledBackup();
			if (!result.skipped) {
				logger.info(`Scheduled disaster-recovery backup created: ${result.name}`);
			}
		} catch (err) {
			logger.error("Scheduled disaster-recovery backup failed:", err);
		} finally {
			running = false;
		}
	};

	logger.info(
		`Scheduled disaster-recovery backups enabled: scope=${config.scope}, interval=${config.intervalHours}h, retention=${config.retention}`,
	);
	setTimeout(run, 60 * 1000);
	setInterval(run, intervalMs);
	return Promise.resolve();
};

export default async () => {
	await setupDefaultUser();
	await setupDefaultSettings();
	await setupCertbotPlugins();
	// Firewall reconciliation is required for candidate health. Network
	// changes, scheduled backups and certificate side effects wait for commit.
	startInstanceSecurityReconciler();
	afterActivation(() => {
		Promise.resolve().then(setupLogrotation).then(setupDisasterRecoveryBackups)
			.then(startDynamicDNS).catch((error) => logger.error("Startup maintenance failed:", error));
	});
};
