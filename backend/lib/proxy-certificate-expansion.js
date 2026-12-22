import { X509Certificate } from "node:crypto";

const normalize = (name) => name.toLowerCase().replace(/\.$/, "");

// Wildcards cover exactly one label, not the apex or arbitrary descendants.
export const missingCertificateDomains = (requested, covered) => {
	const names = (covered || []).map(normalize);
	return requested.filter((domain) => {
		const name = normalize(domain);
		return !names.some((san) => {
			if (san === name) return true;
			if (name.includes("*") || !san.startsWith("*.")) return false;
			return name.endsWith(san.slice(1)) && name.split(".").length === san.split(".").length;
		});
	});
};

// A common name alone is not proof of DNS SAN coverage.
export const certificateDnsNames = (pem) => {
	const san = new X509Certificate(pem).subjectAltName || "";
	return san.split(/,\s*/).filter((entry) => /^DNS:[a-z0-9*.-]+$/i.test(entry)).map((entry) => entry.slice(4));
};

// Never copy ownership, lifecycle state or old certificate data.
export const replacementCertificateMeta = (meta = {}) => Object.fromEntries(
	["dns_challenge", "dns_provider", "dns_provider_credentials", "propagation_seconds", "key_type"]
		.filter((key) => meta[key] !== undefined)
		.map((key) => [key, meta[key]]),
);
