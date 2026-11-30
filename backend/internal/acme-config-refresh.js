import fs from "node:fs";
import { applyConfigBatch } from "../lib/nginx-config-batch.js";
import { reconcileOrphanedHostConfigs } from "../lib/orphan-config-reconciliation.js";
import internalNginx from "./nginx.js";
import settingModel from "../models/setting.js";
import { normalizeHostProtectionProfile, protectionConfigEntries } from "../lib/protection.js";
import proxyHostModel from "../models/proxy_host.js";
import redirectionHostModel from "../models/redirection_host.js";
import deadHostModel from "../models/dead_host.js";
import { global as logger } from "../logger.js";

const ACME_INCLUDE = "include conf.d/include/letsencrypt-acme-challenge.conf;";

// An image upgrade changes the templates, but does not automatically replace
// host-specific .conf files persisted in /data. Refresh only hosts whose active
// config still lacks the cluster-aware ACME location or still uses the\n// legacy Analytics Center deny variables, which can block ACME requests. Stage
// all changes and activate them together; unchanged bytes never cause a reload.
export const refreshAcmeHostConfigs = async () => {
	let attempted = 0;
	let updated = 0;
	const errors = [];
	const protection = await settingModel.query().findById("http-protection");
	if (!protection) throw new Error("HTTP protection setting is missing");
	const entries = protectionConfigEntries(protection);
	const policyPaths = new Set(entries.map(entry => entry.livePath));
	for (const [model, type] of [
		[proxyHostModel, "proxy_host"],
		[redirectionHostModel, "redirection_host"],
		[deadHostModel, "dead_host"],
	]) {
		const rows = await model.query()
			.where("is_deleted", 0)
			.andWhere("enabled", 1)
			.allowGraph(model.defaultAllowGraph)
			.withGraphFetched(`[${model.defaultExpand.join(", ")}]`);
		for (const host of rows) {
			const filename = internalNginx.getConfigName(type, host.id);
			let current = "";
			try {
				current = fs.readFileSync(filename, "utf8");
			} catch (err) {
				if (err?.code !== "ENOENT") {
					errors.push(`${type}#${host.id}: ${err.message}`);
					continue;
				}
			}
			const profile = normalizeHostProtectionProfile(host.meta?.protection_profile);
			const needsProtectionRefresh = ["standard", "aggressive"].includes(profile) &&
				!current.includes(`include /data/nginx/protection/${profile}.conf;`);
			if (current.includes(ACME_INCLUDE) &&
				!current.includes("$npmi_analytics_block_ip") &&
				!current.includes("$npmi_analytics_block_ua") && !needsProtectionRefresh) continue;
			attempted++;
			entries.push({
				livePath: filename,
				renderCandidate: (candidate) => internalNginx.generateConfig(type, host, candidate),
			});
		}
	}
	try {
		if (entries.length) {
			const result = await applyConfigBatch({
				entries, validate: internalNginx.test, reload: internalNginx.reload,
				log: (message) => logger.error(message),
			});
			updated = result.changedPaths.filter(filename => !policyPaths.has(filename)).length;
			const policyUpdated = result.changed - updated;
			if (policyUpdated) logger.info(`HTTP protection reconciliation: updated ${policyUpdated} policy files`);
		}
	} catch (err) {
		errors.push(err instanceof Error ? err.message : String(err));
	}
	if (attempted) logger.info(`ACME/protection template refresh: updated ${updated}/${attempted} enabled host configs`);
	for (const message of errors) logger.error(`ACME template refresh failed: ${message}`);
	return { attempted, updated, errors };
};

/**
 * Reconcile generated configs against the authoritative database before
 * template refresh. Unlike refreshAcmeHostConfigs, this catches files whose
 * records were deleted or rolled back by a failed certificate request.
 */
export const quarantineOrphanedHostConfigs = async () => {
	const result = await reconcileOrphanedHostConfigs({
		groups: [
			{ type: "proxy_host", model: proxyHostModel, directory: "/data/nginx/proxy_host" },
			{ type: "redirection_host", model: redirectionHostModel, directory: "/data/nginx/redirection_host" },
			{ type: "dead_host", model: deadHostModel, directory: "/data/nginx/dead_host" },
		],
		getConfigName: internalNginx.getConfigName,
		validate: internalNginx.test,
		reload: internalNginx.reload,
		log: (message) => logger.warn(message),
	});
	for (const message of result.errors) {
		logger.error(`Nginx orphan reconciliation failed: ${message}`);
	}
	if (result.quarantined.length) {
		logger.warn(`Nginx orphan reconciliation quarantined ${result.quarantined.length} stale configuration files (backups in /data/nginx/orphan-quarantine)`);
	}
	return result;
};
