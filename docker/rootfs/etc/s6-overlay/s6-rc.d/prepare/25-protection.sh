#!/command/with-contenv bash
# shellcheck shell=bash
set -e

log_info 'HTTP protection policy ...'
PROTECTION_DIR="/data/nginx/protection"
mkdir -p "$PROTECTION_DIR"

# Nginx starts before database-backed reconciliation. Seed missing files
# from the same renderer, never replace a nonempty persisted policy here.
node --input-type=module <<'JS'
import fs from "node:fs";
import path from "node:path";
import { renderProtectionFiles } from "/app/lib/protection.js";
const root = "/data/nginx/protection";
for (const [name, content] of Object.entries(renderProtectionFiles({ value: "standard", meta: {} }))) {
	const file = path.join(root, name);
	let stat;
	try { stat = fs.lstatSync(file); }
	catch (error) { if (error.code !== "ENOENT") throw error; }
	if (stat && !stat.isFile()) throw new Error("Not a regular protection file: " + file);
	if (!stat || stat.size === 0) fs.writeFileSync(file, content, { mode: 0o640 });
}
JS

chown -R "$PUID:$PGID" "$PROTECTION_DIR"
chmod 750 "$PROTECTION_DIR"
chmod 640 "$PROTECTION_DIR/policy.conf" "$PROTECTION_DIR/standard.conf" "$PROTECTION_DIR/aggressive.conf"
