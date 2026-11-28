import assert from "node:assert/strict";
import test from "node:test";
import Database from "better-sqlite3";
import { configureAnalyticsStorage,createRetentionMaintenance,pruneAnalyticsBatch } from "../internal/analytics-storage.js";
import { exactAnalyticsPercentiles } from "../internal/proxy-analytics.js";
test("retention is delayed and bounded",()=>{
  const db=new Database(":memory:");
  try{
    configureAnalyticsStorage(db);
    db.exec("CREATE TABLE analytics_event(id INTEGER PRIMARY KEY,occurred_at INTEGER,duration_ms REAL); CREATE INDEX analytics_event_time ON analytics_event(occurred_at)");
    let now=1700000000000;
    const insert=db.prepare("INSERT INTO analytics_event VALUES(?,?,?)");
    db.transaction(()=>{for(let i=1;i<=12001;i++)insert.run(i,i<=12000?now/1000-87400:now/1000,i);})();
    const maintain=createRetentionMaintenance([{table:"analytics_event",column:"occurred_at",days:1}],()=>now);
    const count=()=>db.prepare("SELECT COUNT(*) AS n FROM analytics_event").get().n;
    maintain(db);assert.equal(count(),12001);
    now+=300000;maintain(db);assert.equal(count(),7001);
    now+=10000;maintain(db);assert.equal(count(),2001);
    now+=10000;maintain(db);assert.equal(count(),1);
    assert.equal(db.prepare("SELECT id FROM analytics_event").get().id,12001);
    assert.equal(db.pragma("cache_size",{simple:true}),-8192);
    assert.throws(()=>pruneAnalyticsBatch(db,"bad","occurred_at",0),RangeError);
  }finally{db.close();}
});
test("percentiles preserve nearest rank and null handling",()=>{
  const db=new Database(":memory:");
  try{
    db.exec("CREATE TABLE analytics_event(duration_ms REAL,host_id INTEGER)");
    const insert=db.prepare("INSERT INTO analytics_event VALUES(?,?)");
    for(let i=1;i<=100;i++)insert.run(i,1);
    insert.run(null,1);insert.run(10000,2);
    assert.deepEqual(exactAnalyticsPercentiles(db,"host_id=?",[1],100),{p50:50,p95:95,p99:99});
    assert.deepEqual(exactAnalyticsPercentiles(db,"host_id=?",[3],0),{p50:null,p95:null,p99:null});
  }finally{db.close();}
});
