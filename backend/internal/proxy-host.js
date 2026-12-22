import fs from "node:fs";
import _ from "lodash";
import errs from "../lib/error.js";
import { castJsonIfNeed } from "../lib/helpers.js";
import { deleteUncommittedRow, restoreModelRow, snapshotModelRow } from "../lib/model-rollback.js";
import { normalizeProxyHostPool } from "../lib/upstream-pool.js";
import utils from "../lib/utils.js";
import proxyHostModel from "../models/proxy_host.js";
import { global as logger } from "../logger.js";
import internalAuditLog from "./audit-log.js";
import internalCertificate from "./certificate.js";
import internalHost from "./host.js";
import internalNginx from "./nginx.js";
import internalInstanceSync from "./instance-sync.js";

const omissions = () => {
	return ["is_deleted", "owner.is_deleted"];
};

// Tag operation failures without leaking raw backend errors to the browser.
const runProxyStage = async (stage, operation) => {
	try {
		return await operation();
	} catch (err) {
		logger.error(`Proxy host ${stage} failed:`, err);
		if (err?.public) {
			throw err;
		}
		throw new errs.ConfigurationError(
			`Proxy host ${stage} failed. Check NPM Improved server logs for details.`,
			err,
		);
	}
};

const internalProxyHost = {
	/**
	 * @param   {Access}  access
	 * @param   {Object}  data
	 * @returns {Promise}
	 */
	create: async (access, data) => {
		let thisData = { ...data };
		try {
			thisData = { ...thisData, ...normalizeProxyHostPool(thisData) };
		} catch (err) {
			throw new errs.ValidationError(err instanceof Error ? err.message : String(err));
		}
		const createCertificate = thisData.certificate_id === "new";
		const requestedTls = {
			ssl_forced: Boolean(thisData.ssl_forced),
			http2_support: Boolean(thisData.http2_support),
			hsts_enabled: Boolean(thisData.hsts_enabled),
			hsts_subdomains: Boolean(thisData.hsts_subdomains),
		};
		if (createCertificate) {
			delete thisData.certificate_id;
		}

		await access.can("proxy_hosts:create", thisData);

		const checks = await Promise.all(thisData.domain_names.map((domainName) => internalHost.isHostnameTaken(domainName)));
		for (const result of checks) {
			if (result.is_taken) {
				throw new errs.ValidationError(`${result.hostname} is already in use`);
			}
		}

		thisData.owner_user_id = access.token.getUserId(1);
		thisData = internalHost.cleanSslHstsData(thisData);
		thisData = internalHost.cleanProtectionData(thisData);
		if (typeof thisData.advanced_config === "undefined") {
			thisData.advanced_config = "";
		}

		const row = await proxyHostModel.query().insertAndFetch(thisData).then(utils.omitRow(omissions()));
		let freshRow;

		try {
			// Stage and activate the HTTP host before asking Let's Encrypt
			// for a certificate. No node may attempt the HTTP-01 challenge
			// until all paired peers have installed this host configuration.
			freshRow = await internalProxyHost.get(access, {
				id: row.id,
				expand: ["certificate", "owner", "access_list.[clients,items]"],
			});
			if (freshRow.enabled) {
				freshRow.meta = await runProxyStage("HTTP host staging", () =>
					internalNginx.configure(proxyHostModel, "proxy_host", freshRow, {
						userId: access.token.getUserId(1),
						operation: "create",
					}));
			}
			if (createCertificate) {
				if (!freshRow.enabled) {
					throw new errs.ValidationError("Cannot issue a new HTTP-01 certificate until the proxy host is enabled");
				}
				if (!thisData.meta?.dns_challenge) {
					await runProxyStage("NPMX host readiness", () =>
					internalInstanceSync.awaitHostReadiness(row.id, freshRow.domain_names));
				}
				const cert = await runProxyStage("SSL certificate request", () =>
					internalCertificate.createQuickCertificate(access, thisData, { coordinatedHost: true }));
				thisData.certificate_id = cert.id;
				await proxyHostModel.query().where("id", row.id).patch({
					certificate_id: cert.id,
					...internalHost.cleanSslHstsData({ ...requestedTls, certificate_id: cert.id }),
				});
				freshRow = await internalProxyHost.get(access, {
					id: row.id,
					expand: ["certificate", "owner", "access_list.[clients,items]"],
				});
				freshRow.meta = await runProxyStage("TLS host activation", () =>
					internalNginx.configure(proxyHostModel, "proxy_host", freshRow, {
						userId: access.token.getUserId(1),
						operation: "activate-certificate",
					}));
				await runProxyStage("NPMX certificate distribution", () =>
					internalInstanceSync.awaitHostReadiness(row.id, freshRow.domain_names, {
						phase: "certificate", certificateId: cert.id,
					}));
			}
		} catch (err) {
			// A new host may already have a generated .conf even if SSL
			// issuance or a later step fails. Revert both filesystem and
			// database; removing only the row leaves an active ghost vhost
			// that can shadow a later host with the same hostname.
			try {
				const configPath = internalNginx.getConfigName("proxy_host", row.id);
				if (fs.existsSync(configPath)) {
					await internalNginx.removeConfigTransactional(
						proxyHostModel,
						"proxy_host",
						row,
						{ operation: "failed-create-rollback", recordRevision: false },
					);
				}
				await deleteUncommittedRow(proxyHostModel, row.id);
			} catch (rollbackErr) {
				// Do not delete the database row if we could not remove its
				// active Nginx config: the record must remain visible for
				// diagnosis and recovery instead of creating a hidden orphan.
				logger.error(`CRITICAL: rollback of failed proxy host #${row.id} was incomplete:`, rollbackErr);
				throw new errs.ConfigurationError(
					`Proxy host creation failed; rollback of host #${row.id} could not finish. The record was preserved for safe recovery. Check server logs.`,
					rollbackErr,
				);
			}
			throw err;
		}

		thisData.meta = _.assign({}, thisData.meta || {}, freshRow.meta);
		await internalAuditLog.add(access, {
			action: "created",
			object_type: "proxy-host",
			object_id: freshRow.id,
			meta: thisData,
		});

		return freshRow;
	},

	/**
	 * @param  {Access}  access
	 * @param  {Object}  data
	 * @param  {Number}  data.id
	 * @return {Promise}
	 */
	update: async (access, data) => {
		let thisData = { ...data };
		const createCertificate = thisData.certificate_id === "new";
		if (createCertificate) {
			delete thisData.certificate_id;
		}

		await access.can("proxy_hosts:update", thisData.id);

		if (typeof thisData.domain_names !== "undefined") {
			const checks = await Promise.all(
				thisData.domain_names.map((domainName) => internalHost.isHostnameTaken(domainName, "proxy", thisData.id)),
			);
			for (const result of checks) {
				if (result.is_taken) {
					throw new errs.ValidationError(`${result.hostname} is already in use`);
				}
			}
		}

		const currentRow = await internalProxyHost.get(access, { id: thisData.id });
		if (currentRow.id !== thisData.id) {
			throw new errs.InternalValidationError(
				`Proxy Host could not be updated, IDs do not match: ${currentRow.id} !== ${thisData.id}`,
			);
		}
		try {
			thisData = { ...thisData, ...normalizeProxyHostPool(thisData, currentRow) };
		} catch (err) {
			throw new errs.ValidationError(err instanceof Error ? err.message : String(err));
		}

		const previousState = await snapshotModelRow(proxyHostModel, currentRow.id);

		// A retained managed certificate must cover all requested hostnames.
		const expansion = !createCertificate && Array.isArray(thisData.domain_names) &&
			currentRow.certificate_id &&
			(thisData.certificate_id === undefined || thisData.certificate_id === currentRow.certificate_id)
			? await internalCertificate.planProxyHostExpansion(access, currentRow.certificate_id, thisData.domain_names)
			: null;
		if (expansion && !(thisData.enabled ?? currentRow.enabled)) {
			throw new errs.ValidationError("Enable the proxy host before adding hostnames that require a new SSL certificate");
		}

		thisData = _.assign({}, { domain_names: currentRow.domain_names }, thisData);
		thisData = internalHost.cleanSslHstsData(thisData, currentRow);
		thisData = internalHost.cleanProtectionData(thisData, currentRow);

		await proxyHostModel.query().where({ id: thisData.id }).patch(thisData);

		let updatedRow;
		try {
			updatedRow = await internalProxyHost.get(access, {
				id: thisData.id,
				expand: ["owner", "certificate", "access_list.[clients,items]"],
			});

			if (updatedRow.enabled) {
				const newMeta = await runProxyStage("Nginx configuration", () => internalNginx.configure(proxyHostModel, "proxy_host", updatedRow, {
					userId: access.token.getUserId(1),
					operation: "update",
					previousSnapshot: previousState,
				}));
				updatedRow.meta = newMeta;
			}
			if (createCertificate || expansion) {
				if (!updatedRow.enabled) {
					throw new errs.ValidationError("Cannot issue a new HTTP-01 certificate until the proxy host is enabled");
				}
				const certificateData = expansion || {
					domain_names: updatedRow.domain_names,
					meta: _.assign({}, currentRow.meta, thisData.meta),
				};
				if (!certificateData.meta?.dns_challenge) {
					await runProxyStage("NPMX host readiness", () =>
						internalInstanceSync.awaitHostReadiness(updatedRow.id, updatedRow.domain_names));
				}
				const cert = await runProxyStage("SSL certificate request", () =>
					internalCertificate.createQuickCertificate(access, certificateData, {
						coordinatedHost: true,
						preserveLiveHosts: Boolean(expansion),
						validateHostnames: Boolean(expansion),
					}));
				thisData.certificate_id = cert.id;
				await proxyHostModel.query().where("id", updatedRow.id).patch({ certificate_id: cert.id });
				updatedRow = await internalProxyHost.get(access, {
					id: updatedRow.id,
					expand: ["owner", "certificate", "access_list.[clients,items]"],
				});
				updatedRow.meta = await runProxyStage("TLS host activation", () =>
					internalNginx.configure(proxyHostModel, "proxy_host", updatedRow, {
						userId: access.token.getUserId(1),
						operation: "activate-certificate",
					}));
				await runProxyStage("NPMX certificate distribution", () =>
					internalInstanceSync.awaitHostReadiness(updatedRow.id, updatedRow.domain_names, {
						phase: "certificate", certificateId: cert.id,
					}));
			}
		} catch (err) {
			await restoreModelRow(proxyHostModel, currentRow.id, previousState);
			// The HTTP staging configuration might already have been reloaded.
			// Restore the active Nginx host as well as the database snapshot.
			try {
				const restored = await internalProxyHost.get(access, {
					id: currentRow.id,
					expand: ["owner", "certificate", "access_list.[clients,items]"],
				});
				if (restored.enabled) {
					await internalNginx.configure(proxyHostModel, "proxy_host", restored, {
						userId: access.token.getUserId(1),
						operation: "failed-certificate-rollback",
						recordRevision: false,
					});
				}
			} catch (rollbackError) {
				logger.error("CRITICAL: proxy host update Nginx rollback failed:", rollbackError);
				throw new errs.ConfigurationError(
					"Proxy host update failed and the previous Nginx configuration could not be restored. Check server logs.",
					rollbackError,
				);
			}
			throw err;
		}

		await internalAuditLog.add(access, {
			action: "updated",
			object_type: "proxy-host",
			object_id: currentRow.id,
			meta: thisData,
		});

		return _.omit(internalHost.cleanRowCertificateMeta(updatedRow), omissions());
	},

	/**
	 * @param  {Access}   access
	 * @param  {Object}   data
	 * @param  {Number}   data.id
	 * @param  {Array}    [data.expand]
	 * @param  {Array}    [data.omit]
	 * @return {Promise}
	 */
	get: (access, data) => {
		const thisData = data || {};
		return access
			.can("proxy_hosts:get", thisData.id)
			.then((access_data) => {
				const query = proxyHostModel
					.query()
					.where("is_deleted", 0)
					.andWhere("id", thisData.id)
					.allowGraph(proxyHostModel.defaultAllowGraph)
					.first();

				if (access_data.permission_visibility !== "all") {
					query.andWhere("owner_user_id", access.token.getUserId(1));
				}

				if (typeof thisData.expand !== "undefined" && thisData.expand !== null) {
					query.withGraphFetched(`[${thisData.expand.join(", ")}]`);
				}

				return query.then(utils.omitRow(omissions()));
			})
			.then((row) => {
				if (!row?.id) {
					throw new errs.ItemNotFoundError(thisData.id);
				}
				const thisRow = internalHost.cleanRowCertificateMeta(row);
				// Custom omissions
				if (typeof thisData.omit !== "undefined" && thisData.omit !== null) {
					return _.omit(row, thisData.omit);
				}
				return thisRow;
			});
	},

	/**
	 * @param {Access}  access
	 * @param {Object}  data
	 * @param {Number}  data.id
	 * @param {String}  [data.reason]
	 * @returns {Promise}
	 */
	delete: async (access, data) => {
		await access.can("proxy_hosts:delete", data.id);
		const row = await internalProxyHost.get(access, { id: data.id });
		if (!row?.id) {
			throw new errs.ItemNotFoundError(data.id);
		}

		const previousState = await snapshotModelRow(proxyHostModel, row.id);
		await proxyHostModel.query().where("id", row.id).patch({ is_deleted: 1 });

		try {
			await internalNginx.removeConfigTransactional(proxyHostModel, "proxy_host", row, {
				userId: access.token.getUserId(1),
				operation: "delete",
				previousSnapshot: previousState,
			});
		} catch (err) {
			await restoreModelRow(proxyHostModel, row.id, previousState);
			throw err;
		}

		await internalAuditLog.add(access, {
			action: "deleted",
			object_type: "proxy-host",
			object_id: row.id,
			meta: _.omit(row, omissions()),
		});
		return true;
	},

	/**
	 * @param {Access}  access
	 * @param {Object}  data
	 * @param {Number}  data.id
	 * @param {String}  [data.reason]
	 * @returns {Promise}
	 */
	enable: async (access, data) => {
		await access.can("proxy_hosts:update", data.id);
		const row = await internalProxyHost.get(access, {
			id: data.id,
			expand: ["certificate", "owner", "access_list"],
		});
		if (!row?.id) {
			throw new errs.ItemNotFoundError(data.id);
		}
		if (row.enabled) {
			throw new errs.ValidationError("Host is already enabled");
		}

		const previousState = await snapshotModelRow(proxyHostModel, row.id);
		row.enabled = 1;
		await proxyHostModel.query().where("id", row.id).patch({ enabled: 1 });

		try {
			await internalNginx.configure(proxyHostModel, "proxy_host", row, {
				userId: access.token.getUserId(1),
				operation: "enable",
				previousSnapshot: previousState,
			});
		} catch (err) {
			await restoreModelRow(proxyHostModel, row.id, previousState);
			throw err;
		}

		await internalAuditLog.add(access, {
			action: "enabled",
			object_type: "proxy-host",
			object_id: row.id,
			meta: _.omit(row, omissions()),
		});
		return true;
	},

	/**
	 * @param {Access}  access
	 * @param {Object}  data
	 * @param {Number}  data.id
	 * @param {String}  [data.reason]
	 * @returns {Promise}
	 */
	disable: async (access, data) => {
		await access.can("proxy_hosts:update", data.id);
		const row = await internalProxyHost.get(access, { id: data.id });
		if (!row?.id) {
			throw new errs.ItemNotFoundError(data.id);
		}
		if (!row.enabled) {
			throw new errs.ValidationError("Host is already disabled");
		}

		const previousState = await snapshotModelRow(proxyHostModel, row.id);
		row.enabled = 0;
		await proxyHostModel.query().where("id", row.id).patch({ enabled: 0 });

		try {
			await internalNginx.removeConfigTransactional(proxyHostModel, "proxy_host", row, {
				userId: access.token.getUserId(1),
				operation: "disable",
				previousSnapshot: previousState,
			});
		} catch (err) {
			await restoreModelRow(proxyHostModel, row.id, previousState);
			throw err;
		}

		await internalAuditLog.add(access, {
			action: "disabled",
			object_type: "proxy-host",
			object_id: row.id,
			meta: _.omit(row, omissions()),
		});
		return true;
	},

	/**
	 * All Hosts
	 *
	 * @param   {Access}  access
	 * @param   {Array}   [expand]
	 * @param   {String}  [search_query]
	 * @returns {Promise}
	 */
	getAll: async (access, expand, searchQuery) => {
		const accessData = await access.can("proxy_hosts:list");

		const query = proxyHostModel
			.query()
			.where("is_deleted", 0)
			.groupBy("id")
			.allowGraph(proxyHostModel.defaultAllowGraph)
			.orderBy(castJsonIfNeed("domain_names"), "ASC");

		if (accessData.permission_visibility !== "all") {
			query.andWhere("owner_user_id", access.token.getUserId(1));
		}

		// Query is used for searching
		if (typeof searchQuery === "string" && searchQuery.length > 0) {
			query.where(function () {
				this.where(castJsonIfNeed("domain_names"), "like", `%${searchQuery}%`);
			});
		}

		if (typeof expand !== "undefined" && expand !== null) {
			query.withGraphFetched(`[${expand.join(", ")}]`);
		}

		const rows = await query.then(utils.omitRows(omissions()));
		if (typeof expand !== "undefined" && expand !== null && expand.indexOf("certificate") !== -1) {
			return internalHost.cleanAllRowsCertificateMeta(rows);
		}
		return rows;
	},

	/**
	 * Report use
	 *
	 * @param   {Number}  user_id
	 * @param   {String}  visibility
	 * @returns {Promise}
	 */
	getCount: (user_id, visibility) => {
		const query = proxyHostModel.query().count("id as count").where("is_deleted", 0);

		if (visibility !== "all") {
			query.andWhere("owner_user_id", user_id);
		}

		return query.first().then((row) => {
			return Number.parseInt(row.count, 10);
		});
	},
};

export default internalProxyHost;
