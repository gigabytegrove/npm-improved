import { parentPort } from "node:worker_threads";
import { startAnalyticsCollector,getHostAnalytics,getHostRequests,exportHostAnalyticsCsv } from "./proxy-analytics.js";
import { getNodeAnalytics,getNodeAnalyticsRequests,getNodeDimension,exportNodeAnalyticsCsv,getAnalyticsHostSelector } from "./node-analytics.js";
import { startStreamCollector,getNodeStreamAnalytics } from "./stream-analytics.js";
import { getNodeProfile } from "./analytics-profiles.js";
import { getHostTrafficIntelligence } from "./host-traffic-intelligence.js";
const operations=Object.freeze({getHostAnalytics,getHostRequests,exportHostAnalyticsCsv,getNodeAnalytics,getNodeAnalyticsRequests,getNodeDimension,exportNodeAnalyticsCsv,getAnalyticsHostSelector,getNodeStreamAnalytics,getNodeProfile,getHostTrafficIntelligence});
const cache=new Map();
const MAX_BYTES=2097152;
let bytes=0;
const ttl=new Map([["getNodeAnalytics",25000],["getHostAnalytics",25000],["getAnalyticsHostSelector",120000],["getNodeStreamAnalytics",25000]]);
function remove(key){const item=cache.get(key);if(item){bytes-=item.size;cache.delete(key);}}
function execute(operation,args){
  if(!Object.hasOwn(operations,operation)) throw new RangeError("Unknown analytics operation");
  const duration=ttl.get(operation);
  if(!duration)return operations[operation](...args);
  const key=JSON.stringify([operation,args]),now=Date.now();
  for(const [k,item] of cache)if(now>=item.expires)remove(k);
  const hit=cache.get(key);
  if(hit){cache.delete(key);cache.set(key,hit);return hit.value;}
  const value=operations[operation](...args),size=Buffer.byteLength(JSON.stringify(value));
  if(size<=MAX_BYTES){
    while(cache.size>=16||bytes+size>MAX_BYTES)remove(cache.keys().next().value);
    cache.set(key,{value,size,expires:Date.now()+duration});bytes+=size;
  }
  return value;
}
startAnalyticsCollector({upgradeConfigs:false});
startStreamCollector();
parentPort.on("message",({id,operation,args})=>{
  try{parentPort.postMessage({id,value:execute(operation,args)});}
  catch(error){parentPort.postMessage({id,error:{name:error.name,message:error.message,code:error.code}});}
});
