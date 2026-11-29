import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";

test("Node Analytics Center aggregates local hosts, filters, timestamps and safe CSV", async () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "npmi-node-center-"));
  process.env.NPM_ANALYTICS_LOG_DIR = path.join(root, "logs");
  process.env.NPM_ANALYTICS_DB = path.join(root, "analytics.sqlite");
  fs.mkdirSync(process.env.NPM_ANALYTICS_LOG_DIR);
  const collector = await import("../internal/proxy-analytics.js?node-center=" + Date.now());
  // The analytics module resolves the common collector connection in this process.
  // Tests run in isolated Node test workers.
  const { getNodeAnalytics, getNodeAnalyticsRequests, parseNodeFilters, exportNodeAnalyticsCsv, getNodeDimension } =
    await import("../internal/node-analytics.js");

  const now = new Date(Date.now() - 15000).toISOString();
  const logLine = (status, bytes, pathValue) => JSON.stringify({
    time: now, domain: "example.test", method: "GET", path: pathValue,
    protocol: "HTTP/2.0", status: String(status), bytes_sent: String(bytes),
    request_length: "42", request_time: "0.120", upstream_time: "0.080",
    upstream_status: "200", user_agent: "Mozilla/5.0",
    client_ip: "203.0.113.27", peer_ip: "172.18.0.1",
    request_id: "a".repeat(32), connection_id: "87",
    connection_requests: "2", epoch: String(Date.now()/1000),
    scheme: "https", tls: "TLSv1.3", blocked_ip: "0", blocked_ua: "0",
  }) + "\n";
  fs.writeFileSync(path.join(process.env.NPM_ANALYTICS_LOG_DIR, "proxy-host-1_analytics.log"),
    logLine(200, 500, "/a?password=secret") + logLine(503, 100, "/b"));
  fs.writeFileSync(path.join(process.env.NPM_ANALYTICS_LOG_DIR, "proxy-host-2_analytics.log"),
    logLine(404, 50, "/c"));
  try {
    // The production collector deliberately returns after a 1.5-second
    // polling budget. Cold SQLite initialization and CPU contention can
    // exhaust the first pass, especially under ARM64 emulation. Verify
    // eventual complete ingestion rather than a wall-clock race.
    let collected = 0;
    for (let pass = 1; pass <= 12 && collected < 3; pass++) {
      const started = Date.now();
      const count = collector.ingestAnalyticsLogs();
      collected += count;
      console.info(`Node analytics ingestion pass ${pass}: ${count} accepted, ${Date.now() - started} ms`);
      assert.ok(collected <= 3, "Ingestion must not duplicate requests");
    }
    assert.equal(collected, 3, "All three requests must be ingested within twelve bounded polls");
    const storage = collector.getAnalyticsDatabase();
    assert.equal(storage.prepare("SELECT COUNT(*) AS n FROM analytics_event").get().n, 3);
    for (const name of ["proxy-host-1_analytics.log", "proxy-host-2_analytics.log"]) {
      const fileSize = fs.statSync(path.join(process.env.NPM_ANALYTICS_LOG_DIR, name)).size;
      const cursor = storage.prepare("SELECT position FROM analytics_cursor WHERE file_name=?").get(name);
      assert.equal(cursor?.position, fileSize, `All bytes must be checkpointed for ${name}`);
    }
    assert.equal(collector.ingestAnalyticsLogs(), 0);
    assert.equal(storage.prepare("SELECT COUNT(*) AS n FROM analytics_event").get().n, 3);
    const all = getNodeAnalytics({ hours: 24 });
    assert.equal(all.requests, 3);
    assert.equal(all.bytes_out, 650);
    assert.equal(all.bytes_in, 126);
    assert.equal(all.active_hosts, 2);
    assert.equal(all.unique_ips, 1);
    assert.equal(all.ips[0].ip, "203.0.113.27");
    assert.equal(all.user_agents[0].label, "Mozilla/5.0");
    const ips = getNodeDimension("ips", { hours: 24 }, { limit: 1, offset: 0 });
    assert.equal(ips.total, 1);
    assert.equal(ips.entries[0].value, "203.0.113.27");
    assert.equal(ips.entries[0].requests, 3);
    assert.equal(ips.entries[0].routes, 2);
    assert.equal(ips.entries[0].errors, 2);
    assert.equal(getNodeDimension("ips", { hours: 24 }, { search: "113.27" }).total, 1);
    assert.equal(getNodeDimension("ips", { hours: 24 }, { search: "198.51.100" }).total, 0);
    assert.equal(getNodeDimension("ips", { hours: 24, hostId: 1 }).entries[0].requests, 2);
    assert.equal(getNodeDimension("user-agents", { hours: 24 }).entries[0].value, "Mozilla/5.0");
    assert.equal(getNodeDimension("user-agents", { hours: 24 }, { search: "%5" }).total, 0);
    assert.equal(getNodeDimension("user-agents", { hours: 24 }, { search: "Mozilla" }).total, 1);
    assert.equal(getNodeDimension("ips", { hours: 2160 }).raw_unavailable, true);
    assert.throws(() => getNodeDimension("made-up", { hours: 24 }), RangeError);
    assert.throws(() => getNodeDimension("ips", { hours: 24 }, { limit: 999 }), RangeError);
    assert.throws(() => getNodeDimension("ips", { hours: 24 }, { offset: -1 }), RangeError);
    assert.equal(all.status["2xx"], 1);
    assert.equal(all.status["4xx"], 1);
    assert.equal(all.status["5xx"], 1);
    assert.equal(all.latency_ms.p95, 120);
    assert.equal(all.hosts.length, 2);
    assert.equal(all.timeline.reduce((n,x) => n+x.requests,0),3);
    assert.equal(all.paths.find((x)=>x.label === "/a")?.requests, 1);
    assert.equal(getNodeAnalytics({ hours: 24, hostId: 1 }).requests, 2);
    const filtered = getNodeAnalytics({ hours: 24, statusClass: "5xx" });
    assert.equal(filtered.requests, 1);
    assert.equal(filtered.hosts.length, 1);
    const events = getNodeAnalyticsRequests({ hours: 24, hostId: 1 }, 50, 0);
    assert.equal(events.total,2);
    assert.equal(events.entries.length,2);
    assert.equal(events.entries[0].client_ip, "203.0.113.27");
    assert.equal(events.entries[0].connection_id, "87");
    assert.equal(getNodeAnalyticsRequests({ hours: 24, ip: "203.0.113.27" }).total, 3);
    assert.equal(getNodeAnalyticsRequests({ hours: 24, userAgent: "Not a UA" }).total, 0);
    assert.equal(getNodeAnalyticsRequests({ hours: 24, connection_id: "87" }).total, 3);
    assert.equal(getNodeAnalyticsRequests({ hours: 24, hostId: 1, path: "/a" }).total, 1);
    assert.throws(() => getNodeAnalyticsRequests({ hours: 24, hostId: 1, path: "/a?password=secret" }), RangeError);
    assert.ok(exportNodeAnalyticsCsv({ hours: 24, hostId: 1, path: "/a" }).csv.includes("/a"));
    assert.ok(!exportNodeAnalyticsCsv({ hours: 24, hostId: 1, path: "/a" }).csv.includes("/b"));
    const csv = exportNodeAnalyticsCsv({ hours: 24 }).csv;
    assert.ok(csv.includes("/a"));
    assert.ok(csv.includes("203.0.113.27"));
    assert.ok(csv.includes("Mozilla/5.0"));
    assert.ok(!csv.includes("password=secret"));
    assert.deepEqual(parseNodeFilters({ hours: "24", host_id: "2", status_class:"4xx" }), {
      hours: 24,hostId: 2,statusClass:"4xx",
    });
    assert.throws(() => getNodeAnalytics({ hours: 9 }), RangeError);
    assert.throws(() => getNodeAnalyticsRequests({ hours: 24 }, 1000), RangeError);
    assert.throws(() => getNodeAnalytics({ hours: 24, statusClass: "900" }), RangeError);
  } finally {
    delete process.env.NPM_ANALYTICS_DB;
    delete process.env.NPM_ANALYTICS_LOG_DIR;
    fs.rmSync(root, { recursive:true, force:true });
  }
});
