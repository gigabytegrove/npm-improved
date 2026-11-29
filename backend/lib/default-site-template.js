import os from "node:os";
import fs from "node:fs";
import crypto from "node:crypto";
import pjson from "../package.json" with { type: "json" };

export const DEFAULT_SITE_TEMPLATE_VARIABLES = [
	{
		name: "node.hostname",
		description: "Operating-system hostname of the NPM Improved node that served the page.",
	},
	{
		name: "node.name",
		description: "Friendly Instance Sync / NPMX node name, falling back to the system hostname.",
	},
	{
		name: "node.id",
		description: "Stable NPMX / Instance Sync node identifier.",
	},
	{
		name: "node.role",
		description: "Current cluster role: primary, secondary, or standalone.",
	},
	{
		name: "node.public_url",
		description: "Advertised URL configured for this node.",
	},
	{
		name: "node.version",
		description: "Running NPM Improved version.",
	},
	{
		name: "node.build_commit",
		description: "Build commit of the running NPM Improved image.",
	},
	{
		name: "node.build_date",
		description: "Build date of the running NPM Improved image.",
	},
	{
		name: "cluster.enabled",
		description: "Whether Instance Sync / NPMX is enabled on this node.",
	},
	{
		name: "cluster.protocol",
		description: "Cluster exchange protocol name.",
	},
	{
		name: "cluster.protocol_version",
		description: "Cluster exchange protocol version.",
	},
	{
		name: "system.platform",
		description: "Node operating-system platform reported by Node.js.",
	},
	{
		name: "system.arch",
		description: "Node CPU architecture reported by Node.js.",
	},
	{
		name: "system.generated_at",
		description: "UTC timestamp when this local default page was rendered.",
	},
];

const htmlEscape = (value) =>
	String(value ?? "")
		.replaceAll("&", "&amp;")
		.replaceAll("<", "&lt;")
		.replaceAll(">", "&gt;")
		.replaceAll('"', "&quot;")
		.replaceAll("'", "&#39;");

const lookup = (context, name) =>
	String(name || "")
		.split(".")
		.reduce((value, part) => (value && typeof value === "object" ? value[part] : undefined), context);

export const getDefaultSiteTemplateContext = async () => {
	// Keep template rendering helpers side-effect free for tests and tooling.
	// The database model is loaded only when a live node context is requested.
	const { default: settingModel } = await import("../models/setting.js");
	const sync = await settingModel.query().findById("instance-sync").catch(() => null);
	const meta = sync?.meta && typeof sync.meta === "object" ? sync.meta : {};
	const enabled = sync?.value === "enabled";

	return {
		node: {
			hostname: os.hostname(),
			name: meta.node_name || os.hostname(),
			id: meta.node_id || "",
			role: enabled ? meta.role || "primary" : "standalone",
			public_url: meta.public_url || "",
			version: (process.env.NPM_BUILD_VERSION || pjson.version || "unknown").trim(),
			build_commit: process.env.NPM_BUILD_COMMIT || "",
			build_date: process.env.NPM_BUILD_DATE || "",
		},
		cluster: {
			enabled: enabled ? "true" : "false",
			protocol: "NPMX",
			protocol_version: "1",
		},
		system: {
			platform: process.platform,
			arch: process.arch,
			generated_at: new Date().toISOString(),
		},
	};
};

export const renderDefaultSiteTemplate = (template, context, { html = true } = {}) =>
	String(template ?? "").replace(/{{\s*([a-zA-Z0-9_.-]+)\s*}}/g, (original, name) => {
		const value = lookup(context, name);
		if (typeof value === "undefined" || value === null) return original;
		return html ? htmlEscape(value) : String(value);
	});

// The brand asset is copied from frontend/public by the production Dockerfile.
// Source-tree tests use the very same committed WebP; no remote asset requests.
const logoPaths = [
	new URL("../assets/npm-improved-logo.webp", import.meta.url),
	new URL("../../frontend/public/images/npm-improved-logo.webp", import.meta.url),
];
const brandLogo = () => {
	const file = logoPaths.find((candidate) => fs.existsSync(candidate));
	if (!file) throw new Error("NPM Improved brand asset is missing");
	return "data:image/webp;base64," + fs.readFileSync(file).toString("base64");
};

