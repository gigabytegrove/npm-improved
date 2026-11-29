// Private CLI used by the embedded updater while application services are stopped.
// Reuse the existing Knex connection and drivers; no database server or client
// executable is installed. Only NPMi-owned tables are ever restored.
import fs from "node:fs";
import crypto from "node:crypto";
import v8 from "node:v8";
import { pathToFileURL } from "node:url";
import db from "/app/db.js";
import { configGet, getDatabaseRuntime, isMysql, isPostgres, isSqlite } from "/app/lib/config.js";

const tables = [
  "user", "user_permission", "auth", "setting", "access_list",
  "access_list_auth", "access_list_client", "certificate", "proxy_host",
  "redirection_host", "dead_host", "stream", "config_revision", "audit_log",
  "shared_runtime",
];
const engine = () => isSqlite() ? "sqlite" : isMysql() ? "mysql" : isPostgres() ? "postgres" : "unknown";
const digest = (data) => crypto.createHash("sha256").update(data).digest("hex");
const connection = () => digest(JSON.stringify(configGet("database")));
const migrationFiles = () => fs.readdirSync("/app/migrations").filter(name => name.endsWith(".js")).sort();
const schema = () => digest(JSON.stringify(migrationFiles().map(name => [name, digest(fs.readFileSync("/app/migrations/" + name))])));
const normalize = row => Object.fromEntries(Object.entries(row).map(([key, value]) =>
  [key, value !== null && typeof value === "object" && !(value instanceof Date) && !Buffer.isBuffer(value)
    ? JSON.stringify(value) : value]));
async function validate(trx, expected) {
  if (engine() !== expected || !["mysql", "postgres"].includes(expected) || getDatabaseRuntime().shared) {
    throw Error("External recovery requires the active, non-shared database engine.");
  }
  const names = (await trx("migrations").select("name")).map(row => row.name).sort();
  if (JSON.stringify(names) !== JSON.stringify(migrationFiles())) {
    throw Error("Database migration history differs from this image; automatic external database recovery is not safe.");
  }
  const locks = await trx("migrations_lock").select("is_locked");
  if (locks.length !== 1 || Number(locks[0].is_locked) !== 0) throw Error("Database migration lock is active or invalid.");
  if (expected === "mysql") {
    const [rows] = await trx.raw("SELECT TABLE_NAME AS name, ENGINE AS engine FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE()");
    if (tables.some(name => !rows.some(row => row.name === name && String(row.engine).toLowerCase() === "innodb"))) {
      throw Error("External MySQL recovery requires transactional InnoDB application tables.");
    }
  }
  for (const name of tables) if (!(await trx.schema.hasTable(name))) throw Error("Missing NPMi database table: " + name);
}
function readSnapshot(filename, expected) {
  const snap = v8.deserialize(fs.readFileSync(filename));
  if (snap.format !== 1 || snap.engine !== expected || snap.schema !== schema() ||
      snap.connection !== connection() || !snap.rows ||
      JSON.stringify(Object.keys(snap.rows)) !== JSON.stringify(tables) ||
      tables.some(name => !Array.isArray(snap.rows[name]))) {
    throw Error("Recovery snapshot does not match this database and migration schema.");
  }
  return snap;
}
async function main() {
  const [action, expected, filename, sourceSchema, sourceConnection] = process.argv.slice(2);
  if (sourceSchema && sourceSchema !== schema()) throw Error("Source migration files differ from the candidate.");
  if (sourceConnection && sourceConnection !== connection()) throw Error("Source database connection differs from the candidate.");
  if (action === "inspect" && expected === "sqlite") {
    if (engine() !== "sqlite") throw Error("Active database engine differs from the authenticated request.");
    const filename = configGet("database").knex.connection.filename;
    const resolved = fs.realpathSync(filename);
    if (!resolved.startsWith("/data/") || !fs.statSync(resolved).isFile()) throw Error("SQLite database must reside in the persistent data mount.");
    return;
  }
  if (!["inspect", "capture", "verify", "restore"].includes(action)) throw Error("Invalid database recovery action.");
  if (action !== "inspect" && !filename) throw Error("Recovery snapshot path required.");
  const client = db();
  // Both supported engines provide repeatable-read transactions. NPMi's
  // application services are already quiesced for capture and restoration.
  await client.transaction(async trx => {
    await validate(trx, expected);
    if (action === "inspect") return;
    if (action === "capture") {
      const rows = {};
      for (const name of tables) rows[name] = await trx(name).select("*");
      const data = v8.serialize({format: 1, engine: expected, schema: schema(), connection: connection(), rows});
      const temporary = filename + ".tmp";
      const fd = fs.openSync(temporary, "wx", 0o600);
      try { fs.writeFileSync(fd, data); fs.fsyncSync(fd); } finally { fs.closeSync(fd); }
      fs.renameSync(temporary, filename);
      const parent = fs.openSync(new URL(".", pathToFileURL(filename)), "r");
      try { fs.fsyncSync(parent); } finally { fs.closeSync(parent); }
      return;
    }
    const snap = readSnapshot(filename, expected);
    if (action === "verify") return;
    // Restore only after candidate shutdown. Preserve auto-increment high
    // water marks: gaps are safe; resetting them can reuse existing IDs.
    for (const name of [...tables].reverse()) await trx(name).del();
    for (const name of tables) {
      for (let offset = 0; offset < snap.rows[name].length; offset += 100) {
        await trx(name).insert(snap.rows[name].slice(offset, offset + 100).map(normalize));
      }
      const count = await trx(name).count({count: "*"}).first();
      if (Number(count.count) !== snap.rows[name].length) throw Error("External database restore count mismatch: " + name);
    }
  }, {isolationLevel: "repeatable read"});
}
if (process.argv[1] === "-" || import.meta.url === pathToFileURL(process.argv[1] || "").href) {
try {
  await main();
} catch (error) {
  // Database driver errors may contain connection credentials or row data.
  console.error("NPMi database recovery failed (" + (error.code || error.name || "error") + ").", error instanceof Error && !error.code ? error.message : "");
  process.exitCode = 1;
} finally {
  await db().destroy();
}
}
