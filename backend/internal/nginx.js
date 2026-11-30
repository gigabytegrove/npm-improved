import fs from "node:fs";
import { atomicWriteIfChanged } from "../lib/npmx-stability.js";
import net from "node:net";
import { dirname } from "node:path";
import { fileURLToPath } from "node:url";
import _ from "lodash";
import {
	activateConfigRevision,
	beginConfigRevision,
	captureModelSnapshot,
	ensureBaselineRevision,
	failConfigRevision,
	readConfigIfExists,
	setRevisionCandidate,
} from "../lib/config-revision-store.js";
import errs from "../lib/error.js";
import { applyConfigTransaction, removeConfigTransaction } from "../lib/nginx-transaction.js";
import {
	builtinDefaultSiteTemplate,
	getDefaultSiteTemplateContext,
	renderDefaultSiteTemplate,
} from "../lib/default-site-template.js";
import { normalizeHostProtectionProfile } from "../lib/protection.js";
import utils from "../lib/utils.js";
import { debug, nginx as logger } from "../logger.js";
import accessListModel from "../models/access_list.js";

const __filename = fileURLToPath(import.meta.url);
const __dirname = dirname(__filename);

const internalNginx = {
	/**
	 * This will:
	 * - test the nginx config first to make sure it's OK
	 * - create / recreate the config for the host
	 * - test again
	 * - IF OK:  update the meta with online status
	 * - IF BAD: update the meta with offline status and remove the config entirely
	 * - then reload nginx
	 *
	 * @param   {Object|String}  model
	 * @param   {String}         host_type
	 * @param   {Object}         host
	 * @returns {Promise}
	 */
	configure: async (model, host_type, host, revisionContext = {}) => {
		// Do not layer a new change on top of an already-invalid Nginx
		// configuration. A pre-existing failure must be repaired first.
		await internalNginx.test();

		const configPath = internalNginx.getConfigName(host_type, host.id);
		const recordRevision = revisionContext.recordRevision !== false;
		let revision = null;

		if (recordRevision) {
			await ensureBaselineRevision({
				objectType: host_type,
				objectId: host.id,
				snapshot: revisionContext.previousSnapshot || null,
				configText: readConfigIfExists(configPath),
			});

			revision = await beginConfigRevision({
				userId: revisionContext.userId || 0,
				objectType: host_type,
				objectId: host.id,
				operation: revisionContext.operation || "update",
				snapshot: await captureModelSnapshot(model, host.id),
				meta: revisionContext.sourceRevisionId
					? { source_revision_id: revisionContext.sourceRevisionId }
					: {},
			});
		}

		try {
			await applyConfigTransaction({
				livePath: configPath,
				renderCandidate: async (candidatePath) => {
					await internalNginx.generateConfig(host_type, host, candidatePath);
					if (revision) {
						await setRevisionCandidate(revision.id, readConfigIfExists(candidatePath));
					}
				},
				validate: () => internalNginx.test(),
				reload: () => internalNginx.reload(),
				log: (message) => logger.error(message),
			});
		} catch (err) {
			if (revision) {
				await failConfigRevision(revision.id, err);
			}
			const message = err instanceof Error ? err.message : String(err);
			debug(logger, "Nginx transactional configure failed:", message);
			throw new errs.ConfigurationError(message, err);
		}

		const combined_meta = _.assign({}, host.meta, {
			nginx_online: true,
			nginx_err: null,
		});

		await model.query().where("id", host.id).patch({
			meta: combined_meta,
		});

		if (revision) {
			await activateConfigRevision(revision.id, {
				snapshot: await captureModelSnapshot(model, host.id),
				configText: readConfigIfExists(configPath),
				meta: revisionContext.sourceRevisionId
					? { source_revision_id: revisionContext.sourceRevisionId }
					: {},
			});
		}

		return combined_meta;
	},

	/**
	 * Removes a host config without losing the live file until the resulting
	 * Nginx configuration has validated and reloaded successfully.
	 *
	 * @param   {String}  host_type
	 * @param   {Object}  host
	 * @returns {Promise}
	 */
	removeConfigTransactional: async (model, host_type, host, revisionContext = {}) => {
		await internalNginx.test();
		const configPath = internalNginx.getConfigName(host_type, host.id);
		const recordRevision = revisionContext.recordRevision !== false;
		let revision = null;

		if (recordRevision) {
			await ensureBaselineRevision({
				objectType: host_type,
				objectId: host.id,
				snapshot: revisionContext.previousSnapshot || null,
				configText: readConfigIfExists(configPath),
			});

			revision = await beginConfigRevision({
				userId: revisionContext.userId || 0,
				objectType: host_type,
				objectId: host.id,
				operation: revisionContext.operation || "remove",
				snapshot: await captureModelSnapshot(model, host.id),
				meta: revisionContext.sourceRevisionId
					? { source_revision_id: revisionContext.sourceRevisionId }
					: {},
			});
		}

		try {
			const result = await removeConfigTransaction({
				livePath: configPath,
				validate: () => internalNginx.test(),
				reload: () => internalNginx.reload(),
				log: (message) => logger.error(message),
			});

			if (revision) {
				await activateConfigRevision(revision.id, {
					snapshot: await captureModelSnapshot(model, host.id),
					configText: "",
					meta: revisionContext.sourceRevisionId
						? { source_revision_id: revisionContext.sourceRevisionId }
						: {},
				});
			}

			return result;
		} catch (err) {
			if (revision) {
				await failConfigRevision(revision.id, err);
			}
			const message = err instanceof Error ? err.message : String(err);
			throw new errs.ConfigurationError(message, err);
		}
	},

	/**
	 * @returns {Promise}
	 */
	test: () => {
		debug(logger, "Testing Nginx configuration");
		return utils.execFile("/usr/sbin/nginx", ["-t", "-g", "error_log off;"]);
	},

	/**
	 * @returns {Promise}
	 */
	reload: () => {
		return internalNginx.test().then(async () => {
			logger.info("Reloading Nginx");
			const result = await utils.execFile("/usr/sbin/nginx", ["-s", "reload"]);
			try {
				fs.writeFileSync("/data/nginx/.last-reload", new Date().toISOString(), { encoding: "utf8" });
			} catch (err) {
				logger.warn(`Nginx reloaded but last-reload timestamp could not be persisted: ${err.message}`);
			}
			return result;
		});
	},

	getLastReload: () => {
		try {
			const value = fs.readFileSync("/data/nginx/.last-reload", { encoding: "utf8" }).trim();
			return value || null;
		} catch (err) {
			if (err.code !== "ENOENT") {
				debug(logger, "Could not read Nginx last-reload timestamp:", err.message);
			}
			return null;
		}
	},

	/**
	 * @param   {String}  host_type
	 * @param   {Integer} host_id
	 * @returns {String}
	 */
	getConfigName: (host_type, host_id) => {
		if (host_type === "default") {
			return "/data/nginx/default_host/site.conf";
		}
		return `/data/nginx/${internalNginx.getFileFriendlyHostType(host_type)}/${host_id}.conf`;
	},

	/**
	 * Generates custom locations
	 * @param   {Object}  host
	 * @returns {Promise}
	 */
	renderLocations: (host) => {
		return new Promise((resolve, reject) => {
			let template;

			try {
				template = fs.readFileSync(`${__dirname}/../templates/_location.conf`, { encoding: "utf8" });
			} catch (err) {
				reject(new errs.ConfigurationError(err.message));
				return;
			}

			const renderEngine = utils.getRenderEngine();
			let renderedLocations = "";

			const locationRendering = async () => {
				for (let i = 0; i < host.locations.length; i++) {
					const locationCopy = Object.assign(
						{},
						{ access_list_id: host.access_list_id },
						{ certificate_id: host.certificate_id },
						{ ssl_forced: host.ssl_forced },
						{ caching_enabled: host.caching_enabled },
						{ block_exploits: host.block_exploits },
						{ allow_websocket_upgrade: host.allow_websocket_upgrade },
						{ http2_support: host.http2_support },
						{ hsts_enabled: host.hsts_enabled },
						{ hsts_subdomains: host.hsts_subdomains },
						{ access_list: host.access_list },
						{ certificate: host.certificate },
						host.locations[i],
					);

					// A location with its own access list overrides the host's,
					// otherwise it inherits the host's access list
					let locationAccessList = null;
					if (locationCopy.access_list_id > 0 && locationCopy.access_list_id !== host.access_list?.id) {
						locationAccessList = await accessListModel
							.query()
							.where("is_deleted", 0)
							.andWhere("id", locationCopy.access_list_id)
							.withGraphFetched("[clients,items]")
							.first();
					}
					if (locationAccessList) {
						locationCopy.access_list = locationAccessList;
					} else {
						locationCopy.access_list_id = host.access_list_id;
						locationCopy.access_list = host.access_list;
					}

					if (locationCopy.forward_host.indexOf("/") > -1) {
						const splitted = locationCopy.forward_host.split("/");

						locationCopy.forward_host = splitted.shift();
						locationCopy.forward_path = `/${splitted.join("/")}`;
					}

					renderedLocations += await renderEngine.parseAndRender(template, locationCopy);
				}
			};

			locationRendering()
				.then(() => resolve(renderedLocations))
				.catch(reject);
		});
	},

	/**
	 * @param   {String}  host_type
	 * @param   {Object}  host
	 * @returns {Promise}
	 */
	generateConfig: async (host_type, host_row, filename_override = null) => {
		// Prevent modifying the original object:
		const host = JSON.parse(JSON.stringify(host_row));
		const nice_host_type = internalNginx.getFileFriendlyHostType(host_type);

		debug(logger, `Generating ${nice_host_type} Config:`, JSON.stringify(host, null, 2));

		const renderEngine = utils.getRenderEngine();

		if (nice_host_type === "default") {
			const context = await getDefaultSiteTemplateContext();
			host.meta = host.meta && typeof host.meta === "object" ? { ...host.meta } : {};

			if (host.value === "congratulations" || host.value === "html") {
				const sourceTemplate =
					host.value === "html" ? String(host.meta.html || "") : builtinDefaultSiteTemplate();
				const renderedHtml = renderDefaultSiteTemplate(sourceTemplate, context, { html: true });
				const defaultRoot = "/data/nginx/default_www";
				fs.mkdirSync(defaultRoot, { recursive: true, mode: 0o750 });
				atomicWriteIfChanged(`${defaultRoot}/index.html`, Buffer.from(renderedHtml), 0o644);
			}

			if (host.value === "redirect") {
				host.meta.redirect = renderDefaultSiteTemplate(host.meta.redirect || "", context, {
					html: false,
				});
			}
		}

		return new Promise((resolve, reject) => {
			let template = null;
			const filename = filename_override || internalNginx.getConfigName(nice_host_type, host.id);

			try {
				template = fs.readFileSync(`${__dirname}/../templates/${nice_host_type}.conf`, { encoding: "utf8" });
			} catch (err) {
				reject(new errs.ConfigurationError(err.message));
				return;
			}

			let locationsPromise;
			let origLocations;

			// Manipulate the data a bit before sending it to the template
			if (nice_host_type !== "default") {
				host.use_default_location = true;
				if (typeof host.advanced_config !== "undefined" && host.advanced_config) {
					host.use_default_location = !internalNginx.advancedConfigHasDefaultLocation(host.advanced_config);
				}
			}

			// For redirection hosts, if the scheme is not http or https, set it to $scheme
			if (
				nice_host_type === "redirection_host" &&
				["http", "https"].indexOf(host.forward_scheme.toLowerCase()) === -1
			) {
				host.forward_scheme = "$scheme";
			}

			if (nice_host_type === "proxy_host") {
				const activeUpstreams = Array.isArray(host.upstreams)
					? host.upstreams.filter((target) => target.enabled !== false)
					: [];

				host.upstream_pool_enabled = activeUpstreams.length > 1;
				host.upstream_count = activeUpstreams.length;
				host.upstream_name = `npm_improved_proxy_${host.id}`;
				host.upstream_scheme = activeUpstreams[0]?.scheme || host.forward_scheme;
				host.render_upstreams = activeUpstreams.map((target, index) => ({
					...target,
					nginx_host: net.isIPv6(target.host) ? `[${target.host}]` : target.host,
					backup: host.upstream_mode === "failover" && index > 0,
				}));
			}

			// A stream forwarding to an IPv6 literal must have the address wrapped in
			// square brackets before nginx appends ":<port>". Without the brackets nginx
			// reads the trailing ":<port>" as part of the address and rejects the upstream
			// ("invalid port in upstream"), so the stream saves but never activates (#5740).
			if (nice_host_type === "stream" && net.isIPv6(host.forwarding_host)) {
				host.forwarding_host = `[${host.forwarding_host}]`;
			}

			if (host.locations) {
				//logger.info ('host.locations = ' + JSON.stringify(host.locations, null, 2));
				origLocations = [].concat(host.locations);
				locationsPromise = internalNginx.renderLocations(host).then((renderedLocations) => {
					host.locations = renderedLocations;
				});

				// Allow someone who is using / custom location path to use it, and skip the default / location
				_.map(host.locations, (location) => {
					if (location.path === "/") {
						host.use_default_location = false;
					}
				});
			} else {
				locationsPromise = Promise.resolve();
			}

			// Set managed runtime settings for the host.
			host.ipv6 = internalNginx.ipv6Enabled();
			if (["proxy_host", "redirection_host", "dead_host"].includes(nice_host_type)) {
				host.protection_profile = normalizeHostProtectionProfile(host.meta?.protection_profile);
			}

			locationsPromise.then(() => {
				renderEngine
					.parseAndRender(template, host)
					.then((config_text) => {
						atomicWriteIfChanged(filename, Buffer.from(config_text), 0o640);
						debug(logger, "Wrote config:", filename, config_text);

						// Restore locations array
						host.locations = origLocations;

						resolve(true);
					})
					.catch((err) => {
						debug(logger, `Could not write ${filename}:`, err.message);
						reject(new errs.ConfigurationError(err.message));
					});
			}).catch((err) => {
				debug(logger, `Could not render locations for ${filename}:`, err.message);
				reject(new errs.ConfigurationError(err.message));
			});
		});
	},

	/**
	 * This generates a temporary nginx config listening on port 80 for the domain names listed
	 * in the certificate setup. It allows the letsencrypt acme challenge to be requested by letsencrypt
	 * when requesting a certificate without having a hostname set up already.
	 *
	 * @param   {Object}  certificate
	 * @returns {Promise}
	 */
	generateLetsEncryptRequestConfig: (certificate) => {
		debug(logger, "Generating LetsEncrypt Request Config:", certificate);
		const renderEngine = utils.getRenderEngine();

		return new Promise((resolve, reject) => {
			let template = null;
			const filename = `/data/nginx/temp/letsencrypt_${certificate.id}.conf`;

			try {
				template = fs.readFileSync(`${__dirname}/../templates/letsencrypt-request.conf`, { encoding: "utf8" });
			} catch (err) {
				reject(new errs.ConfigurationError(err.message));
				return;
			}

			certificate.ipv6 = internalNginx.ipv6Enabled();

			renderEngine
				.parseAndRender(template, certificate)
				.then((config_text) => {
					fs.writeFileSync(filename, config_text, { encoding: "utf8" });
					debug(logger, "Wrote config:", filename, config_text);
					resolve(true);
				})
				.catch((err) => {
					debug(logger, `Could not write ${filename}:`, err.message);
					reject(new errs.ConfigurationError(err.message));
				});
		});
	},

	/**
	 * A simple wrapper around unlinkSync that writes to the logger
	 *
	 * @param   {String}  filename
	 */
	deleteFile: (filename) => {
		if (!fs.existsSync(filename)) {
			return;
		}
		try {
			debug(logger, `Deleting file: ${filename}`);
			fs.unlinkSync(filename);
		} catch (err) {
			debug(logger, "Could not delete file:", JSON.stringify(err, null, 2));
		}
	},

	/**
	 *
	 * @param   {String} host_type
	 * @returns String
	 */
	getFileFriendlyHostType: (host_type) => {
		return host_type.replace(/-/g, "_");
	},

	/**
	 * This removes the temporary nginx config file generated by `generateLetsEncryptRequestConfig`
	 *
	 * @param   {Object}  certificate
	 * @returns {Promise}
	 */
	deleteLetsEncryptRequestConfig: (certificate) => {
		const config_file = `/data/nginx/temp/letsencrypt_${certificate.id}.conf`;
		return new Promise((resolve /*, reject*/) => {
			internalNginx.deleteFile(config_file);
			resolve();
		});
	},

	/**
	 * @param   {String}  host_type
	 * @param   {Object}  [host]
	 * @param   {Boolean} [delete_err_file]
	 * @returns {Promise}
	 */
	deleteConfig: (host_type, host, delete_err_file) => {
		const config_file = internalNginx.getConfigName(
			internalNginx.getFileFriendlyHostType(host_type),
			typeof host === "undefined" ? 0 : host.id,
		);
		const config_file_err = `${config_file}.err`;

		return new Promise((resolve /*, reject*/) => {
			internalNginx.deleteFile(config_file);
			if (delete_err_file) {
				internalNginx.deleteFile(config_file_err);
			}
			resolve();
		});
	},

	/**
	 * @param   {String}  host_type
	 * @param   {Object}  [host]
	 * @returns {Promise}
	 */
	renameConfigAsError: (host_type, host) => {
		const config_file = internalNginx.getConfigName(
			internalNginx.getFileFriendlyHostType(host_type),
			typeof host === "undefined" ? 0 : host.id,
		);
		const config_file_err = `${config_file}.err`;

		return new Promise((resolve /*, reject*/) => {
			fs.unlink(config_file_err, () => {
				// ignore result, a previous .err file may not exist
				fs.rename(config_file, config_file_err, () => {
					// also ignore result, as this is a debugging informative file anyway
					resolve();
				});
			});
		});
	},

	/**
	 * @param   {String}  hostType
	 * @param   {Array}   hosts
	 * @returns {Promise}
	 */
	bulkGenerateConfigs: (hostType, hosts) => {
		const promises = [];
		hosts.map((host) => {
			promises.push(internalNginx.generateConfig(hostType, host));
			return true;
		});

		return Promise.all(promises);
	},

	/**
	 * @param   {String}  host_type
	 * @param   {Array}   hosts
	 * @returns {Promise}
	 */
	bulkDeleteConfigs: (host_type, hosts) => {
		const promises = [];
		hosts.map((host) => {
			promises.push(internalNginx.deleteConfig(host_type, host, true));
			return true;
		});

		return Promise.all(promises);
	},

	/**
	 * @param   {string}  config
	 * @returns {boolean}
	 */
	advancedConfigHasDefaultLocation: (cfg) => !!cfg.match(/^(?:.*;)?\s*?location\s*?\/\s*?{/im),

	/**
	 * @returns {boolean}
	 */
	ipv6Enabled: () => {
		if (typeof process.env.DISABLE_IPV6 !== "undefined") {
			const disabled = process.env.DISABLE_IPV6.toLowerCase();
			return !(disabled === "on" || disabled === "true" || disabled === "1" || disabled === "yes");
		}

		return true;
	},
};

export default internalNginx;
