import * as api from "./base";

export type NodeHours = 1 | 24 | 168 | 720 | 2160;
export type HttpStatusClass = "2xx" | "3xx" | "4xx" | "5xx";
export interface NodeFilters {
  hours: NodeHours;
  hostId?: number | null;
  statusClass?: HttpStatusClass | null;
  ip?: string | null;
  userAgent?: string | null;
  bot?: string | null;
  path?: string | null;
  connectionId?: string | null;
}
export interface NodeBreakdown {
  label: string;
  requests: number;
  bytesOut: number;
}
export interface NodeHost {
  hostId: number;
  requests: number;
  bytesOut: number;
  bytesIn: number;
  errors: number;
  domains: string[];
  kind: "proxy" | "redirection" | "dead" | "default" | "fallback";
  routeId: number | null;
  configured: boolean;
  enabled: boolean | null;
}
export interface NodeReport {
  scope: "local-node";
  node: { hostname: string | null; name: string; id: string | null; role: string; version: string | null };
  hours: NodeHours;
  filters: { hostId: number | null; statusClass: HttpStatusClass | null };
  accuracy: "raw-events" | "hourly-rollup";
  granularity: "minute" | "hour" | "day";
  retainedRawDays: number;
  retainedRollupDays: number;
  requests: number;
  bytesOut: number;
  bytesIn: number;
  status: Record<string, number>;
  activeHosts: number;
  uniqueIps: number | null;
  blockedRequests: number | null;
  ips: Array<{ ip: string; requests: number; bytesOut: number; errors: number; firstSeen: string; lastSeen: string }>;
  userAgents: NodeBreakdown[];
  bots: NodeBreakdown[];
  serverErrorRate: number;
  latencyMs: { samples: number; p50: number | null; p95: number | null; p99: number | null };
  firstSeen: string | null;
  lastSeen: string | null;
  lastIngestedAt: string | null;
  timeline: Array<{ at: string; requests: number; bytesOut: number; errors: number }>;
  hosts: NodeHost[];
  domains: NodeBreakdown[];
  methods: NodeBreakdown[];
  paths: NodeBreakdown[];
  protocols: NodeBreakdown[];
  devices: NodeBreakdown[];
  upstreams: NodeBreakdown[];
  statusCodes: NodeBreakdown[];
  streamTraffic: {
    sessions: number; bytesSent: number; bytesReceived: number; tcp: number; udp: number;
    accuracy: "raw-events" | "hourly-rollup";
    streams: Array<{ streamId: number; protocol: string; sessions: number; bytesSent: number; bytesReceived: number; incomingPort: number | null; configured: boolean }>;
    timeline: Array<{ at: string; sessions: number; bytesSent: number; bytesReceived: number }>;
    limitations: string;
  };
  slowPaths: Array<{ hostId: number; path: string; requests: number; averageMs: number; maxMs: number }>;
  errorPaths: Array<{ hostId: number; path: string; requests: number; serverErrors: number }>;
  limitations: { node: string; history: string; extended: string | null; visitors: string; coverage: string };
}
export interface NodeRequest {
  id: number;
  hostId: number;
  occurredAt: number;
  at: string;
  domain: string;
  method: string;
  path: string;
  protocol: string;
  status: number;
  bytesOut: number;
  bytesIn: number | null;
  durationMs: number | null;
  upstreamMs: number | null;
  upstreamStatus: string;
  device: string;
  clientIp: string | null;
  peerIp: string | null;
  userAgent: string | null;
  requestId: string | null;
  connectionId: string | null;
  connectionRequests: number | null;
  scheme: string | null;
  tls: string | null;
  botClass: string | null;
  blockReason: string | null;
}
export interface NodeRequests {
  total: number;
  limit: number;
  offset: number;
  entries: NodeRequest[];
}
export async function getNodeAnalytics(filters: NodeFilters): Promise<NodeReport> {
  return api.get({ url: "/analytics/node", params: {
    hours: filters.hours,
    ...(filters.hostId ? { hostId: filters.hostId } : {}),
    ...(filters.statusClass ? { statusClass: filters.statusClass } : {}),
  }});
}
export async function getNodeAnalyticsRequests(
  filters: NodeFilters,
  offset = 0,
): Promise<NodeRequests> {
  return api.get({ url: "/analytics/node/requests", params: {
    hours: filters.hours,
    limit: 50,
    offset,
    ...(filters.hostId ? { hostId: filters.hostId } : {}),
    ...(filters.statusClass ? { statusClass: filters.statusClass } : {}),
    ...(filters.ip ? { ip: filters.ip } : {}),
    ...(filters.userAgent ? { userAgent: filters.userAgent } : {}),
    ...(filters.bot ? { bot: filters.bot } : {}),
    ...(filters.path ? { path: filters.path } : {}),
    ...(filters.connectionId ? { connectionId: filters.connectionId } : {}),
  }});
}
export async function exportNodeAnalytics(filters: NodeFilters): Promise<void> {
  return api.download({ url: "/analytics/node/export", params: {
    hours: filters.hours,
    ...(filters.hostId ? { hostId: filters.hostId } : {}),
    ...(filters.statusClass ? { statusClass: filters.statusClass } : {}),
    ...(filters.ip ? { ip: filters.ip } : {}),
    ...(filters.userAgent ? { userAgent: filters.userAgent } : {}),
    ...(filters.bot ? { bot: filters.bot } : {}),
    ...(filters.path ? { path: filters.path } : {}),
    ...(filters.connectionId ? { connectionId: filters.connectionId } : {}),
  } }, "npmi-node-analytics.csv");
}

