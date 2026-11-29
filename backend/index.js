#!/usr/bin/env node

import app from "./app.js";
import internalCertificate from "./internal/certificate.js";
import { quarantineOrphanedHostConfigs, refreshAcmeHostConfigs } from "./internal/acme-config-refresh.js";
import { upgradeExistingAnalyticsHostConfigs } from "./internal/proxy-analytics.js";
import { startAnalyticsWorker } from "./internal/analytics-executor.js";
import { initializeNodeBlocking } from "./internal/analytics-blocking.js";
import internalDatabaseManager from "./internal/database-manager.js";
import internalIpRanges from "./internal/ip_ranges.js";
import internalInstanceSync from "./internal/instance-sync.js";
import internalUpdateManager from "./internal/update-manager.js";
import { refreshBuiltinDefaultSite } from "./lib/default-site-template.js";
import { global as logger } from "./logger.js";
import { migrateUp } from "./migrate.js";
import { getCompiledSchema } from "./schema/index.js";
import setup from "./setup.js";
import { afterActivation } from "./lib/update-activation.js";

const IP_RANGES_FETCH_ENABLED = process.env.IP_RANGES_FETCH_ENABLED !== "false";

async function appStart() {
	return migrateUp()
		.then(async () => {
			const shared = await internalDatabaseManager.initializeSharedMode();
			if (shared.restartRequired) {
				setTimeout(() => process.exit(0), 250);
				return new Promise(() => {});
			}
		})
		.then(setup)
		// Restore NPMX node identity from its pre-update checkpoint before
		// exposing APIs, health checks, or starting synchronization timers.
		.then(() => internalUpdateManager.reconcileClusterIdentityCheckpoint())
		.then(() => refreshBuiltinDefaultSite().catch((err) => {
			logger.warn(`Built-in default site refresh failed: ${err.message}`);
		}))
		.then(() =>
			internalUpdateManager.reconcileAudit().catch((err) => {
				logger.warn(`Update audit reconciliation failed: ${err instanceof Error ? err.message : String(err)}`);
			}),
		)
		.then(getCompiledSchema)
		.then(() => {
			if (!IP_RANGES_FETCH_ENABLED) {
				logger.info("IP Ranges fetch is disabled by environment variable");
				return;
			}
			logger.info("IP Ranges fetch is enabled");
			return internalIpRanges.fetch().catch((err) => {
				logger.error("IP Ranges fetch failed, continuing anyway:", err.message);
			});
		})
		.then(() => {
			afterActivation(() => {
			internalCertificate.initTimer();
			try { initializeNodeBlocking(); }
			catch (err) { logger.error(`Analytics blocking activation failed: ${err.message}`); }
			if (process.env.NPM_ANALYTICS_ENABLED !== "false") {
				try { upgradeExistingAnalyticsHostConfigs(); }
				catch (err) { logger.warn(`Analytics config activation failed: ${err.message}`); }
				try { startAnalyticsWorker(); }
				catch (err) { logger.warn(`Analytics worker startup failed: ${err.message}`); }
			}
			internalIpRanges.initTimer();
			internalInstanceSync.initTimer();
			internalDatabaseManager.initWatcher();
			});

			const server = app.listen(3000, process.env.NPM_DOCKER_NETWORK_MODE === "host" ? "127.0.0.1" : "0.0.0.0", () => {
				logger.info(`Backend PID ${process.pid} listening on port 3000 ...`);
				// Upgrade persisted configs only after the management API is ready.
				// Each changed file is validated and restored automatically on
				// failure; existing certificate and proxy traffic remains intact.
				afterActivation(() => setTimeout(() => {
					// First quarantine orphaned Nginx configs, then refresh active
					// hosts. A deleted host must never intercept a valid host's
					// Let's Encrypt HTTP-01 challenge again.
					(async () => {
						const orphaned = await quarantineOrphanedHostConfigs();
						if (orphaned.errors.length) {
							logger.error("Nginx orphan reconciliation encountered errors; review logs before requesting certificates.");
						}
						await refreshAcmeHostConfigs();
					})().catch((err) => {
						logger.error(`Nginx startup reconciliation failed: ${err instanceof Error ? err.message : String(err)}`);
					});
				}, 2000).unref?.());

				process.on("SIGTERM", () => {
					logger.info(`PID ${process.pid} received SIGTERM`);
					server.close(() => {
						logger.info("Stopping.");
						process.exit(0);
					});
				});
			});
		})
		.catch((err) => {
			logger.error(`Startup Error: ${err.message}`, err);
			setTimeout(appStart, 1000);
		});
}

try {
	appStart();
} catch (err) {
	logger.fatal(err);
	process.exit(1);
}
