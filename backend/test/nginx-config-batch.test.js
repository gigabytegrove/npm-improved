import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import assert from "node:assert/strict";
import test from "node:test";
import { applyConfigBatch } from "../lib/nginx-config-batch.js";
for (const scenario of ["unchanged", "changed", "invalid", "reload failure", "render failure"]) {
  test(scenario, async t => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), "npmi-batch-test-"));
    t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
    let validations = 0, reloads = 0;
    const entries = Array.from({length: 34}, (_, i) => {
      const livePath = path.join(dir, `${i}.conf`);
      fs.writeFileSync(livePath, "old");
      return { livePath, renderCandidate: async candidate => {
        if (scenario === "render failure" && i === 20) throw new Error("render");
        fs.writeFileSync(candidate, scenario === "unchanged" ? "old" : "new");
      }};
    });
    const run = () => applyConfigBatch({entries, validate: async () => {
      validations++; if (scenario === "invalid") throw new Error("invalid");
    }, reload: async () => { reloads++; if (scenario === "reload failure" && reloads === 1) throw new Error("reload"); }});
    if (["changed", "unchanged"].includes(scenario)) assert.equal((await run()).changed, scenario === "changed" ? 34 : 0);
    else await assert.rejects(run());
    assert.equal(reloads, scenario === "changed" ? 1 : scenario === "reload failure" ? 2 : 0);
    for (const e of entries) assert.equal(fs.readFileSync(e.livePath,"utf8"), scenario === "changed" ? "new" : "old");
    assert.equal(fs.readdirSync(dir).length, 34);
  });
}
