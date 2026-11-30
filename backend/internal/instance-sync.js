import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import { latestPeerCheckin, latestSuccessfulPeerSync } from "../lib/npmx-sync-status.js";
import { editEnrolledNpmxPeer, mergeNpmxPeerHeartbeat } from "../lib/npmx-peer-state.js";
import { canInitiateSecondaryReconnect, createNpmxReconnectCode, parseNpmxReconnectCode, reconnectPayloadSignature, verifyReconnectPayload } from "../lib/npmx-reconnect.js";
import { connectionCodeType, createLegacyPrepareProof, verifyLegacyPrepareProof, createLegacyPrepareResponseProof, verifyLegacyPrepareResponseProof, createLegacyReconnectAckProof, verifyLegacyReconnectAckProof } from "../lib/npmx-legacy-bridge.js";
import path from "node:path";
import { getDatabaseRuntime, isMysql } from "../lib/config.js";
import {
	NPMX_AUTH_WINDOW_SECONDS,
	NPMX_PAIRING_TTL_SECONDS,
	NPMX_PROTOCOL,
	NPMX_VERSION,
	createNpmxHeaders,
	createNpmxPairingCode,
	createNpmxPairingProof,
	createNpmxPairingResponseProof,
	decryptNpmxPairingSecret,
	deriveNpmxPairingKey,
	encryptNpmxPairingSecret,
	generateNpmxEphemeralKeyPair,
	generateNpmxNonce,
	generateNpmxSecret,
	generateNpmxTokenId,
	hashNpmxSecret,
	parseNpmxPairingCode,
	verifyNpmxPairingProof,
	verifyNpmxPairingResponseProof,
	verifyNpmxRequestSignature,
} from "../lib/npmx.js";
import errs from "../lib/error.js";
import { validAcmeToken, readLocalAcmeToken } from "../lib/acme-challenge.js";
import { selectAcmePreflightPeers } from "../lib/npmx-acme-peer-policy.js";
import { acknowledgeAcmeGate, createAcmeGate, listAcmeGates } from "../lib/npmx-acme-gates.js";
import proxyHostModel from "../models/proxy_host.js";
import internalNginx from "./nginx.js";
import settingModel from "../models/setting.js";
import pjson from "../package.json" with { type: "json" };
import { global as logger } from "../logger.js";
import internalDisasterRecovery from "./disaster-recovery.js";
import db from "../db.js";
import { describeNpmxWrite, recordFingerprint } from "../lib/npmx-write-policy.js";
import {
	applyAuthorizedWrite,
	applyForwardedResponse,
	checkWriteBaseline,
	lockConfigurationWrite,
	validateLocalActor,
	validateMutationPayload,
} from "./npmx-mutation.js";

const SECRET_FILE = "/data/cluster-secret";
const PAIRING_FILE = "/data/npmx-pairing.json";
const RECONNECT_FILE = "/data/npmx-secondary-reconnect.json";
const SETTING_ID = "instance-sync";
const MIN_SECRET_LENGTH = 24;
const MIN_INTERVAL_SECONDS = 15;
const MAX_INTERVAL_SECONDS = 3600;
const REQUEST_TIMEOUT_MS = 15_000;
const SNAPSHOT_TIMEOUT_MS = 180_000;

let schedulerTimer = null;
let syncRunning = false;
let acmePollTimer = null;
let acmePollRunning = false;
let acmePollEpoch = 0;
let lastIndependentHeartbeat = 0;
const HEARTBEAT_INTERVAL_MS = 20_000;
const acknowledgedGates = new Set();
const seenNpmxNonces = new Map();

const currentVersion = () => (process.env.NPM_BUILD_VERSION || pjson.version || "0.0.0").trim();

const sharedDatabaseMode = () => {
	const runtime = getDatabaseRuntime();
	return isMysql() && Boolean(runtime.shared);
};

const normalizeUrl = (value, label, required = false) => {
	const raw = String(value || "").trim();
	if (!raw) {
		if (required) throw new errs.ValidationError(`${label} is required`);
		return "";
	}
	let parsed;
	try {
		parsed = new URL(raw);
	} catch {
		throw new errs.ValidationError(`${label} must be a valid http or https URL`);
	}
	if (!["http:", "https:"].includes(parsed.protocol)) {
		throw new errs.ValidationError(`${label} must use http or https`);
	}
	parsed.hash = "";
	parsed.search = "";
	return parsed.toString().replace(/\/$/, "");
};

const readSecret = () => {
	try {
		const value = fs.readFileSync(SECRET_FILE, "utf8").trim();
		return value.length >= MIN_SECRET_LENGTH ? value : "";
	} catch {
		return "";
	}
};

const writeSecret = (value) => {
	const secret = String(value || "").trim();
	if (secret.length < MIN_SECRET_LENGTH) {
		throw new errs.ValidationError(`Cluster secret must be at least ${MIN_SECRET_LENGTH} characters`);
	}
	fs.mkdirSync(path.dirname(SECRET_FILE), { recursive: true, mode: 0o750 });
	const temp = `${SECRET_FILE}.${process.pid}.tmp`;
	fs.writeFileSync(temp, secret, { encoding: "utf8", mode: 0o600 });
	fs.chmodSync(temp, 0o600);
	fs.renameSync(temp, SECRET_FILE);
};

const ensureSecret = () => {
	const existing = readSecret();
	if (existing) return existing;
	const secret = generateNpmxSecret();
	writeSecret(secret);
	return secret;
};

const readPairingState = () => {
	try {
		const parsed = JSON.parse(fs.readFileSync(PAIRING_FILE, "utf8"));
		return parsed && typeof parsed === "object" ? parsed : {};
	} catch {
		return {};
	}
};

const writePairingState = (value) => {
	const temp = `${PAIRING_FILE}.${process.pid}.tmp`;
	fs.mkdirSync(path.dirname(PAIRING_FILE), { recursive: true, mode: 0o750 });
	fs.writeFileSync(temp, `${JSON.stringify(value, null, 2)}\n`, { mode: 0o600 });
	fs.chmodSync(temp, 0o600);
	fs.renameSync(temp, PAIRING_FILE);
};

const readReconnectState = () => {
	try {
		const parsed = JSON.parse(fs.readFileSync(RECONNECT_FILE, "utf8"));
		return parsed && typeof parsed === "object" ? parsed : {};
	} catch { return {}; }
};

const writeReconnectState = (value) => {
	const temp = RECONNECT_FILE + "." + process.pid + ".tmp";
	fs.mkdirSync(path.dirname(RECONNECT_FILE), { recursive: true, mode: 0o750 });
	fs.writeFileSync(temp, JSON.stringify(value) + "\n", { encoding: "utf8", mode: 0o600 });
	fs.chmodSync(temp, 0o600);
	fs.renameSync(temp, RECONNECT_FILE);
};

const timestampIsCurrent = (value, windowSeconds = NPMX_AUTH_WINDOW_SECONDS) => {
	const parsed = Date.parse(String(value || ""));
	return Number.isFinite(parsed) && Math.abs(Date.now() - parsed) <= windowSeconds * 1000;
};

const pruneNpmxNonces = () => {
	const cutoff = Date.now() - NPMX_AUTH_WINDOW_SECONDS * 1000;
	for (const [nonce, seenAt] of seenNpmxNonces.entries()) {
		if (seenAt < cutoff) seenNpmxNonces.delete(nonce);
	}
};

const npmxCapabilities = () => ({
	protocol: NPMX_PROTOCOL,
	protocol_version: NPMX_VERSION,
	snapshot_format: "cluster-envelope-v1",
	capabilities: [
		"capability-negotiation",
		"configuration",
		"certificates",
		"custom-nginx",
		"default-site-templates",
		"filesystem-assets",
		"heartbeat",
		"node-local-template-rendering",
		"primary-write-arbitration",
		"acme-http01-relay",
		"acme-host-readiness-v1",
	],
});

const safeEqual = (left, right) => {
	if (!left || !right) return false;
	const leftHash = crypto.createHash("sha256").update(left).digest();
	const rightHash = crypto.createHash("sha256").update(right).digest();
	return crypto.timingSafeEqual(leftHash, rightHash);
};

const getRow = async () => {
	let row = await settingModel.query().findById(SETTING_ID);
	if (!row) {
		// An existing cluster secret proves that this volume previously held
		// paired NPMX state. Do not silently reinitialize a lost secondary as
		// an independent primary; preserve evidence for identity recovery.
		if (readSecret()) {
			throw new errs.ValidationError(
				"NPMX identity record is missing although a cluster secret exists. " +
				"Refusing to reset this node to Primary. Restore the prior instance-sync record from the retained backup or updater checkpoint.",
			);
		}
		row = await settingModel.query().insertAndFetch({
			id: SETTING_ID,
			name: "Instance Synchronization",
			description: "Primary-secondary NPMi configuration synchronization",
			value: "disabled",
			meta: {
				node_id: crypto.randomUUID(),
				node_name: os.hostname(),
				role: "primary",
				public_url: "",
				primary_url: "",
				interval_seconds: 30,
				last_sync: null,
				last_attempt: null,
				last_error: null,
				recovery_pending: false,
				primary_status: null,
				peers: [],
			},
		});
	}

	const meta = row.meta && typeof row.meta === "object" ? { ...row.meta } : {};
	let changed = false;
	const defaults = {
		node_id: crypto.randomUUID(),
		node_name: os.hostname(),
		role: "primary",
		public_url: "",
		primary_url: "",
		interval_seconds: 30,
		last_sync: null,
		last_attempt: null,
		last_error: null,
		primary_status: null,
		peers: [],
	};
	for (const [key, value] of Object.entries(defaults)) {
		if (typeof meta[key] === "undefined") {
			meta[key] = value;
			changed = true;
		}
	}
	if (!Array.isArray(meta.peers)) {
		meta.peers = [];
		changed = true;
	}
	// A secondary receives the primary's user table on first pairing/sync.
	// Tokens issued before this boundary could refer to a different user ID.
	// Record the boundary once, never on each normal snapshot refresh.
	if (row.value === "enabled" && meta.role === "secondary" && !meta.write_session_floor) {
		meta.write_session_floor = Math.ceil(Date.now() / 1000);
		changed = true;
	}
	if (changed) {
		await settingModel.query().findById(SETTING_ID).patch({ meta });
		row.meta = meta;
	}
	return row;
};

const updateMeta = async (patch) => {
	const row = await getRow();
	const meta = { ...(row.meta || {}), ...patch };
	await settingModel.query().findById(SETTING_ID).patch({ meta });
	return { ...row, meta };
};

