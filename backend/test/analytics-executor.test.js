import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";

test("worker reports from existing storage, validates operations and returns concurrent queries",async()=>{
  const root=fs.mkdtempSync(path.join(os.tmpdir(),"npmi-analytics-worker-"));
  process.env.NPM_ANALYTICS_DB=path.join(root,"analytics.sqlite");
  process.env.NPM_ANALYTICS_LOG_DIR=root;
  process.env.NPM_ANALYTICS_ENABLED="false";
  const {getAnalyticsDatabase}=await import("../internal/proxy-analytics.js");
  const {runAnalytics,stopAnalyticsWorker}=await import("../internal/analytics-executor.js");
  const db=getAnalyticsDatabase();
  try{
    const now=Math.floor(Date.now()/1000);
    db.prepare("INSERT INTO analytics_event(host_id,occurred_at,domain,method,path,protocol,status,bytes_out,upstream_status,device,duration_ms) VALUES(?,?,?,?,?,?,?,?,?,?,?)")
      .run(7,now,"example.test","GET","/","HTTP/2.0",200,100,"200","desktop",42);
    db.prepare("INSERT INTO analytics_hour(host_id,bucket,status_band,requests,bytes_out) VALUES(?,?,?,?,?)")
      .run(7,Math.floor(now/3600)*3600,"2xx",1,100);
    const [report,selector]=await Promise.all([runAnalytics("getHostAnalytics",7,24),runAnalytics("getAnalyticsHostSelector")]);
    assert.equal(report.requests,1);
    assert.equal(report.latency_ms.p99,42);
    assert.equal(selector[0].host_id,7);
    assert.equal(selector[0].requests,1);
    await assert.rejects(runAnalytics("unknown"),RangeError);
    await assert.rejects(runAnalytics("getHostAnalytics",7,-1),RangeError);
    assert.equal((await runAnalytics("getHostAnalytics",7,24)).requests,1);
  }finally{
    await stopAnalyticsWorker();db.close();
    fs.rmSync(root,{recursive:true,force:true});
    delete process.env.NPM_ANALYTICS_DB;delete process.env.NPM_ANALYTICS_LOG_DIR;delete process.env.NPM_ANALYTICS_ENABLED;
  }
});
