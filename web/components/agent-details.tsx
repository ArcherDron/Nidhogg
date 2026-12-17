"use client";

import { useCallback, useState } from "react";
import { ArrowLeft } from "lucide-react";
import { api } from "@/lib/api";
import { CopyValue, dateTime, ErrorNotice, useRemote } from "./management-ui";
import type { ClientTelemetry } from "@/lib/types";
import { TerminalSessionDialog } from "./terminal-session";
import { FileManager } from "./file-manager";

export function AgentDetails({ id, onClose, onOperate }: { id: string; onClose: () => void; onOperate: (id: string) => void }) {
  const [hours, setHours] = useState(24);
  const [terminal, setTerminal] = useState<{ id: string; hostname: string } | null>(null);
  return <main className="agent-detail-page view-stack fade-in">
    <header className="detail-page-header"><button className="secondary-button" onClick={onClose}><ArrowLeft size={15} /> Back to agents</button><div><span className="eyebrow">AGENT CONTROL</span><h2>Agent details & telemetry</h2></div></header>
    <label className="management-label">Telemetry window<select value={hours} onChange={(e) => setHours(Number(e.target.value))}><option value={1}>Last hour</option><option value={6}>Last 6 hours</option><option value={24}>Last 24 hours</option><option value={168}>Last 7 days</option></select></label>
    <AgentTelemetry key={`${id}-${hours}`} id={id} hours={hours} onOperate={onOperate} onTerminal={(hostname) => setTerminal({ id, hostname })} />
    {terminal && <TerminalSessionDialog clientId={terminal.id} hostname={terminal.hostname} onClose={() => setTerminal(null)} />}
  </main>;
}

function AgentTelemetry({ id, hours, onOperate, onTerminal }: { id: string; hours: number; onOperate: (id: string) => void; onTerminal: (hostname: string) => void }) {
  const load = useCallback((signal: AbortSignal) => api.client(id, hours, signal), [id, hours]);
  const remote = useRemote(load, 10000);
  const client = remote.data?.client;
  return <>
    <ErrorNotice error={remote.error} />
    {!client ? <p>Loading agent…</p> : <>
      <h3>{client.hostname}</h3>
      <dl className="detail-grid">
        <div><dt>IP address</dt><dd>{client.ipAddress}</dd></div><div><dt>Operating system</dt><dd>{client.os}</dd></div>
        <div><dt>Status / risk</dt><dd>{client.status} / {client.risk}</dd></div><div><dt>Agent build</dt><dd>{client.agentBuild}</dd></div>
        <div><dt>CPU / memory</dt><dd>{client.cpu}% / {client.memory}%</dd></div><div><dt>Last contact</dt><dd>{dateTime(client.lastSeen)}</dd></div>
        <div><dt>Listener</dt><dd>{client.listenerId || "Seeded inventory — not enrolled"}</dd></div><div><dt>Agent ID</dt><dd>{client.id}</dd></div>
      </dl>
       <div className="management-actions"><CopyValue value={client.id} label="Copy agent ID" /><button className="primary-button" disabled={client.status === "offline"} onClick={() => onTerminal(client.hostname)}>Open terminal</button><button className="secondary-button" disabled={client.status === "offline"} onClick={() => onOperate(client.id)}>Stage operation</button><button className="secondary-button" onClick={remote.refresh}>Refresh</button></div>
      <h3>Resource telemetry</h3><p className="management-note">Latest {remote.data?.sampleLimit} samples in this window. Refreshes every 10 seconds.</p>
      {remote.data?.telemetry.length ? <><ResourceChart samples={remote.data.telemetry} /><div className="telemetry-table-wrap"><table className="management-table"><thead><tr><th>Time</th><th>CPU</th><th>Memory</th><th>Status</th></tr></thead><tbody>{remote.data.telemetry.slice(-20).reverse().map((sample) => <tr key={sample.id}><td>{dateTime(sample.createdAt)}</td><td>{sample.cpu}%</td><td>{sample.memory}%</td><td>{sample.status}</td></tr>)}</tbody></table></div></> : <p className="empty-state">No heartbeat samples in this window. History appears when this agent reports telemetry.</p>}
       <h3>Recent operations</h3><div className="management-list">{remote.data?.commands.map((job) => <div className="management-list-row" key={job.id}><div><strong>{job.command}</strong><small>{job.status} · {dateTime(job.createdAt)}</small></div></div>)}</div>
       {remote.data?.commands.length === 0 && <p>No visible operations for this agent.</p>}
       <FileManager clientId={client.id} />
    </>}
  </>;
}

function ResourceChart({ samples }: { samples: ClientTelemetry[] }) {
  const start = new Date(samples[0].createdAt).getTime();
  const duration = Math.max(1, new Date(samples[samples.length - 1].createdAt).getTime() - start);
  const x = (sample: ClientTelemetry) => 4 + ((new Date(sample.createdAt).getTime() - start) / duration) * 92;
  return <div className="resource-chart"><svg viewBox="0 0 100 110" preserveAspectRatio="none" role="img" aria-label="CPU and memory utilization from 0 to 100 percent">
    {[5, 30, 55, 80, 105].map((y) => <line key={y} x1={0} x2={100} y1={y} y2={y} stroke="currentColor" opacity={0.15} />)}
    {(["cpu", "memory"] as const).map((field) => <g key={field} stroke={field === "cpu" ? "#ff5361" : "#d7ff64"} fill="none"><polyline vectorEffect="non-scaling-stroke" strokeWidth={2} points={samples.map((sample) => `${x(sample)},${105 - sample[field]}`).join(" ")} />{samples.length === 1 && <circle cx={x(samples[0])} cy={105 - samples[0][field]} r={1.5} />}</g>)}
  </svg><p><span>CPU</span><span>Memory</span><small>0–100%</small></p></div>;
}
