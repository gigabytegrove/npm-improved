import test from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
test("critical proxy-addr fix is present in Express dependency tree", () => {
 const expressRequire=createRequire(require.resolve("express/package.json"));
 assert.equal(expressRequire("proxy-addr/package.json").version,"2.0.8");
});
test("body-parser has the audited fixed release", () => {
 assert.equal(require("body-parser/package.json").version,"2.4.0");
});
