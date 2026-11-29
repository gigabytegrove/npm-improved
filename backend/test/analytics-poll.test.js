import assert from "node:assert/strict";
import test from "node:test";
import { createAnalyticsPoll } from "../internal/analytics-poll.js";

test("a slow chunk cannot starve other log files across bounded polls", () => {
  let now = 0;
  const poll = createAnalyticsPoll(1500, () => now);
  const names = ["rotated", "active-a", "active-b"];
  const seen = [];
  const pending = new Map(names.map(name => [name, 1]));
  const process = name => {
    seen.push(name);
    now += 2000;
    const accepted = pending.get(name) || 0;
    pending.delete(name);
    return accepted;
  };
  assert.equal(poll(names, process), 1);
  assert.equal(poll(names, process), 1);
  assert.equal(poll(names, process), 1);
  assert.equal(poll(names, process), 0);
  assert.deepEqual(seen, ["rotated", "active-a", "active-b", "rotated"]);
});

test("the first file is attempted even if the clock advances past the budget", () => {
  let now = 0;
  const poll = createAnalyticsPoll(1000, () => (now += 2000));
  assert.equal(poll(["first", "second"], name => {
    assert.equal(name, "first");
    return 1;
  }), 1);
  assert.equal(poll(["first", "second"], name => {
    assert.equal(name, "second");
    return 1;
  }), 1);
});

test("fast polls visit every file once and recover after rotation or removal", () => {
  let now = 0;
  const poll = createAnalyticsPoll(1500, () => now);
  const seen = [];
  assert.equal(poll(["a", "b"], name => { seen.push(name); return 1; }), 2);
  assert.deepEqual(seen, ["a", "b"]);
  assert.equal(poll(["a", "b"], () => { now += 2000; return 0; }), 0);
  assert.equal(poll(["c"], name => { assert.equal(name, "c"); return 1; }), 1);
  assert.equal(poll([], () => { throw Error("must not visit empty input"); }), 0);
  assert.equal(poll(["d"], () => 1), 1);
});