const sanitizedStatus = async () => {
	const row = await getRow();
	const meta = row.meta || {};
	const sharedDatabase = sharedDatabaseMode();
	const peers = Array.isArray(meta.peers) ? meta.peers : [];
	const primary = meta.role === "primary";
	return {
		enabled: sharedDatabase ? false : row.value === "enabled",
		blockedBySharedDatabase: sharedDatabase,
		nodeId: meta.node_id,
		nodeName: meta.node_name,
		role: meta.role,
		publicUrl: meta.public_url || "",
		primaryUrl: meta.primary_url || "",
		intervalSeconds: meta.interval_seconds || 30,
		secretConfigured: Boolean(readSecret()),
		// A primary never pulls. Its successful sync timestamp is reported by
		// secondaries after the snapshot has been applied, NOT on pairing.
		lastSync: primary ? latestSuccessfulPeerSync(peers) : (meta.last_sync || null),
		lastAttempt: primary ? null : (meta.last_attempt || null),
		lastPeerCheckin: primary ? latestPeerCheckin(peers) : null,
		lastError: meta.last_error || null,
		recoveryPending: Boolean(meta.recovery_pending),
		lastHeartbeatError: meta.last_heartbeat_error || null,
		primaryStatus: meta.primary_status || null,
		peers,
		version: currentVersion(),
		buildCommit: process.env.NPM_BUILD_COMMIT || null,
		buildDate: process.env.NPM_BUILD_DATE || null,
		npmx: {
			...npmxCapabilities(),
			paired: Boolean(readSecret()),
		},
	};
};

const npmxRequest = async (baseUrl, secret, nodeId, endpoint, options = {}) => {
	const method = options.method || "GET";
	const body = options.body ?? null;
	const signaturePath = `/cluster/npmx${endpoint}`;
	const headers = {
		...createNpmxHeaders({
			secret,
			nodeId,
			method,
			path: signaturePath,
			body,
		}),
		"User-Agent": `NPMX/${NPMX_VERSION} NPM-Improved/${currentVersion()}`,
		...(body !== null ? { "Content-Type": "application/json" } : {}),
	};
	return fetchWithTimeout(
		`${baseUrl}/api/cluster/npmx${endpoint}`,
		{
			method,
			headers,
			...(body !== null ? { body: JSON.stringify(body) } : {}),
		},
		options.timeout || REQUEST_TIMEOUT_MS,
	);
};

const fetchWithTimeout = async (url, options = {}, timeout = REQUEST_TIMEOUT_MS) => {
	const controller = new AbortController();
	const timer = setTimeout(() => controller.abort(), timeout);
	try {
		return await fetch(url, { ...options, signal: controller.signal });
	} finally {
		clearTimeout(timer);
	}
};

// Probe the actual Nginx port-80 listener with the correct Host header.
// A direct Express 200 is insufficient to prove the public vhost works.
const probeLocalAcmeDomains = async (domains, token, expected) => {
	for (const domain of domains) {
		const controller = new AbortController();
		const timer = setTimeout(() => controller.abort(), 7000);
		try {
			const response = await fetch("http://127.0.0.1/.well-known/acme-challenge/" + token, {
				headers: { Host: domain },
				signal: controller.signal,
				redirect: "manual",
			});
			const body = await response.text();
			if (response.status !== 200 || body !== expected) {
				throw new Error("NPMX host " + domain + " local HTTP-01 ingress returned HTTP " +
					response.status + " or an incorrect challenge response");
			}
		} finally {
			clearTimeout(timer);
		}
	}
};

