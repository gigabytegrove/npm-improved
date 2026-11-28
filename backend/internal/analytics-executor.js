import { Worker } from "node:worker_threads";
import { global as logger } from "../logger.js";
let worker,active,sequence=0;
const queue=[];
const unavailable=message=>Object.assign(new Error(message),{status:503,public:true});
function fail(instance,error){
  if(worker!==instance)return;
  worker=undefined;logger.warn(`Analytics worker unavailable: ${error.message}`);
  if(active){active.reject(unavailable("Analytics worker unavailable"));active=undefined;}
  for(const job of queue.splice(0)){clearTimeout(job.timer);job.reject(unavailable("Analytics worker unavailable"));}
  // Restart collection automatically even when nobody opens the dashboard.
  setTimeout(()=>{try{startAnalyticsWorker();}catch(err){logger.warn(`Analytics restart failed: ${err.message}`);}},10000).unref();
}
export function startAnalyticsWorker(){
  if(worker)return;
  const instance=new Worker(new URL("./analytics-worker.js",import.meta.url));
  worker=instance;
  instance.on("message",message=>{
    if(instance!==worker||!active||message.id!==active.id)return;
    const job=active;active=undefined;
    if(message.error){
      const e=message.error.name==="RangeError"
        ?Object.assign(new RangeError(message.error.message),{status:400,public:true})
        :Object.assign(new Error(message.error.message),{code:message.error.code});
      job.reject(e);
    }else job.resolve(message.value);
    dispatch();
    if(!active && !queue.length) instance.unref();
  });
  instance.on("error",error=>fail(instance,error));
  instance.on("exit",code=>fail(instance,new Error(`Worker exited (${code})`)));
  instance.unref();
}
function dispatch(){
  if(active||!queue.length||!worker)return;
  active=queue.shift();clearTimeout(active.timer);worker.ref();
  try{worker.postMessage({id:active.id,operation:active.operation,args:active.args});}
  catch(error){const job=active;active=undefined;job.reject(error);dispatch();if(!active && !queue.length)worker?.unref();}
}
export function runAnalytics(operation,...args){
  if(queue.length>=8)return Promise.reject(unavailable("Analytics is busy; retry shortly"));
  try{startAnalyticsWorker();}catch(error){return Promise.reject(error);}
  return new Promise((resolve,reject)=>{
    const job={id:++sequence,operation,args,resolve,reject};
    job.timer=setTimeout(()=>{
      const index=queue.indexOf(job);
      if(index>=0){queue.splice(index,1);reject(unavailable("Analytics queue timed out; retry shortly"));}
    },30000);
    job.timer.unref();queue.push(job);dispatch();
  });
}

// Used after the test has drained its requests; intentional exit does not restart collection.
export async function stopAnalyticsWorker(){
  const instance=worker;
  worker=undefined;
  if(active){active.reject(unavailable("Analytics worker stopped"));active=undefined;}
  for(const job of queue.splice(0)){clearTimeout(job.timer);job.reject(unavailable("Analytics worker stopped"));}
  if(instance) await instance.terminate();
}