export interface NodeBlockRule {
  id: number;
  type: "ip" | "user_agent";
  target: string;
  note: string;
  createdAt: number;
  createdBy: string;
}
export interface NodeBlockAudit {
  id: number;
  action: string;
  type: string;
  target: string;
  operator: string;
  occurredAt: number;
}
export interface ScannerPolicy {
  enabled:boolean; activeSignatures:number; availableSignatures:number; manualSignatures:number; enforcement:string;
}
export async function setScannerPolicy(enabled:boolean):Promise<ScannerPolicy> {
  return api.put({url:"/analytics/blocks/scanner-policy",data:{enabled}});
}
export async function getNodeBlocks(): Promise<{rules: NodeBlockRule[]; audit: NodeBlockAudit[]; scannerPolicy: ScannerPolicy}> {
  return api.get({ url: "/analytics/blocks" });
}
export async function addNodeBlock(type: NodeBlockRule["type"], target: string, note = ""): Promise<NodeBlockRule> {
  return api.post({ url: "/analytics/blocks", data: { type, target, note } });
}
export async function deleteNodeBlock(id: number): Promise<NodeBlockRule> {
  return api.del({ url: `/analytics/blocks/${id}` });
}
export async function enableNodeScannerPreset(): Promise<{added: number}> {
  return api.post({ url: "/analytics/blocks/scanner-presets", data: {} });
}

export type NodeDimensionKind = "ips" | "user-agents" | "bots";
export interface NodeDimensionRow {
  value: string;
  requests: number;
  bytesOut: number;
  errors: number;
  serverErrors: number;
  blocked: number;
  routes: number;
  firstSeen: string;
  lastSeen: string;
}
export interface NodeDimensionReport {
  kind: NodeDimensionKind;
  hours: NodeHours;
  total: number;
  limit: number;
  offset: number;
  search: string;
  rawUnavailable: boolean;
  entries: NodeDimensionRow[];
}
export async function getNodeDimension(
  kind: NodeDimensionKind, filters: NodeFilters, search = "", offset = 0,
): Promise<NodeDimensionReport> {
  return api.get({ url: `/analytics/node/dimensions/${kind}`, params: {
    hours: filters.hours,
    ...(filters.hostId ? { hostId: filters.hostId } : {}),
    ...(filters.statusClass ? { statusClass: filters.statusClass } : {}),
    search,
    offset,
    limit: 50,
  }});
}

