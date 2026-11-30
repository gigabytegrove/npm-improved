import fs from "node:fs";
import path from "node:path";

const read = (file) => {
  try {
    if (!fs.lstatSync(file).isFile()) throw new Error(`Not a regular file: ${file}`);
    return fs.readFileSync(file);
  } catch (err) { if (err.code === "ENOENT") return null; throw err; }
};
const equal = (a, b) => a === null ? b === null : b !== null && a.equals(b);

// Render before modifying live paths; keep original inodes until activation.
export async function applyConfigBatch({ entries, validate, reload, log = () => {} }) {
  const staged = [], installed = [];
  let activationAttempted = false, retainBackups = false;
  try {
    if (new Set(entries.map(e => e.livePath)).size !== entries.length) throw new Error("Duplicate config path");
    for (const entry of entries) {
      fs.mkdirSync(path.dirname(entry.livePath), { recursive: true });
      const dir = fs.mkdtempSync(path.join(path.dirname(entry.livePath), ".npmi-batch-"));
      const item = { ...entry, dir, candidate: path.join(dir, "candidate"), backup: path.join(dir, "previous"), before: read(entry.livePath) };
      staged.push(item);
      await entry.renderCandidate(item.candidate);
      item.after = read(item.candidate);
      if (item.after === null) throw new Error(`Missing candidate: ${entry.livePath}`);
    }
    const changed = staged.filter(item => !equal(item.before, item.after));
    if (!changed.length) return { changed: 0, changedPaths: [] };
    for (const item of staged) {
      if (!equal(read(item.livePath), item.before)) throw new Error(`Concurrent config change: ${item.livePath}`);
    }
    for (const item of changed) {
      if (item.before !== null) fs.linkSync(item.livePath, item.backup);
      fs.renameSync(item.candidate, item.livePath);
      installed.push(item);
    }
    await validate();
    activationAttempted = true;
    await reload();
    return { changed: installed.length, changedPaths: installed.map(item => item.livePath) };
  } catch (err) {
    const failures = [];
    for (const item of installed.reverse()) {
      try {
        if (!equal(read(item.livePath), item.after)) throw new Error(`Concurrent config change: ${item.livePath}`);
        if (item.before === null) fs.unlinkSync(item.livePath);
        else fs.renameSync(item.backup, item.livePath);
      } catch (restoreErr) { failures.push(restoreErr); log(`Rollback failed; backup retained at ${item.dir}: ${restoreErr.message}`); }
    }
    if (activationAttempted && !failures.length) {
      try { await validate(); await reload(); }
      catch (restoreErr) { failures.push(restoreErr); }
    }
    if (failures.length) { retainBackups = true; throw new AggregateError([err, ...failures], "Configuration batch rollback failed"); }
    throw err;
  } finally {
    if (!retainBackups) for (const item of staged) fs.rmSync(item.dir, { recursive: true, force: true });
  }
}
