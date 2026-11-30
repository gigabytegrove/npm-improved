import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { applyConfigBatch } from "../lib/nginx-config-batch.js";
import {
	normalizeHostProtectionProfile,
	normalizeProtectionSetting,
	renderProtectionPolicy,
	renderProtectionFiles,
	protectionConfigEntries,
	validateHostProtectionProfile,
} from "../lib/protection.js";

test("normalizes trusted IPs and CIDRs", () => {
	const result = normalizeProtectionSetting({
		value: "standard",
		meta: {
			trusted_networks: ["10.0.0.1", "192.168.0.0/24", "2001:db8::/32", "10.0.0.1/32"],
		},
	});

	assert.deepEqual(result, {
		value: "standard",
		meta: {
			trusted_networks: ["10.0.0.1/32", "192.168.0.0/24", "2001:db8::/32"],
			standard_requests_per_second: 250,
			standard_burst: 750,
			standard_connections: 128,
		},
	});
});

test("rejects invalid protection settings", () => {
	assert.throws(
		() => normalizeProtectionSetting({ value: "maximum", meta: { trusted_networks: [] } }),
		/profile must be off, standard, or aggressive/,
	);
	assert.throws(
		() => normalizeProtectionSetting({ value: "standard", meta: { trusted_networks: ["10.0.0.0/99"] } }),
		/Invalid CIDR prefix/,
	);
	assert.throws(
		() => normalizeProtectionSetting({ value: "standard", meta: { trusted_networks: ["not-an-ip"] } }),
		/Invalid trusted IP or network/,
	);
});

test("renders a standard global policy with trusted-network bypass", () => {
	const config = renderProtectionPolicy({
		value: "standard",
		meta: { trusted_networks: ["10.0.0.0/8"] },
	});

	assert.match(config, /10\.0\.0\.0\/8 1;/);
	assert.match(config, /\$binary_remote_addr:\$host/);
	assert.match(config, /zone=npm_protection_standard burst=750 nodelay/);
	assert.match(config, /limit_conn npm_protection_conn 128/);
	assert.match(config, /limit_req_status 429/);
	assert.match(config, /client_header_timeout 15s/);
});

test("off global policy still defines zones for per-host overrides", () => {
	const config = renderProtectionPolicy({
		value: "off",
		meta: { trusted_networks: [] },
	});

	assert.match(config, /limit_req_zone .*npm_protection_standard/);
	assert.match(config, /Global HTTP protection is disabled/);
	assert.doesNotMatch(config, /limit_req zone=npm_protection_standard burst=750/);
});

test("invalid host protection profiles inherit safely", () => {
	assert.equal(normalizeHostProtectionProfile("aggressive"), "aggressive");
	assert.equal(normalizeHostProtectionProfile("anything-else"), "inherit");
	assert.equal(normalizeHostProtectionProfile(undefined), "inherit");
});

test("host protection validation rejects unsupported values", () => {
	assert.equal(validateHostProtectionProfile(undefined), "inherit");
	assert.equal(validateHostProtectionProfile("standard"), "standard");
	assert.throws(() => validateHostProtectionProfile("maximum"), /inherit, off, standard, or aggressive/);
});

test("Standard tuning is bounded, integer-only and consistent for inherited and explicit hosts", () => {
	const meta = { standard_requests_per_second: 400, standard_burst: 1200, standard_connections: 256 };
	const files = renderProtectionFiles({ value: "standard", meta });
	assert.match(files["policy.conf"], /zone=npm_protection_standard:20m rate=400r\/s/);
	assert.match(files["policy.conf"], /zone=npm_protection_standard burst=1200 nodelay/);
	assert.match(files["standard.conf"], /zone=npm_protection_standard burst=1200 nodelay/);
	assert.match(files["standard.conf"], /limit_conn npm_protection_conn 256;/);
	assert.match(files["aggressive.conf"], /zone=npm_protection_aggressive burst=20 nodelay/);
	assert.match(files["aggressive.conf"], /limit_conn npm_protection_conn 15;/);
	for (const [key, values] of Object.entries({
		standard_requests_per_second: [0, 2001, 1.5, "250", null, "1; return 200"],
		standard_burst: [0, 5001, -1, "750"],
		standard_connections: [0, 1025, 0.5, "128"],
	})) {
		for (const value of values) {
			assert.throws(() => renderProtectionFiles({ value: "standard", meta: { [key]: value } }), /must be an integer/);
		}
	}
});

test("Off keeps configurable explicit profiles without enabling global limits", () => {
	const files = renderProtectionFiles({ value: "off", meta: { standard_burst: 1200 } });
	assert.doesNotMatch(files["policy.conf"], /^limit_req zone=/m);
	assert.match(files["standard.conf"], /burst=1200 nodelay/);
	assert.match(files["aggressive.conf"], /burst=20 nodelay/);
});

test("all generated policy files activate together, unchanged settings skip reload, failed validation restores bytes", async t => {
	const dir = fs.mkdtempSync(path.join(os.tmpdir(), "npmi-protection-"));
	t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
	let reloads = 0;
	let fail = false;
	const apply = (meta) => applyConfigBatch({
		entries: protectionConfigEntries({ value: "standard", meta }, dir),
		validate: async () => { if (fail) throw new Error("nginx invalid"); },
		reload: async () => { reloads++; },
	});
	assert.equal((await apply({})).changed, 3);
	assert.equal((await apply({})).changed, 0);
	assert.equal(reloads, 1);
	const before = Object.fromEntries(fs.readdirSync(dir).map(name => [name, fs.readFileSync(path.join(dir, name), "utf8")]));
	fail = true;
	await assert.rejects(apply({ standard_burst: 1500 }), /nginx invalid/);
	assert.deepEqual(Object.fromEntries(fs.readdirSync(dir).map(name => [name, fs.readFileSync(path.join(dir, name), "utf8")])), before);
	assert.equal(reloads, 1);
});