export interface NodeProfileDimension {
  label: string;
  requests: number;
  bytesOut: number;
  firstSeen: string;
  lastSeen: string;
}
export interface NodeProfile {
  kind: "ips" | "user-agents";
  value: string;
  hours: NodeHours;
  rawUnavailable: boolean;
  requests: number;
  bytesOut: number;
  bytesIn: number;
  errors: number;
  serverErrors: number;
  blocked: number;
  routeCount: number;
  ipCount: number;
  agentCount: number;
  connections: number;
  firstSeen: string | null;
  lastSeen: string | null;
  averageMs: number | null;
  timeline: Array<{ at: string; requests: number; bytesOut: number; errors: number; blocked: number }>;
  routes: NodeProfileDimension[];
  domains: NodeProfileDimension[];
  methods: NodeProfileDimension[];
  statuses: NodeProfileDimension[];
  bots: NodeProfileDimension[];
  paths: NodeProfileDimension[];
  connectionsList: NodeProfileDimension[];
  relatedIps: NodeProfileDimension[];
  relatedAgents: NodeProfileDimension[];
}
export async function getNodeProfile(kind: "ips" | "user-agents", value: string, filters: NodeFilters): Promise<NodeProfile> {
  return api.get({ url: `/analytics/node/profiles/${kind}`, params: {
    value, hours: filters.hours,
    ...(filters.hostId !== null && filters.hostId !== undefined ? { hostId: filters.hostId } : {}),
    ...(filters.statusClass ? { statusClass: filters.statusClass } : {}),
  }});
}

// Near-real-time, single-route traffic investigation. The server returns
// sanitized retained events only; it never invokes a blocking operation.
export type LiveMinutes = 5 | 15 | 60;
export interface HostClientSignal {
  value: string;
  requests: number;
  probeRequests: number;
  notFound: number;
  clientErrors: number;
  serverErrors: number;
  blocked: number;
  bytesOut: number;
  firstSeen: number;
  lastSeen: number;
  signals: string[];
  priority: "high" | "review" | "none";
}
export interface HostLiveRequest {
  id: number;
  at: string;
  method: string;
  path: string;
  status: number;
  clientIp: string | null;
  userAgent: string | null;
  botClass: string | null;
  blockReason: string | null;
  bytesOut: number;
  requestId: string | null;
  connectionId: string | null;
}
export interface HostTrafficIntelligence {
  scope: "local-node";
  hostId: number;
  minutes: LiveMinutes;
  sampledAt: string;
  latestRequestAt: string | null;
  lastIngestedAt: string | null;
  collectorIntervalSeconds: number;
  accuracy: "ingested-completed-requests";
  requests: number;
  bytesOut: number;
  clientErrors: number;
  serverErrors: number;
  blocked: number;
  uniqueIps: number;
  timeline: Array<{ at: string; requests: number; bytesOut: number; errors: number }>;
  paths: Array<{ label: string; requests: number; errors: number; probes: number }>;
  browsers: Array<{ label: string; requests: number }>;
  suspiciousIps: HostClientSignal[];
  suspiciousAgents: HostClientSignal[];
  recent: HostLiveRequest[];
  geography: { available: boolean; reason: string };
  limitations: { attribution: string; detection: string; enforcement: string };
}
export async function getHostTrafficIntelligence(source: number, minutes: LiveMinutes): Promise<HostTrafficIntelligence> {
  return api.get({ url: "/analytics/node/hosts/" + source + "/live", params: { minutes } });
}

export interface StreamSession {
  id:number;streamId:number;at:string;protocol:"TCP"|"UDP";status:number;
  bytesSent:number;bytesReceived:number;durationMs:number|null;
  clientIp:string|null;clientPort:number|null;listenPort:number|null;upstreamAddr:string|null;
}
export async function getNodeStreamSessions(hours:NodeHours,streamId:number|null,ip:string,offset:number):Promise<{total:number;limit:number;offset:number;entries:StreamSession[]}> {
  return api.get({url:"/analytics/node/streams/sessions",params:{hours,offset,limit:50,...(streamId!==null?{streamId}:{}),...(ip?{ip}:{})}});
}