export const builtinDefaultSiteTemplate = ({ includeNode = true } = {}) => `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="robots" content="noindex, nofollow">
  <title>NPM Improved | Host not configured</title>
  <style>
    :root { color-scheme: light; --paper: #f4f8fb; --ink: #102b49; --secondary: #435c70; --line: #cbdce7; --blue: #006fc5; --teal: #007f78; }
    * { box-sizing: border-box; }
    body { margin: 0; min-height: 100vh; background: var(--paper); color: var(--ink); font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
    .route { height: 6px; display: flex; }
    .route span { flex: 1; background: var(--blue); }
    .route span:nth-child(2) { background: #13a4dd; }
    .route span:nth-child(3) { background: var(--teal); }
    main { width: min(960px, calc(100% - 48px)); margin: clamp(32px, 8vw, 96px) auto 48px; }
    header { display: flex; align-items: flex-start; padding-bottom: 32px; border-bottom: 1px solid var(--line); }
    .brand { display: block; width: min(264px, 100%); height: auto; background: #fff; border-radius: 4px; }
    .content { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr); gap: 56px; padding: 48px 0; align-items: start; }
    h1 { margin: 0 0 20px; font-size: clamp(36px, 6vw, 58px); line-height: 1.08; letter-spacing: -.045em; font-weight: 750; }
    p { margin: 0 0 16px; color: var(--secondary); font-size: 17px; line-height: 1.65; max-width: 55ch; }
    .signal { display: flex; align-items: center; gap: 12px; margin-bottom: 18px; font-size: 15px; font-weight: 650; color: var(--teal); }
    .signal::before { content: ""; display: block; width: 10px; height: 10px; background: var(--teal); border-radius: 50%; flex: 0 0 auto; }
    aside { padding-left: 24px; border-left: 3px solid var(--blue); }
    h2 { font-size: 18px; margin: 0 0 16px; }
    dl { margin: 0; display: grid; gap: 12px; }
    dt { color: var(--secondary); font-size: 13px; }
    dd { margin: 2px 0 0; color: var(--ink); font-family: ui-monospace, SFMono-Regular, Consolas, monospace; font-size: 14px; overflow-wrap: anywhere; }
    footer { border-top: 1px solid var(--line); padding-top: 20px; font-size: 13px; color: var(--secondary); }
    @media (max-width: 640px) { main { width: calc(100% - 40px); } .content { grid-template-columns: 1fr; gap: 30px; padding: 32px 0; } }
  </style>
</head>
<body>
  <div class="route" aria-hidden="true"><span></span><span></span><span></span></div>
  <main>
    <header><img class="brand" width="440" height="338" src="${brandLogo()}" alt="Nginx Proxy Manager Improved"></header>
    <div class="content">
      <section aria-labelledby="page-title">
        <div class="signal">Proxy reached</div>
        <h1 id="page-title">Host not configured.</h1>
        <p>This request reached NPM Improved, but its hostname does not match a configured proxy host.</p>
        <p>If you manage this server, sign in to the NPM Improved Control Center and configure the appropriate host.</p>
      </section>
      ${includeNode ? `<aside aria-labelledby="node-title">
        <h2 id="node-title">Serving node</h2>
        <dl>
          <div><dt>Node</dt><dd>{{node.name}}</dd></div>
          <div><dt>Hostname</dt><dd>{{node.hostname}}</dd></div>
          <div><dt>Role</dt><dd>{{node.role}}</dd></div>
          <div><dt>Version</dt><dd>{{node.version}}</dd></div>
          <div><dt>Node ID</dt><dd>{{node.id}}</dd></div>
        </dl>
      </aside>` : ""}
    </div>
    <footer>Powered by NPM Improved</footer>
  </main>
</body>
</html>
`;

// Refresh only the built-in page. Custom HTML, redirects and HTTP status modes
// remain untouched. Atomic replacement prevents partial responses during boot.
export const refreshBuiltinDefaultSite = async () => {
	const { default: settingModel } = await import("../models/setting.js");
	const row = await settingModel.query().findById("default-site");
	if (row?.value !== "congratulations") return false;
	const directory = "/data/nginx/default_www";
	const output = directory + "/index.html";
	const html = renderDefaultSiteTemplate(builtinDefaultSiteTemplate(), await getDefaultSiteTemplateContext());
	fs.mkdirSync(directory, { recursive: true, mode: 0o750 });
	const temporary = output + "." + crypto.randomUUID() + ".tmp";
	try {
		fs.writeFileSync(temporary, html, { encoding: "utf8", mode: 0o640, flag: "wx" });
		fs.renameSync(temporary, output);
	} finally {
		fs.rmSync(temporary, { force: true });
	}
	return true;
};
