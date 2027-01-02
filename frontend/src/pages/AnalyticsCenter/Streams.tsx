import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { getNodeStreamSessions } from "src/api/backend";
import { Link } from "react-router-dom";
import { SummaryCard, formatNumber, formatBytes, formatMs, useAnalyticsPage } from "./Shared";

export default function StreamsPage() {
  const {data} = useAnalyticsPage();
  const [ip,setIp]=useState("");
  const [streamId,setStreamId]=useState<number|null>(null);
  const [offset,setOffset]=useState(0);
  const rawAvailable=data.hours<=data.retainedRawDays*24;
  const history=useQuery({
    queryKey:["stream-history",data.hours,streamId,ip,offset],
    queryFn:()=>getNodeStreamSessions(data.hours,streamId,ip.trim(),offset),
    enabled:rawAvailable,
  });
  return (
    <section aria-label="Streams analytics" className="npmi-center-page">
      <>
          <div className="alert alert-info">{data.streamTraffic.limitations}</div>
          <div className="row row-cards mb-3">
            <SummaryCard label="Stream sessions" value={formatNumber(data.streamTraffic.sessions)} sub="TCP and UDP sessions, not HTTP requests"/>
            <SummaryCard label="Sent by node" value={formatBytes(data.streamTraffic.bytesSent)} sub="Stream network bytes sent"/>
            <SummaryCard label="Received by node" value={formatBytes(data.streamTraffic.bytesReceived)} sub="Stream network bytes received"/>
            <SummaryCard label="TCP / UDP" value={`${formatNumber(data.streamTraffic.tcp)} / ${formatNumber(data.streamTraffic.udp)}`} sub="Completed stream sessions"/>
          </div>
          <div className="card">
            <div className="card-header"><h3 className="card-title">Layer 4 traffic by configured stream</h3></div>
            <div className="table-responsive"><table className="table card-table">
              <thead><tr><th>Stream</th><th>Protocol</th><th className="text-end">Sessions</th><th className="text-end">Sent</th><th className="text-end">Received</th></tr></thead>
              <tbody>
                {data.streamTraffic.streams.map((stream) => <tr key={`${stream.streamId}-${stream.protocol}`}>
                  <td>{stream.streamId === 0 ? "Unclassified / fallback stream" : <Link to="/nginx/stream">
                    {stream.incomingPort ? `Port ${stream.incomingPort}` : `Stream #${stream.streamId}`}
                  </Link>}</td>
                  <td>{stream.protocol}</td>
                  <td className="text-end">{formatNumber(stream.sessions)}</td>
                  <td className="text-end">{formatBytes(stream.bytesSent)}</td>
                  <td className="text-end">{formatBytes(stream.bytesReceived)}</td>
                </tr>)}
                {!data.streamTraffic.streams.length ? <tr><td colSpan={5} className="text-secondary">No stream sessions recorded in this period.</td></tr> : null}
              </tbody>
            </table></div>
          </div>
          <div className="card mt-3">
            <div className="card-header"><h3 className="card-title">TCP / UDP connection history</h3></div>
            <div className="card-body">
              <div className="row g-3">
                <div className="col-md-6"><label className="form-label" htmlFor="stream-source-ip">Source IP</label>
                  <input id="stream-source-ip" className="form-control" value={ip} onChange={e=>{setIp(e.target.value);setOffset(0);}} /></div>
                <div className="col-md-6"><label className="form-label" htmlFor="stream-source-id">Stream</label>
                  <select id="stream-source-id" className="form-select" value={streamId??""} onChange={e=>{setStreamId(e.target.value===""?null:Number(e.target.value));setOffset(0);}}>
                    <option value="">All streams</option>
                    {Array.from(new Set(data.streamTraffic.streams.map(s=>s.streamId))).map(id=><option key={id} value={id}>{id===0?"Fallback stream":"Stream #"+id}</option>)}
                  </select></div>
              </div>
              {!rawAvailable?<p className="text-secondary mt-3">Individual sessions are outside raw retention. Select a shorter reporting period.</p>:null}
              {rawAvailable && history.error?<div role="alert" className="alert alert-danger mt-3">{history.error.message}</div>:null}
              {rawAvailable && history.isPending?<p role="status" className="text-secondary mt-3">Loading completed sessions…</p>:null}
            </div>
            {rawAvailable && history.data ? <>
              <div className="table-responsive"><table className="table card-table">
                <thead><tr><th>Completed</th><th>Client IP / port</th><th>Stream / destination</th><th>Protocol</th><th>Status</th><th>Duration</th><th>Sent</th><th>Received</th></tr></thead>
                <tbody>{history.data.entries.map(row=><tr key={row.id}>
                  <td>{new Date(row.at).toLocaleString()}</td>
                  <td>{row.clientIp??"Not recorded"}{row.clientPort?" · "+row.clientPort:""}</td>
                  <td>#{row.streamId}{row.listenPort?" · Port "+row.listenPort:""}<div className="text-secondary small text-break">{row.upstreamAddr}</div></td>
                  <td>{row.protocol}</td><td>{row.status}</td><td>{formatMs(row.durationMs)}</td>
                  <td>{formatBytes(row.bytesSent)}</td><td>{formatBytes(row.bytesReceived)}</td>
                </tr>)}{!history.data.entries.length?<tr><td colSpan={8}>No matching retained sessions.</td></tr>:null}</tbody>
              </table></div>
              <div className="card-footer d-flex justify-content-between align-items-center">
                <span>{formatNumber(history.data.total)} matching sessions</span>
                <div className="btn-group">
                  <button type="button" className="btn btn-sm btn-outline-secondary" disabled={offset===0} onClick={()=>setOffset(Math.max(0,offset-50))}>Previous</button>
                  <button type="button" className="btn btn-sm btn-outline-secondary" disabled={offset+50>=history.data.total||offset>=10000} onClick={()=>setOffset(offset+50)}>Next</button>
                </div>
              </div>
            </>:null}
          </div>
        </>
    </section>
  );
}
