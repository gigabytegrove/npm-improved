import assert from "node:assert/strict";
import test from "node:test";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { certificateDnsNames, missingCertificateDomains, replacementCertificateMeta } from "../lib/proxy-certificate-expansion.js";

test("new aliases need issuance; reorder and removal do not", () => {
	assert.deepEqual(missingCertificateDomains(["one.example.com", "two.example.com"], ["one.example.com"]), ["two.example.com"]);
	assert.deepEqual(missingCertificateDomains(["TWO.example.com.", "one.example.com"], ["one.example.com", "two.example.com"]), []);
	assert.deepEqual(missingCertificateDomains(["one.example.com"], ["one.example.com", "two.example.com"]), []);
});
test("wildcard covers exactly one label", () => {
	assert.deepEqual(missingCertificateDomains(["foo.example.com", "*.example.com", "example.com", "foo.bar.example.com", "*.bar.example.com"], ["*.example.com"]), ["example.com", "foo.bar.example.com", "*.bar.example.com"]);
});
test("replacement retains only issuance settings", () => {
	const meta = { dns_challenge: true, dns_provider: "cloudflare", dns_provider_credentials: "test-only", propagation_seconds: 0, key_type: "ecdsa" };
	assert.deepEqual(replacementCertificateMeta({ ...meta, management_node: "proxy", letsencrypt_certificate: {}, certificate_key: "old" }), meta);
	assert.deepEqual(replacementCertificateMeta(), {});
});
test("real certificate SANs determine coverage, not CN", (t) => {
	const root = fs.mkdtempSync(path.join(os.tmpdir(), "npmi-expand-"));
	t.after(() => fs.rmSync(root, { recursive: true, force: true }));
	const cert = path.join(root, "cert.pem");
	execFileSync("openssl", ["req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=not-covered.example.com", "-addext", "subjectAltName=DNS:one.example.com,DNS:*.example.net", "-keyout", path.join(root, "key.pem"), "-out", cert], { stdio: "ignore" });
	const names = certificateDnsNames(fs.readFileSync(cert));
	assert.deepEqual(names, ["one.example.com", "*.example.net"]);
	assert.deepEqual(missingCertificateDomains(["one.example.com", "two.example.net"], names), []);
	assert.deepEqual(missingCertificateDomains(["not-covered.example.com"], names), ["not-covered.example.com"]);
});