// HTTP-01 tokens are opaque, short-lived Certbot artifacts. Never use a
// request-supplied filesystem path; only these bounded token characters are allowed.
const internalInstanceSync = {
	getStatus: sanitizedStatus,

	// Public ingress reaches this handler through the local Nginx ACME location.
	// Secondary nodes relay only missing tokens to their paired primary using
	// the existing HMAC-signature, nonce and replay-protection machinery.
	resolveAcmeChallenge: async (token) => {
		if (!validAcmeToken(token)) return { status: 404 };
		const local = readLocalAcmeToken(token);
		if (local !== null) return { status: 200, value: local };
		const node = await sanitizedStatus();
		if (!node.enabled) return { status: 404 };
		if (!node.secretConfigured || (node.role === "secondary" && !node.primaryUrl)) {
			logger.warn("NPMX ACME relay misconfigured: cluster secret or primary URL missing");
			return { status: 503 };
		}

		// HTTP-01 can arrive at any public node, but Certbot creates its
		// short-lived token only on the node performing issuance. The primary
		// must also be able to retrieve per-node certificates from secondaries.
		const candidates = node.role === "secondary"
			? [{ node_id: "primary", public_url: node.primaryUrl }]
			: (Array.isArray(node.peers) ? node.peers : [])
				.filter((peer) => peer.role === "secondary" && peer.node_id !== node.nodeId &&
					peer.protocol === NPMX_PROTOCOL && peer.protocol_version === NPMX_VERSION &&
					peer.version === currentVersion() && peer.public_url)
				.slice(0, 8);
		if (!candidates.length) return { status: 404 };

		const secret = readSecret();
		const responses = await Promise.all(candidates.map(async (peer) => {
			try {
				const response = await npmxRequest(
					normalizeUrl(peer.public_url, "NPMX peer URL", true),
					secret,
					node.nodeId,
					`/acme/${token}`,
					{ timeout: 3500 },
				);
				if (response.status === 404) return { status: 404 };
				if (!response.ok) {
					logger.warn(`NPMX ACME lookup from ${peer.node_id} returned HTTP ${response.status}`);
					return { status: 503 };
				}
				const contentLength = Number(response.headers.get("content-length") || 0);
				if (contentLength > 4096) return { status: 502 };
				const value = await response.text();
				if (!value || Buffer.byteLength(value) > 4096) return { status: 502 };
				return { status: 200, value };
			} catch (err) {
				logger.warn(`NPMX ACME lookup from ${peer.node_id} failed: ${err instanceof Error ? err.message : String(err)}`);
				return { status: 503 };
			}
		}));
		const found = responses.find((response) => response.status === 200);
		if (found) return found;
		return responses.some((response) => response.status !== 404) ? { status: 503 } : { status: 404 };
	},

	// Signed peer queries must only read local files, never forward recursively.
	getAuthenticatedAcmeChallenge: async (token) => {
		if (!validAcmeToken(token)) return { status: 404 };
		const node = await sanitizedStatus();
		if (!node.enabled || !node.secretConfigured) return { status: 403 };
		const value = readLocalAcmeToken(token);
		return value === null ? { status: 404 } : { status: 200, value };
	},


	// Stage the HTTP host on the primary and wait for each paired secondary
	// to pull the matching snapshot and acknowledge local Nginx readiness.
	awaitHostReadiness: async (hostId, domains, { phase = "host", certificateId = null } = {}) => {
		const status = await sanitizedStatus();
		if (!status.enabled || status.role !== "primary") return { checked: 0 };
		const peers = status.peers.filter((peer) => peer.role === "secondary" && peer.node_id !== status.nodeId);
		if (!peers.length) return { checked: 0 };
		if (!status.secretConfigured) throw new errs.ValidationError("NPMX ACME coordination requires pairing credentials");
		const now = Date.now();
		const stale = peers.filter((peer) =>
			!Number.isFinite(Date.parse(peer.last_seen || "")) ||
			now - Date.parse(peer.last_seen) > 90_000 ||
			Date.parse(peer.last_seen) > now + 30_000);
		if (stale.length) {
			throw new errs.ValidationError("NPMX ACME coordination requires recent authenticated heartbeats; " +
				"secondary peers have not checked in: " + stale.map((peer) =>
					peer.node_id + " (last " + (peer.last_seen || "never") +
					", cached version " + (peer.version || "unknown") + ")").join("; ") +
				". Verify the secondary's NPMX connection and heartbeat errors.");
		}
		const incompatible = peers.filter((peer) =>
			peer.version !== currentVersion() || peer.protocol !== NPMX_PROTOCOL ||
			peer.protocol_version !== NPMX_VERSION);
		if (incompatible.length) {
			throw new errs.ValidationError("NPMX ACME coordination requires matching versions on peers (local " +
				currentVersion() + " / protocol " + NPMX_PROTOCOL + "/" + NPMX_VERSION + "): " +
				incompatible.map((peer) =>
					peer.node_id + " (reported " + (peer.version || "unknown") +
					", protocol " + (peer.protocol || "unknown") + "/" +
					(peer.protocol_version ?? "unknown") +
					", last heartbeat " + (peer.last_seen || "never") + ")").join("; "));
		}
		const token = phase === "host" ? crypto.randomBytes(24).toString("base64url") : "";
		const value = phase === "host" ? crypto.randomBytes(32).toString("base64url") : "";
		const directory = "/data/letsencrypt-acme-challenge/.well-known/acme-challenge";
		const file = token ? path.join(directory, token) : null;
		if (file) {
			fs.mkdirSync(directory, { recursive: true });
			fs.writeFileSync(file, value, { flag: "wx", mode: 0o600 });
		}
		const gate = createAcmeGate({
			hostId, domains, peerIds: peers.map((peer) => peer.node_id),
			phase, certificateId, token, value,
		});
		try {
			if (token) await probeLocalAcmeDomains(domains, token, value);
			await gate.wait();
			return { checked: peers.length };
		} catch (err) {
			throw new errs.ValidationError(err instanceof Error ? err.message : String(err));
		} finally {
			gate.close();
			if (file) fs.rmSync(file, { force: true });
		}
	},

	acknowledgeHostReadiness: async (req) => {
		const status = await sanitizedStatus();
		if (!status.enabled || status.role !== "primary" ||
			!status.peers.some((peer) => peer.node_id === req.npmxNodeId && peer.role === "secondary")) {
			return { ok: false };
		}
		return { ok: acknowledgeAcmeGate({
			gateId: req.body.gate_id,
			nodeId: req.npmxNodeId,
			hostId: req.body.host_id,
			domains: req.body.domain_names,
			phase: req.body.phase,
		}) };
	},

	// Lightweight, authenticated heartbeat independently of full snapshots.
	// Keep sync timestamps unchanged: a heartbeat never proves a snapshot
	// or Nginx reload completed.
	heartbeatNow: async (knownStatus = null, knownPrimaryUrl = null) => {
		const status = knownStatus || await sanitizedStatus();
		if (!status.enabled || status.role !== "secondary" || !status.secretConfigured || !status.primaryUrl) return false;
		const now = Date.now();
		if (now - lastIndependentHeartbeat < HEARTBEAT_INTERVAL_MS) return false;
		// Retry failed heartbeats next interval; keep this bounded and separate
		// from the potentially expensive full snapshot process.
		lastIndependentHeartbeat = now;
		const primaryUrl = knownPrimaryUrl || normalizeUrl(status.primaryUrl, "Primary node URL", true);
		const body = {
			node_id: status.nodeId, node_name: status.nodeName,
			public_url: status.publicUrl, role: "secondary",
			version: currentVersion(), build_commit: status.buildCommit,
			last_sync: status.lastSync,
			protocol: NPMX_PROTOCOL, protocol_version: NPMX_VERSION,
		};
		try {
			const reply = await npmxRequest(primaryUrl, readSecret(), status.nodeId,
				"/heartbeat", { method: "POST", body, timeout: 5000 });
			if (!reply.ok) throw new Error("HTTP " + reply.status);
			await updateMeta({ last_heartbeat_error: null });
			return true;
		} catch (err) {
			const message = err instanceof Error ? err.message : String(err);
			logger.warn("NPMX independent heartbeat failed: " + message);
			await updateMeta({ last_heartbeat_error: message }).catch(() => undefined);
			return false;
		}
	},

	// Pull-only nodes discover pending gates through the signed primary status
	// endpoint. They never require an inbound management URL.
	pollAcmeGates: async () => {
		if (acmePollRunning) return;
		acmePollRunning = true;
		try {
			const status = await sanitizedStatus();
			if (!status.enabled || status.role !== "secondary" || !status.secretConfigured || !status.primaryUrl) return;
			const primaryUrl = normalizeUrl(status.primaryUrl, "Primary node URL", true);
			const response = await npmxRequest(primaryUrl, readSecret(), status.nodeId, "/status", { timeout: 3500 });
			if (!response.ok) {
				throw new Error("Primary NPMX polling status returned HTTP " + response.status);
			}
			const remote = await response.json();
			// Heartbeats must not depend on successful snapshot application.
			// Report the running version even when the snapshot has failed.
			// Do not trust the local cache as proof that a peer is ready.
			if (!remote.enabled || remote.role !== "primary") return;
			await internalInstanceSync.heartbeatNow(status, primaryUrl);
			if (remote.version !== currentVersion() ||
				!remote.capabilities?.includes("acme-host-readiness-v1")) return;
			const gates = Array.isArray(remote.acme_gates) ? remote.acme_gates.slice(0, 8) : [];
			const ids = new Set(gates.map((gate) => gate.id));
			for (const id of acknowledgedGates) {
				if (!ids.has(id)) acknowledgedGates.delete(id);
			}
			for (const gate of gates) {
				if (acknowledgedGates.has(gate.id)) continue;
				if (!Number.isInteger(gate.host_id) || gate.host_id < 1 ||
					!Array.isArray(gate.domain_names) || !gate.domain_names.length ||
					!["host", "certificate"].includes(gate.phase)) continue;
				// Snapshot application and Nginx reload must finish before ack.
				if (syncRunning) return;
				await internalInstanceSync.syncNow();
				const host = await proxyHostModel.query().findById(gate.host_id);
				if (!host?.enabled ||
					!gate.domain_names.every((domain) => host.domain_names.includes(domain)) ||
					!fs.existsSync(internalNginx.getConfigName("proxy_host", gate.host_id))) {
					throw new Error("NPMX ACME host " + gate.host_id + " is not active on this node");
				}
				await internalNginx.test();
				if (gate.phase === "host") {
					if (!validAcmeToken(gate.token) || !gate.value || Buffer.byteLength(gate.value) > 4096) {
						throw new Error("Invalid NPMX ACME readiness challenge");
					}
					await probeLocalAcmeDomains(gate.domain_names, gate.token, gate.value);
				} else {
					if (!Number.isInteger(gate.certificate_id) ||
						host.certificate_id !== gate.certificate_id ||
						!fs.existsSync("/etc/letsencrypt/live/npm-" + gate.certificate_id + "/fullchain.pem")) {
						throw new Error("NPMX certificate " + gate.certificate_id + " was not installed on secondary");
					}
				}
				const ack = await npmxRequest(primaryUrl, readSecret(), status.nodeId, "/acme-ready", {
					method: "POST",
					body: {
						gate_id: gate.id,
						host_id: gate.host_id,
						domain_names: gate.domain_names,
						phase: gate.phase,
					},
					timeout: 5000,
				});
				if (!ack.ok || !(await ack.json()).ok) {
					throw new Error("Primary rejected NPMX ACME readiness acknowledgement");
				}
				acknowledgedGates.add(gate.id);
			}
		} catch (err) {
			logger.warn("NPMX ACME readiness poll failed: " +
				(err instanceof Error ? err.message : String(err)));
		} finally {
			acmePollRunning = false;
		}
	},

	// Called before Certbot contacts the CA. The temporary token is written
	// locally and fetched via each remote node's authenticated NPMX endpoint,
	// which invokes the same missing-token resolution as its public ingress.
	// This catches broken pairing, stale releases and incorrect peer URLs
	// without spending a Let's Encrypt failed-authorization attempt.
	verifyAcmeRelays: async () => {
		const node = await sanitizedStatus();
		if (!node.enabled) return { checked: 0 };
		if (!node.secretConfigured) {
			throw new errs.ValidationError("NPMX ACME preflight: cluster secret is not configured");
		}
		const { peers, skipped } = selectAcmePreflightPeers(node);
		// Pull-only peers have no inbound management URL. The missing URL
		// does not prevent their authenticated secondary-to-primary ACME
		// lookup, so only configured reverse links can be probed here.
		// Do not conceal that these reverse links were not verified.
		if (skipped.length) {
			logger.warn(`NPMX ACME preflight: skipped reverse connectivity for ${skipped.length} pull-only secondary peer(s) without a public URL: ${skipped.join(", ")}`);
		}
		if (!peers.length) return { checked: 0, skipped: skipped.length };
		const token = crypto.randomBytes(24).toString("base64url");
		const expected = crypto.randomBytes(32).toString("base64url");
		const directory = "/data/letsencrypt-acme-challenge/.well-known/acme-challenge";
		const file = path.join(directory, token);
		fs.mkdirSync(directory, { recursive: true });
		fs.writeFileSync(file, expected, { flag: "wx", mode: 0o600 });
		try {
			const results = await Promise.all(peers.map(async (peer) => {
				if (!peer.public_url) return `${peer.node_id}: missing NPMX public URL`;
				if (node.role === "primary" &&
					(peer.version !== currentVersion() || peer.protocol !== NPMX_PROTOCOL ||
					peer.protocol_version !== NPMX_VERSION)) {
					return `${peer.node_id}: NPMX versions/capabilities differ`;
				}
				try {
					const response = await npmxRequest(
						normalizeUrl(peer.public_url, "NPMX peer URL", true),
						readSecret(), node.nodeId, `/acme-verify/${token}`,
						{ timeout: 6000 },
					);
					if (!response.ok) return `${peer.node_id}: HTTP ${response.status}`;
					const body = await response.text();
					return body === expected ? null : `${peer.node_id}: wrong challenge response`;
				} catch (err) {
					return `${peer.node_id}: ${err instanceof Error ? err.message : String(err)}`;
				}
			}));
			const failures = results.filter(Boolean);
			if (failures.length) {
				throw new errs.ValidationError(
					`NPMX ACME preflight failed before contacting Let's Encrypt: ${failures.join("; ")}`,
				);
			}
			return { checked: peers.length, skipped: skipped.length };
		} finally {
			fs.rmSync(file, { force: true });
		}
	},

	// Authenticated probes call the public responder's same resolver. The
	// underlying signed /acme/:token endpoint remains strictly local-only.
	verifyAuthenticatedAcmeRelay: async (token) => {
		if (!validAcmeToken(token)) return { status: 404 };
		const node = await sanitizedStatus();
		if (!node.enabled || !node.secretConfigured) return { status: 503 };
		return internalInstanceSync.resolveAcmeChallenge(token);
	},

	updateSettings: async (data) => {
		if (sharedDatabaseMode() && data.enabled !== false) {
			throw new errs.ValidationError(
				"Instance Synchronization is not used when multiple NPM Improved nodes share the same MySQL database. Shared Database mode already keeps database state common between nodes.",
			);
		}
		const row = await getRow();
		const current = row.meta || {};
		const enabled = typeof data.enabled === "boolean" ? data.enabled : row.value === "enabled";
		const role = String(data.role || current.role || "primary");
		if (!["primary", "secondary"].includes(role)) {
			throw new errs.ValidationError("Instance sync role must be primary or secondary");
		}

		const intervalSeconds = Number.parseInt(data.intervalSeconds ?? current.interval_seconds ?? 30, 10);
		if (
			!Number.isInteger(intervalSeconds) ||
			intervalSeconds < MIN_INTERVAL_SECONDS ||
			intervalSeconds > MAX_INTERVAL_SECONDS
		) {
			throw new errs.ValidationError(
				`Sync interval must be between ${MIN_INTERVAL_SECONDS} and ${MAX_INTERVAL_SECONDS} seconds`,
			);
		}

		const nodeName = String(data.nodeName ?? current.node_name ?? os.hostname()).trim();
		if (!nodeName || nodeName.length > 100) {
			throw new errs.ValidationError("Node name must be between 1 and 100 characters");
		}

		const publicUrl = normalizeUrl(data.publicUrl ?? current.public_url, "Public URL", false);
		const primaryUrl = role === "secondary"
			? normalizeUrl(data.primaryUrl ?? current.primary_url, "Primary node URL", enabled)
			: "";

		if (typeof data.sharedSecret === "string" && data.sharedSecret.trim()) {
			// Legacy/manual configuration remains accepted for backwards compatibility,
			// but the UI uses NPMX one-time pairing and never asks users to create a secret.
			writeSecret(data.sharedSecret);
		}
		if (enabled && role === "primary") {
			ensureSecret();
		}
		if (enabled && role === "secondary" && !readSecret()) {
			throw new errs.ValidationError(
				"Pair this secondary with the primary using an NPMX pairing code before enabling synchronization",
			);
		}

		if (enabled && role === "secondary" && current.recovery_pending && data.approveRecoverySync !== true) {
			throw new errs.ValidationError("NPMX pairing recovery is pending. Explicitly approve the initial snapshot before enabling synchronization; existing secondary configuration would be replaced.");
		}
		const meta = {
			...current,
			recovery_pending: enabled && role === "secondary" ? false : Boolean(current.recovery_pending),
			node_id: current.node_id || crypto.randomUUID(),
			node_name: nodeName,
			role,
			public_url: publicUrl,
			primary_url: primaryUrl,
			interval_seconds: intervalSeconds,
			last_error: null,
		};
		if (role === "primary") {
			meta.primary_status = null;
		}

		await settingModel.query().findById(SETTING_ID).patch({
			value: enabled ? "enabled" : "disabled",
			meta,
		});
		internalInstanceSync.reschedule(1000);
		internalInstanceSync.startAcmePolling();
		return sanitizedStatus();
	},

	promote: async () => {
		if (sharedDatabaseMode()) {
			throw new errs.ValidationError("Shared MySQL nodes do not use primary/secondary database promotion");
		}
		const row = await getRow();
		const meta = {
			...(row.meta || {}),
			role: "primary",
			primary_url: "",
			primary_status: null,
			last_error: null,
		};
		await settingModel.query().findById(SETTING_ID).patch({ value: "enabled", meta });
		internalInstanceSync.reschedule(1000);
		internalInstanceSync.startAcmePolling();
		return sanitizedStatus();
	},

	requirePeerAuth: async (req, _res, next) => {
		try {
			const configured = readSecret();
			const supplied = String(req.get("X-NPMi-Cluster-Secret") || "");
			if (!configured || !safeEqual(configured, supplied)) {
				throw new errs.TokenRevokedError("Invalid cluster credentials");
			}
			next();
		} catch (err) {
			next(err);
		}
	},

	getPeerStatus: async () => {
		const status = await sanitizedStatus();
		return {
			product: "NPM Improved",
			enabled: status.enabled,
			node_id: status.nodeId,
			node_name: status.nodeName,
			role: status.role,
			public_url: status.publicUrl,
			version: status.version,
			build_commit: status.buildCommit,
			build_date: status.buildDate,
			last_sync: status.lastSync,
			npmx: npmxCapabilities(),
		};
	},

	getNpmxStatus: async () => {
		const status = await sanitizedStatus();
		return {
			product: "NPM Improved",
			...npmxCapabilities(),
			enabled: status.enabled,
			node_id: status.nodeId,
			node_name: status.nodeName,
			role: status.role,
			public_url: status.publicUrl,
			version: status.version,
			build_commit: status.buildCommit,
			build_date: status.buildDate,
			last_sync: status.lastSync,
			acme_gates: status.enabled && status.role === "primary" ? listAcmeGates() : [],
			sync_policy: {
				require_same_app_version: true,
				secondary_read_only: false,
				write_authority: "primary",
				conflict_handling: "stale-writes-rejected",
			},
		};
	},

	// Compatibility bridge for an active npmx1 code issued by a formerly
	// secondary node. The code's token authorizes preparing a modern
	// ephemeral X25519 exchange; no legacy unauthenticated writes are allowed.
	prepareLegacyReconnect: async (data) => {
		if (sharedDatabaseMode()) throw new errs.ValidationError("NPMX is unavailable in shared database mode");
		const state = readPairingState();
		if (!state.token_id || state.token_id !== data.token_id || state.used ||
			!state.token_secret_hash || !state.expires_at || Date.parse(state.expires_at) <= Date.now()) {
			throw new errs.TokenRevokedError("Legacy NPMX pairing code is expired, used, or no longer the active code");
		}
		if (!timestampIsCurrent(data.timestamp) || !verifyLegacyPrepareProof(state.token_secret_hash, data)) {
			throw new errs.TokenRevokedError("Legacy NPMX pairing proof was not authenticated");
		}
		const row = await getRow();
		const meta = row.meta || {};
		if (!canInitiateSecondaryReconnect(meta)) {
			throw new errs.ValidationError("An enrolled primary cannot be replaced through a legacy pairing code");
		}
		const primary = new URL(normalizeUrl(data.primary_url, "Primary URL", true));
		if (primary.username || primary.password || primary.pathname !== "/" || primary.search || primary.hash) {
			throw new errs.ValidationError("Primary URL must be a direct http(s) origin");
		}
		// Do not turn the issuing node into an additional primary or modify
		// the existing cluster secret during the negotiation.
		const keys = generateNpmxEphemeralKeyPair();
		writePairingState({
			...state,
			legacy_reconnect: {
				node_id: data.node_id,
				primary_url: primary.origin,
				server_public_key: data.server_public_key,
				private_key: keys.privateKey.export({ type: "pkcs8", format: "pem" }),
				prepared_at: new Date().toISOString(),
			},
		});
		const reply = {
			token_id: data.token_id,
			node_id: data.node_id,
			primary_url: primary.origin,
			server_public_key: data.server_public_key,
			client_public_key: keys.publicKey,
			version: currentVersion(),
			timestamp: new Date().toISOString(),
			nonce: generateNpmxNonce(),
		};
		reply.proof = createLegacyPrepareResponseProof(state.token_secret_hash, reply);
		return reply;
	},

	// The primary presents its own original cluster credential using the
	// legacy token's authenticated, ephemeral X25519/AES-GCM channel.
	completeLegacyReconnect: async (data) => {
		if (sharedDatabaseMode()) throw new errs.ValidationError("NPMX is unavailable in shared database mode");
		const state = readPairingState();
		const pending = state.legacy_reconnect || {};
		if (!state.token_id || state.token_id !== data.token_id || state.used ||
			!state.token_secret_hash || !state.expires_at || Date.parse(state.expires_at) <= Date.now() ||
			!pending.private_key || pending.node_id !== data.node_id ||
			pending.server_public_key !== data.server_public_key ||
			pending.primary_url !== data.primary_url ||
			!timestampIsCurrent(pending.prepared_at, NPMX_PAIRING_TTL_SECONDS) ||
			!timestampIsCurrent(data.timestamp) ||
			!verifyReconnectPayload(state.token_secret_hash, data)) {
			throw new errs.TokenRevokedError("Legacy pairing upgrade was not authenticated or has expired");
		}
		const row = await getRow();
		const meta = row.meta || {};
		if (!canInitiateSecondaryReconnect(meta)) {
			throw new errs.ValidationError("An enrolled primary cannot be converted through a legacy pairing code");
		}
		let shared;
		try {
			const key = deriveNpmxPairingKey({
				privateKey: crypto.createPrivateKey(pending.private_key),
				peerPublicKey: data.server_public_key,
				tokenSecretHash: state.token_secret_hash,
			});
			shared = decryptNpmxPairingSecret(data, key, data.token_id + ":" + data.node_id);
		} catch {
			throw new errs.TokenRevokedError("Legacy NPMX credential exchange failed authenticated decryption");
		}
		if (shared.length < MIN_SECRET_LENGTH) {
			throw new errs.TokenRevokedError("Legacy NPMX credential is invalid");
		}
		// Consume the one-time credential before any asynchronous mutation.
		writePairingState({
			token_id: state.token_id, token_secret_hash: state.token_secret_hash,
			expires_at: state.expires_at, used: true, upgraded_at: new Date().toISOString(),
		});
		const previous = { value: row.value, meta: { ...meta } };
		const now = new Date().toISOString();
		await settingModel.query().findById(SETTING_ID).patch({
			value: "enabled",
			meta: {
				...meta,
				node_id: data.node_id,
				role: "secondary",
				primary_url: data.primary_url,
				last_error: null,
				primary_status: null,
				recovery_pending: false,
				write_session_floor: Math.ceil(Date.now() / 1000),
				legacy_protocol_upgraded_at: now,
			},
		});
		try { writeSecret(shared); }
		catch (err) {
			await settingModel.query().findById(SETTING_ID).patch(previous);
			throw err;
		}
		internalInstanceSync.reschedule(1000);
		internalInstanceSync.startAcmePolling();
		const acknowledgement = {
			ok: true, token_id: data.token_id, node_id: data.node_id,
			version: currentVersion(), upgraded: true,
			timestamp: new Date().toISOString(), nonce: generateNpmxNonce(),
			versionMismatch: data.version !== currentVersion(),
		};
		acknowledgement.proof = createLegacyReconnectAckProof(state.token_secret_hash, acknowledgement);
		return acknowledgement;
	},

	// Accept either code generation direction. A valid npmx1 code from an
	// orphaned secondary is turned into the current encrypted protocol
	// without installing a new primary peer record.
	reconnectLegacyEnrolledPeer: async (nodeId, pairingCode, primaryUrl) => {
		if (sharedDatabaseMode()) throw new errs.ValidationError("NPMX is unavailable in shared database mode");
		const row = await getRow();
		const meta = row.meta || {};
		if (row.value !== "enabled" || meta.role !== "primary") {
			throw new errs.ValidationError("Only an enabled primary can reconnect an enrolled secondary");
		}
		const peer = (Array.isArray(meta.peers) ? meta.peers : []).find(
			(item) => item.node_id === nodeId && item.role === "secondary",
		);
		if (!peer) throw new errs.ValidationError("Secondary is not enrolled; no additional node was created");
		const shared = readSecret();
		if (!shared) throw new errs.ValidationError("Existing primary cluster credential is unavailable");
		let legacy;
		try { legacy = parseNpmxPairingCode(pairingCode); }
		catch (err) { throw new errs.ValidationError(err.message); }
		if (legacy.peer && legacy.peer !== nodeId) {
			throw new errs.ValidationError("Legacy code targets a different enrolled secondary");
		}
		const origin = new URL(normalizeUrl(primaryUrl || meta.public_url, "Primary URL", true));
		if (origin.username || origin.password || origin.pathname !== "/" || origin.search || origin.hash) {
			throw new errs.ValidationError("Primary URL must be an http(s) origin");
		}
		const remote = new URL(normalizeUrl(legacy.url, "Legacy issuing node URL", true));
		if (remote.username || remote.password || remote.pathname !== "/" || remote.search || remote.hash) {
			throw new errs.ValidationError("Legacy pairing code must contain the issuing node's direct origin");
		}
		if (remote.origin === origin.origin) {
			throw new errs.ValidationError("This code points back to the primary. A valid secondary code must identify the secondary's reachable address.");
		}
		const tokenHash = hashNpmxSecret(legacy.token);
		const keys = generateNpmxEphemeralKeyPair();
		const request = {
			token_id: legacy.id, node_id: nodeId, primary_url: origin.origin,
			server_public_key: keys.publicKey,
			timestamp: new Date().toISOString(), nonce: generateNpmxNonce(),
		};
		request.proof = createLegacyPrepareProof(tokenHash, request);
		const response = await fetchWithTimeout(remote.origin + "/api/cluster/npmx/legacy-reconnect/prepare", {
			method: "POST", redirect: "error",
			headers: { "Content-Type": "application/json", "User-Agent": "NPMX/legacy-upgrade" },
			body: JSON.stringify(request),
		}, REQUEST_TIMEOUT_MS);
		if (response.status === 404 || response.status === 405) {
			// Old binaries cannot execute new code merely because they emitted
			// a token. Preserve the existing peer; never claim a reconnect.
			throw new errs.ValidationError(
				"The secondary cannot negotiate the upgraded NPMX protocol yet. It must receive a compatible NPM Improved release through its native updater; its existing peer and configuration are unchanged.",
			);
		}
		if (!response.ok) throw new errs.ValidationError("Legacy NPMX prepare failed (HTTP " + response.status + ")");
		const prepared = await response.json();
		if (prepared.token_id !== legacy.id || prepared.node_id !== nodeId ||
			prepared.primary_url !== origin.origin ||
			prepared.server_public_key !== keys.publicKey ||
			!timestampIsCurrent(prepared.timestamp) ||
			!verifyLegacyPrepareResponseProof(tokenHash, prepared)) {
			throw new errs.TokenRevokedError("Legacy code was not authenticated by the issuing secondary");
		}
		const secretKey = deriveNpmxPairingKey({
			privateKey: keys.privateKey,
			peerPublicKey: prepared.client_public_key,
			tokenSecretHash: tokenHash,
		});
		const body = {
			token_id: legacy.id, node_id: nodeId, primary_url: origin.origin,
			server_public_key: keys.publicKey,
			...encryptNpmxPairingSecret(shared, secretKey, legacy.id + ":" + nodeId),
			timestamp: new Date().toISOString(), nonce: generateNpmxNonce(),
			version: currentVersion(),
		};
		body.proof = reconnectPayloadSignature(tokenHash, body);
		const completed = await fetchWithTimeout(remote.origin + "/api/cluster/npmx/legacy-reconnect/complete", {
			method: "POST", redirect: "error",
			headers: { "Content-Type": "application/json", "User-Agent": "NPMX/legacy-upgrade" },
			body: JSON.stringify(body),
		}, REQUEST_TIMEOUT_MS);
		if (!completed.ok) throw new errs.ValidationError("Legacy NPMX upgrade failed (HTTP " + completed.status + ")");
		const result = await completed.json();
		if (!result?.ok || result?.token_id !== legacy.id || result?.node_id !== nodeId ||
			!result?.upgraded || result?.version !== prepared.version ||
			!timestampIsCurrent(result.timestamp) ||
			!verifyLegacyReconnectAckProof(tokenHash, result)) {
			throw new errs.TokenRevokedError("Secondary did not authenticate the original peer identity after legacy upgrade");
		}
		const peers = meta.peers.map((item) => item.node_id === nodeId ? {
			...item,
			public_url: item.url_overridden ? item.public_url : remote.origin,
			url_overridden: true, name_overridden: true,
			version: result.version, last_seen: new Date().toISOString(),
			protocol: NPMX_PROTOCOL, protocol_version: NPMX_VERSION,
		} : item);
		await settingModel.query().findById(SETTING_ID).patch({ meta: { ...meta, peers } });
		return { ok: true, nodeId, protocolUpgraded: true,
			peerVersion: result.version, versionMismatch: currentVersion() !== result.version,
			status: await sanitizedStatus() };
	},

	// Runs only after a one-time authenticated pairing response is complete.
	// The native updater verifies the exact official release and preserves
	// the local NPMX identity checkpoint; incompatible versions never sync.
	alignPeerVersionAfterPairing: async (peerVersion) => {
		if (!peerVersion || peerVersion === currentVersion()) {
			return { queued: false, alreadyCurrent: true };
		}
		const { default: updater } = await import("./update-manager.js");
		return updater.alignPairedNodeVersion(peerVersion);
	},

	// The secondary creates the code. No cluster credential or proxy state
	// changes until the primary applies it to an existing enrolled node.
	createSecondaryReconnectCode: async (secondaryUrl) => {
		if (sharedDatabaseMode()) throw new errs.ValidationError("NPMX is unavailable in shared database mode");
		const row = await getRow();
		const meta = row.meta || {};
		if (!canInitiateSecondaryReconnect(meta)) {
			throw new errs.ValidationError("An established primary cannot issue a secondary reconnect code");
		}
		const address = normalizeUrl(secondaryUrl || meta.public_url, "Secondary reachable URL", true);
		const tokenId = generateNpmxTokenId();
		const tokenSecret = generateNpmxSecret();
		const keys = generateNpmxEphemeralKeyPair();
		const expiresAt = new Date(Date.now() + NPMX_PAIRING_TTL_SECONDS * 1000).toISOString();
		const pairingCode = createNpmxReconnectCode({
			secondaryUrl: address, tokenId, tokenSecret, publicKey: keys.publicKey,
			expiresAt, nodeName: String(meta.node_name || os.hostname()).slice(0, 100),
		});
		writeReconnectState({
			token_id: tokenId,
			token_secret_hash: hashNpmxSecret(tokenSecret),
			private_key: keys.privateKey.export({ type: "pkcs8", format: "pem" }),
			secondary_url: new URL(address).origin,
			expires_at: expiresAt, used: false,
		});
		return { pairingCode, expiresAt };
	},

	// The primary sends an encrypted copy of its EXISTING credential to the
	// secondary that issued the one-time code. No peer is created or replaced.
	reconnectEnrolledPeer: async (nodeId, pairingCode, primaryUrl) => {
		if (sharedDatabaseMode()) throw new errs.ValidationError("NPMX is unavailable in shared database mode");
		const row = await getRow();
		const meta = row.meta || {};
		if (meta.role !== "primary" || row.value !== "enabled") {
			throw new errs.ValidationError("An enabled primary is required to reconnect a secondary");
		}
		const enrolled = (Array.isArray(meta.peers) ? meta.peers : []).find(
			(peer) => peer.node_id === nodeId && peer.role === "secondary",
		);
		if (!enrolled) throw new errs.ValidationError("Existing secondary not found; no peer was created");
		const clusterSecret = readSecret();
		if (!clusterSecret) throw new errs.ValidationError("The original primary cluster credential is missing");
		if (connectionCodeType(pairingCode) === "legacy") {
			return internalInstanceSync.reconnectLegacyEnrolledPeer(nodeId, pairingCode, primaryUrl);
		}
		let invite;
		try { invite = parseNpmxReconnectCode(pairingCode); }
		catch (err) { throw new errs.ValidationError(err.message); }
		const origin = new URL(normalizeUrl(primaryUrl || meta.public_url, "Primary reachable URL", true));
		if (origin.username || origin.password || origin.pathname !== "/" || origin.search || origin.hash) {
			throw new errs.ValidationError("Primary address must be a direct http(s) origin");
		}
		const keys = generateNpmxEphemeralKeyPair();
		const tokenHash = hashNpmxSecret(invite.token);
		const key = deriveNpmxPairingKey({
			privateKey: keys.privateKey, peerPublicKey: invite.key, tokenSecretHash: tokenHash,
		});
		const encrypted = encryptNpmxPairingSecret(clusterSecret, key, invite.id + ":" + nodeId);
		const body = {
			token_id: invite.id, node_id: nodeId, primary_url: origin.origin,
			server_public_key: keys.publicKey, ...encrypted,
			timestamp: new Date().toISOString(), nonce: generateNpmxNonce(), version: currentVersion(),
		};
		body.proof = reconnectPayloadSignature(tokenHash, body);
		const response = await fetchWithTimeout(invite.url + "/api/cluster/npmx/reconnect", {
			method: "POST", redirect: "error",
			headers: { "Content-Type": "application/json", "User-Agent": "NPMX/" + NPMX_VERSION },
			body: JSON.stringify(body),
		}, REQUEST_TIMEOUT_MS);
		if (!response.ok) throw new errs.ValidationError("Secondary reconnect was rejected (HTTP " + response.status + ")");
		const reply = await response.json();
		if (!reply || !reply.ok || reply.node_id !== nodeId) {
			throw new errs.ValidationError("Secondary did not acknowledge the enrolled peer identity and version");
		}
		// Edit the existing peer record, keeping its ID, alias and sync history.
		const peers = meta.peers.map((peer) => peer.node_id === nodeId ? {
			...peer, public_url: peer.url_overridden ? peer.public_url : invite.url,
			name_overridden: true, url_overridden: true,
			last_seen: new Date().toISOString(), version: reply.version,
		} : peer);
		await settingModel.query().findById(SETTING_ID).patch({ meta: { ...meta, peers } });
		return { ok: true, nodeId, peerVersion: reply.version,
			versionMismatch: reply.version !== currentVersion(),
			status: await sanitizedStatus() };
	},

	// This public endpoint accepts ONLY the code generated on this secondary.
	// The primary's existing secret arrives encrypted under ephemeral X25519.
	acceptSecondaryReconnect: async (data) => {
		if (sharedDatabaseMode()) throw new errs.ValidationError("NPMX is unavailable in shared database mode");
		const state = readReconnectState();
		if (!state.token_id || state.token_id !== data.token_id || state.used ||
			!state.private_key || !state.expires_at || Date.parse(state.expires_at) <= Date.now()) {
			throw new errs.TokenRevokedError("Reconnect code is expired or already used");
		}
		if (!timestampIsCurrent(data.timestamp) ||
			!verifyReconnectPayload(state.token_secret_hash, data)) {
			throw new errs.TokenRevokedError("Reconnect request could not be authenticated");
		}
		// A valid authenticated pairing is accepted across application versions.
		// Configuration snapshots remain version-gated; the older node upgrades
		// through the verified native updater after the response is delivered.
		// Consume synchronously before the first await, preventing concurrent
		// requests from replaying the same one-time reconnect invitation.
		writeReconnectState({ token_id: state.token_id, used: true, expires_at: state.expires_at });
		const row = await getRow();
		const meta = row.meta || {};
		if (!canInitiateSecondaryReconnect(meta)) {
			throw new errs.ValidationError("An established primary cannot become a secondary");
		}
		const origin = new URL(normalizeUrl(data.primary_url, "Primary URL", true));
		if (origin.username || origin.password || origin.pathname !== "/" || origin.search || origin.hash) {
			throw new errs.ValidationError("Primary URL must be a direct http(s) origin");
		}
		let secret;
		try {
			const key = deriveNpmxPairingKey({
				privateKey: crypto.createPrivateKey(state.private_key),
				peerPublicKey: data.server_public_key,
				tokenSecretHash: state.token_secret_hash,
			});
			secret = decryptNpmxPairingSecret(data, key, data.token_id + ":" + data.node_id);
		} catch {
			throw new errs.TokenRevokedError("Encrypted NPMX credential could not be decrypted");
		}
		if (!secret || secret.length < MIN_SECRET_LENGTH) {
			throw new errs.TokenRevokedError("NPMX reconnect credential is invalid");
		}

		const previous = { value: row.value, meta: { ...meta } };
		await settingModel.query().findById(SETTING_ID).patch({
			value: "enabled",
			meta: {
				...meta, node_id: data.node_id, role: "secondary",
				public_url: state.secondary_url || meta.public_url || "",
				primary_url: origin.origin, last_error: null, primary_status: null,
				recovery_pending: false, write_session_floor: Math.ceil(Date.now() / 1000),
			},
		});
		try { writeSecret(secret); }
		catch (err) {
			await settingModel.query().findById(SETTING_ID).patch(previous);
			throw err;
		}
		internalInstanceSync.reschedule(1000);
		internalInstanceSync.startAcmePolling();
		return { ok: true, node_id: data.node_id, version: currentVersion(),
			versionMismatch: data.version !== currentVersion() };
	},

	// Edit an existing enrolled secondary in place. Never mint a new ID or
	// alter its pairing credentials, history, role, or replicated proxy data.
	updateEnrolledPeer: async (nodeId, data) => {
		if (sharedDatabaseMode()) {
			throw new errs.ValidationError("NPMX peer editing is not available in shared database mode");
		}
		const row = await getRow();
		const meta = row.meta || {};
		if (meta.role !== "primary") {
			throw new errs.ValidationError("Only the primary can edit enrolled secondary records");
		}
		const nodeName = String(data.nodeName || "").trim();
		if (!nodeName || nodeName.length > 100) {
			throw new errs.ValidationError("Secondary node name must be between 1 and 100 characters");
		}
		const publicUrl = normalizeUrl(data.publicUrl, "Secondary address", false);
		const peers = editEnrolledNpmxPeer(Array.isArray(meta.peers) ? meta.peers : [], nodeId, { nodeName, publicUrl });
		if (!peers) {
			throw new errs.ValidationError("This secondary is not enrolled. No peer record was created.");
		}
		await settingModel.query().findById(SETTING_ID).patch({ meta: { ...meta, peers } });
		return sanitizedStatus();
	},

	createPairingCode: async (data = {}) => {
		if (sharedDatabaseMode()) {
			throw new errs.ValidationError("Shared MySQL nodes do not use NPMX Primary/Secondary pairing");
		}
		const row = await getRow();
		const meta = row.meta || {};
		if ((meta.role || "primary") !== "primary") {
			throw new errs.ValidationError("Only a primary node can create an NPMX pairing code");
		}

		const primaryUrl = normalizeUrl(
			data.primaryUrl || meta.public_url,
			"Primary node URL",
			true,
		);
		const targetPeerId = String(data.targetPeerId || "").trim();
		let targetPeerName = "";
		if (targetPeerId) {
			const peer = (Array.isArray(meta.peers) ? meta.peers : []).find(
				(item) => item.node_id === targetPeerId && item.role === "secondary",
			);
			if (!peer) {
				throw new errs.ValidationError("NPMX repair requires an existing enrolled secondary. No peer record will be created.");
			}
			targetPeerName = String(peer.node_name || "").slice(0, 100);
		}
		if (targetPeerId && !readSecret()) {
			throw new errs.ValidationError("Cannot renew an enrolled secondary: the primary cluster credential is missing. Restore the original credential before reconnecting.");
		}
		const tokenId = generateNpmxTokenId();
		const tokenSecret = generateNpmxSecret();
		const expiresAt = new Date(Date.now() + NPMX_PAIRING_TTL_SECONDS * 1000).toISOString();

		ensureSecret();
		writePairingState({
			token_id: tokenId,
			token_secret_hash: hashNpmxSecret(tokenSecret),
			target_peer_id: targetPeerId || null,
			expires_at: expiresAt,
			used: false,
			created_at: new Date().toISOString(),
		});

		if (primaryUrl !== meta.public_url) {
			await updateMeta({ public_url: primaryUrl });
		}

		return {
			protocol: NPMX_PROTOCOL,
			protocolVersion: NPMX_VERSION,
			primaryUrl,
			expiresAt,
			targetPeerId: targetPeerId || null,
			mode: targetPeerId ? "repair" : "enroll",
			pairingCode: createNpmxPairingCode({
				primaryUrl,
				tokenId,
				tokenSecret,
				expiresAt,
				targetPeerId,
				targetPeerName,
			}),
		};
	},

	acceptNpmxPairing: async (data, remoteAddress = null) => {
		if (sharedDatabaseMode()) {
			throw new errs.ValidationError("Shared MySQL nodes do not use NPMX Primary/Secondary pairing");
		}
		const state = readPairingState();
		if (
			!state.token_id ||
			state.token_id !== data.token_id ||
			state.used ||
			!state.expires_at ||
			Date.parse(state.expires_at) <= Date.now()
		) {
			throw new errs.TokenRevokedError("NPMX pairing code is invalid, expired, or already used");
		}
		if (state.target_peer_id) {
			const existing = (await getRow()).meta?.peers || [];
			if (state.target_peer_id !== data.node_id || !existing.some((peer) => peer.node_id === data.node_id && peer.role === "secondary")) {
				throw new errs.TokenRevokedError("NPMX repair code is bound to an enrolled secondary identity; refusing to create a replacement peer");
			}
		}
		if (!timestampIsCurrent(data.timestamp)) {
			throw new errs.TokenRevokedError("NPMX pairing request timestamp is outside the allowed window");
		}

		const proofDetails = {
			tokenId: data.token_id,
			nodeId: data.node_id,
			nodePublicKey: data.client_public_key,
			timestamp: data.timestamp,
			nonce: data.nonce,
		};
		if (!verifyNpmxPairingProof(state.token_secret_hash, proofDetails, data.proof)) {
			throw new errs.TokenRevokedError("NPMX pairing proof is invalid");
		}

		const row = await getRow();
		const meta = row.meta || {};
		if (row.value !== "enabled" || meta.role !== "primary") {
			await settingModel.query().findById(SETTING_ID).patch({
				value: "enabled",
				meta: { ...meta, role: "primary", last_error: null },
			});
		}

		const clusterSecret = ensureSecret();
		const ephemeral = generateNpmxEphemeralKeyPair();
		const key = deriveNpmxPairingKey({
			privateKey: ephemeral.privateKey,
			peerPublicKey: data.client_public_key,
			tokenSecretHash: state.token_secret_hash,
		});
		const aad = `${data.token_id}:${data.node_id}`;
		const encrypted = encryptNpmxPairingSecret(clusterSecret, key, aad);
		const timestamp = new Date().toISOString();
		const nonce = generateNpmxNonce();
		const responseDetails = {
			tokenId: data.token_id,
			nodeId: data.node_id,
			serverPublicKey: ephemeral.publicKey,
			...encrypted,
			timestamp,
			nonce,
		};

		writePairingState({
			...state,
			used: true,
			used_at: timestamp,
			paired_node_id: data.node_id,
			paired_remote_address: remoteAddress,
		});

		// A repair code renews credentials for the existing peer; it must not
		// invent a new peer or replace its successful-sync history before the
		// repaired secondary actually reconnects.
		if (!state.target_peer_id) await internalInstanceSync.recordHeartbeat(
			{
				node_id: data.node_id,
				node_name: data.node_name,
				public_url: data.public_url || "",
				role: "secondary",
				version: data.version,
				build_commit: data.build_commit || null,
				last_sync: null,
				protocol: NPMX_PROTOCOL,
				protocol_version: NPMX_VERSION,
			},
			remoteAddress,
		);

		return {
			protocol: NPMX_PROTOCOL,
			protocol_version: NPMX_VERSION,
			token_id: data.token_id,
			node_id: data.node_id,
			server_public_key: ephemeral.publicKey,
			...encrypted,
			timestamp,
			nonce,
			proof: createNpmxPairingResponseProof(state.token_secret_hash, responseDetails),
			primary: await internalInstanceSync.getNpmxStatus(),
		};
	},

	joinNpmxPairing: async (pairingCode, { confirmExistingPeer = false } = {}) => {
		if (sharedDatabaseMode()) {
			throw new errs.ValidationError("Shared MySQL nodes do not use NPMX Primary/Secondary pairing");
		}
		let parsed;
		try {
			parsed = parseNpmxPairingCode(pairingCode);
		} catch (err) {
			throw new errs.ValidationError(err instanceof Error ? err.message : String(err));
		}

		const row = await getRow();
		const meta = row.meta || {};
		const primaryUrl = normalizeUrl(parsed.url, "Primary node URL", true);
		const targetPeerId = String(parsed.peer || "").trim();
		if (targetPeerId && !confirmExistingPeer) {
			throw new errs.ValidationError("Recovering an existing peer identity requires explicit confirmation; no local data was changed");
		}
		if (!targetPeerId && meta.role === "secondary" && row.value === "enabled") {
			throw new errs.ValidationError("This node is already an active secondary. Use the enrolled peer's renewal code instead of creating a new peer.");
		}
		if (row.value === "enabled" && meta.role === "primary" && !targetPeerId) {
			throw new errs.ValidationError("Disable this primary before joining a different cluster.");
		}
		const pairingNodeId = targetPeerId || meta.node_id;
		if (targetPeerId && meta.role === "primary" && Array.isArray(meta.peers) && meta.peers.length > 0) {
			throw new errs.ValidationError("This node already manages NPMX peers as a primary. Refusing to discard its established primary identity.");
		}
		const ephemeral = generateNpmxEphemeralKeyPair();
		const timestamp = new Date().toISOString();
		const nonce = generateNpmxNonce();
		const proofDetails = {
			tokenId: parsed.id,
			nodeId: pairingNodeId,
			nodePublicKey: ephemeral.publicKey,
			timestamp,
			nonce,
		};
		const requestBody = {
			token_id: parsed.id,
			node_id: pairingNodeId,
			node_name: String(targetPeerId ? (parsed.peer_name || meta.node_name) : meta.node_name || os.hostname()).slice(0, 100),
			public_url: meta.public_url || "",
			version: currentVersion(),
			build_commit: process.env.NPM_BUILD_COMMIT || null,
			client_public_key: ephemeral.publicKey,
			timestamp,
			nonce,
			proof: createNpmxPairingProof(parsed.token, proofDetails),
		};

		const response = await fetchWithTimeout(
			`${primaryUrl}/api/cluster/npmx/pair`,
			{
				method: "POST",
				headers: {
					"Content-Type": "application/json",
					"User-Agent": `NPMX/${NPMX_VERSION} NPM-Improved/${currentVersion()}`,
				},
				body: JSON.stringify(requestBody),
			},
			REQUEST_TIMEOUT_MS,
		);
		if (!response.ok) {
			throw new errs.ValidationError(`Primary rejected NPMX pairing with HTTP ${response.status}`);
		}
		const payload = await response.json();
		if (payload.protocol !== NPMX_PROTOCOL || payload.protocol_version !== NPMX_VERSION) {
			throw new errs.ValidationError("Primary uses an incompatible NPMX protocol version");
		}

		const responseDetails = {
			tokenId: payload.token_id,
			nodeId: payload.node_id,
			serverPublicKey: payload.server_public_key,
			iv: payload.iv,
			tag: payload.tag,
			ciphertext: payload.ciphertext,
			timestamp: payload.timestamp,
			nonce: payload.nonce,
		};
		if (!verifyNpmxPairingResponseProof(parsed.token, responseDetails, payload.proof)) {
			throw new errs.ValidationError("Primary NPMX pairing response could not be authenticated");
		}

		const key = deriveNpmxPairingKey({
			privateKey: ephemeral.privateKey,
			peerPublicKey: payload.server_public_key,
			tokenSecret: parsed.token,
		});
		const secret = decryptNpmxPairingSecret(
			payload,
			key,
			`${parsed.id}:${pairingNodeId}`,
		);
		// Pairing is a credential/identity repair, NOT a configuration restore.
		// Preserve every local host, certificate and file, and require the operator
		// to separately enable synchronization after inspecting both nodes.
		const previousMeta = { ...meta };
		const previousValue = row.value;
		await settingModel.query().findById(SETTING_ID).patch({
			value: "disabled",
			meta: {
				...meta,
				node_id: pairingNodeId,
				node_name: targetPeerId ? (parsed.peer_name || meta.node_name) : meta.node_name,
				role: "secondary",
				primary_url: primaryUrl,
				write_session_floor: Math.ceil(Date.now() / 1000),
				last_error: null,
				primary_status: payload.primary || null,
				recovery_pending: true,
			},
		});
		try {
			writeSecret(secret);
		} catch (err) {
			await settingModel.query().findById(SETTING_ID).patch({ value: previousValue, meta: previousMeta });
			throw err;
		}
		internalInstanceSync.reschedule();
		internalInstanceSync.startAcmePolling();

		return {
			ok: true,
			protocol: NPMX_PROTOCOL,
			protocolVersion: NPMX_VERSION,
			primary: payload.primary,
			recoveredPeerId: targetPeerId || null,
			requiresSyncApproval: true,
			status: await sanitizedStatus(),
		};
	},

	requireNpmxAuth: async (req, _res, next) => {
		try {
			const secret = readSecret();
			if (!secret) throw new errs.TokenRevokedError("NPMX cluster credentials are not configured");
			if (
				String(req.get("X-NPMX-Protocol") || "").toLowerCase() !== NPMX_PROTOCOL ||
				Number.parseInt(req.get("X-NPMX-Version") || "0", 10) !== NPMX_VERSION
			) {
				throw new errs.TokenRevokedError("Unsupported NPMX protocol");
			}

			const nodeId = String(req.get("X-NPMX-Node") || "");
			const timestamp = String(req.get("X-NPMX-Timestamp") || "");
			const nonce = String(req.get("X-NPMX-Nonce") || "");
			const signature = String(req.get("X-NPMX-Signature") || "");
			if (!nodeId || !nonce || !timestampIsCurrent(timestamp)) {
				throw new errs.TokenRevokedError("Invalid NPMX request identity or timestamp");
			}

			pruneNpmxNonces();
			if (seenNpmxNonces.has(nonce)) {
				throw new errs.TokenRevokedError("NPMX request nonce has already been used");
			}

			const pathValue = `${req.baseUrl}${req.path}`;
			const valid = verifyNpmxRequestSignature(
				secret,
				{
					method: req.method,
					path: pathValue,
					nodeId,
					timestamp,
					nonce,
					body: ["GET", "HEAD"].includes(req.method) ? null : req.body ?? null,
				},
				signature,
			);
			if (!valid) throw new errs.TokenRevokedError("Invalid NPMX request signature");
			seenNpmxNonces.set(nonce, Date.now());
			req.npmxNodeId = nodeId;
			next();
		} catch (err) {
			next(err);
		}
	},


	/** A paired secondary submits a signed JSON mutation to the primary. */
	applyPeerMutation: async (req) => {
		const status = await sanitizedStatus();
		if (!status.enabled || status.role !== "primary") {
			throw new errs.ValidationError("Only the enabled primary accepts NPMX mutations");
		}
		if (req.body?.source_version !== currentVersion()) {
			throw new errs.ValidationError("NPMX write rejected: application versions differ");
		}
		if (!status.peers.some((peer) => peer.node_id === req.npmxNodeId)) {
			throw new errs.TokenRevokedError("NPMX write rejected: this node has not paired with the primary");
		}
		const data = validateMutationPayload(req.body);
		return applyAuthorizedWrite({
			method: data.method, path: data.path, query: data.query, body: data.body,
			actor_id: data.actor, actor_iat: data.issuedAt, expected_fingerprint: data.baseline,
		});
	},

	createPeerSnapshot: async () => {
		const status = await sanitizedStatus();
		if (!status.enabled || status.role !== "primary") {
			throw new errs.ValidationError("This node is not an enabled primary synchronization node");
		}
		const secret = readSecret();
		if (!secret) {
			throw new errs.ValidationError("Cluster secret is not configured");
		}
		return internalDisasterRecovery.createClusterEnvelope(secret);
	},

	// Do not allow a signed but different node to impersonate another peer
	// or register arbitrary identities through the heartbeat endpoint.
	recordAuthenticatedHeartbeat: async (data, authenticatedNodeId, remoteAddress = null) => {
		const status = await sanitizedStatus();
		if (!status.enabled || status.role !== "primary" ||
			!authenticatedNodeId || data.node_id !== authenticatedNodeId ||
			data.role !== "secondary" ||
			!status.peers.some((peer) => peer.node_id === authenticatedNodeId && peer.role === "secondary")) {
			throw new errs.TokenRevokedError("NPMX heartbeat sender is not an enrolled secondary");
		}
		return internalInstanceSync.recordHeartbeat(data, remoteAddress);
	},

	recordHeartbeat: async (data, remoteAddress = null) => {
		const row = await getRow();
		const meta = row.meta || {};
		if (row.value !== "enabled" || meta.role !== "primary") {
			throw new errs.ValidationError("Heartbeats are accepted only by an enabled primary node");
		}
		const nodeId = String(data.node_id || "").trim();
		const nodeName = String(data.node_name || "").trim();
		if (!nodeId || !nodeName) {
			throw new errs.ValidationError("Heartbeat node identity is required");
		}
		const peers = Array.isArray(meta.peers) ? [...meta.peers] : [];
		const peer = {
			node_id: nodeId,
			node_name: nodeName.slice(0, 100),
			public_url: normalizeUrl(data.public_url, "Peer public URL", false),
			role: data.role === "primary" ? "primary" : "secondary",
			version: String(data.version || "unknown"),
			build_commit: data.build_commit || null,
			last_sync: data.last_sync || null,
			protocol: data.protocol || null,
			protocol_version: data.protocol_version || null,
			last_seen: new Date().toISOString(),
			remote_address: remoteAddress || null,
		};
		// Do not remove offline enrollments or replace operator-edited metadata.
		// The same peer ID gets updated when its old secondary reconnects.
		meta.peers = mergeNpmxPeerHeartbeat(peers, peer)
			.sort((a, b) => String(a.node_name).localeCompare(String(b.node_name)));
		await settingModel.query().findById(SETTING_ID).patch({ meta });
		return { ok: true };
	},

	syncNow: async () => {
		if (syncRunning) {
			throw new errs.ValidationError("An instance synchronization is already running");
		}
		syncRunning = true;
		try {
			const status = await sanitizedStatus();
			if (status.recoveryPending) throw new errs.ValidationError("NPMX repair requires explicit approval before the first configuration snapshot");
			if (!status.enabled) throw new errs.ValidationError("Instance synchronization is disabled");
			if (status.role !== "secondary") {
				throw new errs.ValidationError("Only a secondary node pulls configuration from a primary");
			}
			const secret = readSecret();
			if (!secret) throw new errs.ValidationError("Cluster secret is not configured");
			const primaryUrl = normalizeUrl(status.primaryUrl, "Primary node URL", true);
			const attempt = new Date().toISOString();
			await updateMeta({ last_attempt: attempt, last_error: null });

			const peerResponse = await npmxRequest(
				primaryUrl,
				secret,
				status.nodeId,
				"/status",
			);
			if (!peerResponse.ok) {
				throw new Error(`Primary NPMX status request failed with HTTP ${peerResponse.status}`);
			}
			const peer = await peerResponse.json();
			if (
				peer.protocol !== NPMX_PROTOCOL ||
				peer.protocol_version !== NPMX_VERSION ||
				!Array.isArray(peer.capabilities)
			) {
				throw new Error("Primary does not support a compatible NPMX protocol");
			}
			if (!peer.enabled || peer.role !== "primary") {
				throw new Error("Configured NPMX peer is not currently an enabled primary node");
			}
			if (!peer.capabilities.includes("configuration") || !peer.capabilities.includes("filesystem-assets")) {
				throw new Error("Primary NPMX capabilities cannot satisfy full instance synchronization");
			}
			// Announce the running secondary version before rejecting a mismatched
			// snapshot. Previously heartbeat followed only a successful sync,
			// leaving the primary's peer record stale after an upgrade.
			// This is telemetry only: it never authorizes incompatible sync.
			const versionHeartbeat = {
				node_id: status.nodeId,
				node_name: status.nodeName,
				public_url: status.publicUrl,
				role: status.role,
				version: status.version,
				build_commit: status.buildCommit,
				last_sync: status.lastSync,
				protocol: NPMX_PROTOCOL,
				protocol_version: NPMX_VERSION,
			};
			try {
				const announced = await npmxRequest(
					primaryUrl, secret, status.nodeId, "/heartbeat",
					{ method: "POST", body: versionHeartbeat, timeout: 5000 },
				);
				if (!announced.ok) {
					throw new Error(`HTTP ${announced.status}`);
				}
				await updateMeta({ last_heartbeat_error: null });
			} catch (err) {
				const message = err instanceof Error ? err.message : String(err);
				logger.warn(`NPMX pre-sync version heartbeat failed: ${message}`);
				await updateMeta({ last_heartbeat_error: message }).catch(() => undefined);
			}
			if (String(peer.version) !== currentVersion()) {
				throw new Error(
					`NPMX negotiation refused snapshot sync because application versions differ: local ${currentVersion()}, primary ${peer.version || "unknown"}`,
				);
			}

			const snapshotResponse = await npmxRequest(
				primaryUrl,
				secret,
				status.nodeId,
				"/snapshot",
				{ timeout: SNAPSHOT_TIMEOUT_MS },
			);
			if (!snapshotResponse.ok) {
				throw new Error(`Primary snapshot request failed with HTTP ${snapshotResponse.status}`);
			}
			const contentLength = Number.parseInt(snapshotResponse.headers.get("content-length") || "0", 10);
			if (contentLength > 512 * 1024 * 1024) {
				throw new Error("Primary snapshot exceeds the 512 MiB safety limit");
			}
			const buffer = Buffer.from(await snapshotResponse.arrayBuffer());
			const result = await internalDisasterRecovery.applyClusterEnvelope(buffer, secret);
			const completed = new Date().toISOString();

			await updateMeta({
				last_sync: completed,
				last_attempt: attempt,
				last_error: null,
				primary_status: {
					role: "primary",
					node_id: peer.node_id,
					node_name: peer.node_name,
					public_url: peer.public_url || primaryUrl,
					version: peer.version,
					build_commit: peer.build_commit || null,
					last_seen: completed,
				},
			});

			const refreshed = await sanitizedStatus();
			const heartbeatBody = {
				node_id: refreshed.nodeId,
				node_name: refreshed.nodeName,
				public_url: refreshed.publicUrl,
				role: refreshed.role,
				version: refreshed.version,
				build_commit: refreshed.buildCommit,
				last_sync: refreshed.lastSync,
				protocol: NPMX_PROTOCOL,
				protocol_version: NPMX_VERSION,
			};
			// A successful snapshot apply is not reversed by a heartbeat failure,
			// but we must surface that telemetry failure (including HTTP errors)
			// rather than telling the operator both nodes were updated.
			let heartbeatWarning = null;
			try {
				const heartbeat = await npmxRequest(
					primaryUrl,
					secret,
					refreshed.nodeId,
					"/heartbeat",
					{ method: "POST", body: heartbeatBody },
				);
				if (!heartbeat.ok) {
					throw new Error(`Primary NPMX heartbeat rejected with HTTP ${heartbeat.status}`);
				}
			} catch (err) {
				heartbeatWarning = err instanceof Error ? err.message : String(err);
				logger.warn(`NPMX heartbeat failed after successful snapshot: ${heartbeatWarning}`);
			}
			await updateMeta({ last_heartbeat_error: heartbeatWarning });

			return {
				ok: true,
				syncedAt: completed,
				heartbeatWarning,
				unchanged: Boolean(result.unchanged),
				primary: peer,
				summary: result.summary,
			};
		} catch (err) {
			const message = err instanceof Error ? err.message : String(err);
			await updateMeta({
				last_attempt: new Date().toISOString(),
				last_error: message,
			}).catch(() => undefined);
			logger.warn(`NPMX synchronization failed: ${message}`);
			throw err instanceof errs.ValidationError
				? err
				: new errs.ValidationError(`NPMX synchronization failed: ${message}`);
		} finally {
			syncRunning = false;
		}
	},

	isSecondaryReadOnly: async () => {
		if (sharedDatabaseMode()) return false;
		const row = await getRow();
		return row.value === "enabled" && row.meta?.role === "secondary";
	},

	writeGuard: async (req, res, next) => {
		try {
			if (["GET", "HEAD", "OPTIONS"].includes(req.method)) return next();
			// Per-node certificate issuance modifies only this node's ACME assets.
			// It does not change NPMX-synchronized proxy configuration.
			if (["POST", "PUT", "DELETE"].includes(req.method) && req.path === "/settings/management-certificate") return next();
			const prefixes = [
				"/nginx/", "/settings", "/users", "/disaster-recovery", "/config-history",
			];
			if (!prefixes.some((prefix) => req.path.startsWith(prefix))) return next();

			const descriptor = describeNpmxWrite(req.method, req.path);
			const row = await getRow();
			const secondary = !sharedDatabaseMode() && row.value === "enabled" && row.meta?.role === "secondary";
			if (!secondary) {
				// Only synchronized configuration needs a mutation lock.
				if (descriptor && row.value === "enabled" && row.meta?.role === "primary") {
					const release = await lockConfigurationWrite(res);
					try {
						if (!(await checkWriteBaseline(req, res, descriptor))) {
							release();
							return;
						}
					} catch (error) {
						release();
						throw error;
					}
				}
				return next();
			}
			if (!descriptor) {
				throw new errs.ValidationError(
					"This action cannot be safely forwarded through NPMX yet. Use the primary for this operation.",
				);
			}
			if (req.files && Object.keys(req.files).length) {
				throw new errs.ValidationError(
					"Multipart configuration uploads must be made on the primary until NPMX supports signed file transfer.",
				);
			}
			const secret = readSecret();
			if (!secret) throw new errs.ValidationError("NPMX pairing credentials are missing");
			const meta = row.meta || {};
			const primaryUrl = normalizeUrl(meta.primary_url, "Primary node URL", true);
			const selfId = String(meta.node_id || "");
			const authUserId = await validateLocalActor(res.locals.token);
			if (authUserId.issuedAt < Number(meta.write_session_floor || 0)) {
				throw new errs.ValidationError(
					"This sign-in predates NPMX pairing or the safe-write upgrade. Sign out and sign in again to make configuration changes.",
				);
			}
			const preflight = await npmxRequest(primaryUrl, secret, selfId, "/status");
			if (!preflight.ok) {
				throw new errs.ValidationError("Primary node is unavailable. Configuration was not changed.");
			}
			const peer = await preflight.json();
			if (!peer.enabled || peer.role !== "primary" ||
				peer.node_id === selfId || peer.version !== currentVersion() ||
				!peer.capabilities?.includes("primary-write-arbitration")) {
				throw new errs.ValidationError(
					"NPMX primary is not ready for conflict-safe writes. Both nodes must run a compatible release.",
				);
			}
			const baseline = await recordFingerprint(db(), descriptor);
			const queryAt = req.originalUrl.indexOf("?");
			const request = {
				source_version: currentVersion(),
				method: req.method,
				path: req.path,
				query: queryAt === -1 ? "" : req.originalUrl.slice(queryAt),
				body: req.body ?? {},
				actor_id: authUserId.id,
				actor_iat: authUserId.issuedAt,
				...(descriptor.key !== null ? { expected_fingerprint: baseline } : {}),
			};
			// Only the primary executes writes and assigns new database IDs.
			const response = await npmxRequest(primaryUrl, secret, selfId, "/write", {
				method: "POST", body: request,
				timeout: request.body?.certificate_id === "new" ? 650_000 : 125_000,
			});
			if (!response.ok) {
				const result = await response.json().catch(() => null);
				throw new errs.ValidationError(
					result?.error?.message || "Primary rejected the synchronized configuration edit.",
				);
			}
			const result = await response.json();
			if (result.status >= 200 && result.status < 300) {
				// Refresh this secondary promptly after the primary accepts the write.
				internalInstanceSync.reschedule(1000);
		internalInstanceSync.startAcmePolling();
			}
			return applyForwardedResponse(res, result);
		} catch (err) {
			return next(err instanceof errs.ValidationError ? err :
				new errs.ValidationError(
					"Could not reach the NPMX primary; no local configuration changes were applied. " +
					(err instanceof Error ? err.message : String(err)),
				));
		}
	},

	// Poll only lightweight NPMX metadata every 2.5s. A full database
	// snapshot is pulled ONLY after a pending ACME gate is announced.
	startAcmePolling: () => {
		const epoch = ++acmePollEpoch;
		if (acmePollTimer) clearTimeout(acmePollTimer);
		const poll = async () => {
			await internalInstanceSync.pollAcmeGates();
			if (epoch !== acmePollEpoch) return;
			acmePollTimer = setTimeout(poll, 2500);
			acmePollTimer.unref?.();
		};
		acmePollTimer = setTimeout(poll, 1000);
		acmePollTimer.unref?.();
	},

	reschedule: (delayMs = null) => {
		if (schedulerTimer) {
			clearTimeout(schedulerTimer);
			schedulerTimer = null;
		}
		const schedule = async () => {
			const status = await sanitizedStatus().catch((err) => {
				logger.error("Could not read instance synchronization settings:", err);
				return null;
			});
			const nextDelay = status
				? Math.max(MIN_INTERVAL_SECONDS, status.intervalSeconds || 30) * 1000
				: 60_000;

			if (status?.enabled && status.role === "secondary") {
				try {
					const result = await internalInstanceSync.syncNow();
					logger.info(`Instance synchronization completed from ${status.primaryUrl}${result.unchanged ? " (unchanged; no writes)" : ""}`);
				} catch (err) {
					logger.warn(`Instance synchronization failed: ${err instanceof Error ? err.message : String(err)}`);
				}
			}
			schedulerTimer = setTimeout(schedule, nextDelay);
		};
		schedulerTimer = setTimeout(schedule, delayMs ?? 30_000);
		schedulerTimer.unref?.();
	},

	initTimer: () => {
		if (sharedDatabaseMode()) {
			if (schedulerTimer) {
				clearTimeout(schedulerTimer);
				schedulerTimer = null;
			}
			logger.info("Instance Synchronization scheduler disabled because Shared MySQL mode is active");
			return;
		}
		internalInstanceSync.reschedule(30_000);
		internalInstanceSync.startAcmePolling();
	},
};

export default internalInstanceSync;
