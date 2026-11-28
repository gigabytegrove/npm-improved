import fs from "node:fs";
import path from "node:path";
import { global as logger } from "../logger.js";
const BATCH = 5000;
const START_DELAY = 300000;
const RETRY = 3600000;
const TABLES = new Map([["analytics_event","occurred_at"],["analytics_hour","bucket"],["analytics_stream_event","occurred_at"],["analytics_stream_hour","bucket"]]);
export function configureAnalyticsStorage(db) {
  db.pragma("cache_size = -8192");
  db.pragma("temp_store = FILE");
  db.pragma("cache_spill = ON");
  db.pragma("mmap_size = 0");
  db.pragma("wal_autocheckpoint = 1000");
  db.pragma("journal_size_limit = 16777216");
}
export function pruneAnalyticsBatch(db,table,column,cutoff,limit=BATCH) {
  if (TABLES.get(table)!==column || !Number.isSafeInteger(cutoff) ||
    !Number.isSafeInteger(limit) || limit<1 || limit>BATCH) throw new RangeError("Invalid retention batch");
  return db.prepare(`DELETE FROM ${table} WHERE rowid IN (
    SELECT rowid FROM ${table} WHERE ${column} < ? ORDER BY ${column} LIMIT ?
  )`).run(cutoff,limit).changes;
}
// Do not build a multi-GB index on the startup path or when disk space is tight.
function ensureTimeIndex(db) {
  if (db.prepare("SELECT 1 FROM sqlite_master WHERE type='index' AND name='analytics_event_time'").get()) return true;
  if (db.name!==":memory:") {
    const stat=fs.statfsSync(path.dirname(db.name),{bigint:true});
    if(stat.bavail*stat.bsize < fs.statSync(db.name,{bigint:true}).size+268435456n) return false;
  }
  db.exec("CREATE INDEX IF NOT EXISTS analytics_event_time ON analytics_event(occurred_at)");
  return true;
}
export function createRetentionMaintenance(tables,clock=Date.now) {
  const due=new Map(tables.map(({table})=>[table,clock()+START_DELAY]));
  // Fallback scans at most 5,000 rowids per pass if there is no room to build the index.
  let cursor=0;
  let retryIndexAt=0;
  return db=>{
    const now=clock();
    for(const {table,column,days} of tables) {
      if(now<due.get(table)) continue;
      const cutoff=Math.floor(now/1000)-days*86400;
      if(table==="analytics_event") {
        let indexed=Boolean(db.prepare("SELECT 1 FROM sqlite_master WHERE type='index' AND name='analytics_event_time'").get());
        if(!indexed && now>=retryIndexAt) {
          retryIndexAt=now+RETRY;
          try { indexed=ensureTimeIndex(db); }
          catch(error) { logger.warn(`Analytics time index deferred: ${error.message}`); }
        }
        if(!indexed) {
          const end=db.prepare("SELECT MAX(id) AS id FROM (SELECT id FROM analytics_event WHERE id>? ORDER BY id LIMIT 5000)").get(cursor).id;
          if(end===null) {cursor=0;due.set(table,now+RETRY);continue;}
          db.prepare("DELETE FROM analytics_event WHERE id>? AND id<=? AND occurred_at<?").run(cursor,end,cutoff);
          cursor=end;due.set(table,now+10000);continue;
        }
      }
      const changed=pruneAnalyticsBatch(db,table,column,cutoff);
      due.set(table,now+(changed===BATCH?10000:RETRY));
    }
  };
}
