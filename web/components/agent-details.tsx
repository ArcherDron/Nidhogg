"use client";

import { useState } from "react";
import { ArrowLeft } from "lucide-react";
import type { Client, Skill } from "@/lib/types";
import { CopyValue, dateTime } from "./management-ui";
import { TerminalSession } from "./terminal-session";
import { FileManager } from "./file-manager";

export function AgentDetails({ client, skills, onClose, onOperate }: { client: Client; skills: Skill[]; onClose: () => void; onOperate: (id: string) => void }) {
  const [terminal, setTerminal] = useState<{ id: string; hostname: string } | null>(null);
  return <main className="agent-detail-page view-stack fade-in">
    <header className="detail-page-header"><button className="secondary-button" onClick={onClose}><ArrowLeft size={15} /> Back to agents</button><div><span className="eyebrow">AGENT CONTROL</span><h2>Agent workspace</h2></div></header>
    <AgentWorkspace client={client} onOperate={onOperate} onTerminal={() => setTerminal({ id: client.id, hostname: client.hostname })} />
    {terminal && <TerminalSession clientId={terminal.id} hostname={terminal.hostname} skills={skills} onClose={() => setTerminal(null)} />}
  </main>;
}

function AgentWorkspace({ client, onOperate, onTerminal }: { client: Client; onOperate: (id: string) => void; onTerminal: () => void }) {
  return <>
    <section className="agent-identity-card panel">
      <div className="section-heading"><div><span className="eyebrow">CONTROLLED NODE</span><h3>{client.hostname}</h3></div><span className={`account-status ${client.status}`}><i />{client.status}</span></div>
      <dl className="detail-grid">
        <div><dt>IP address</dt><dd>{client.ipAddress}</dd></div><div><dt>Operating system</dt><dd>{client.os}</dd></div>
        <div><dt>Risk</dt><dd>{client.risk}</dd></div><div><dt>Agent build</dt><dd>{client.agentBuild}</dd></div>
        <div><dt>Last contact</dt><dd>{dateTime(client.lastSeen)}</dd></div><div><dt>Listener</dt><dd>{client.listenerId || "Seeded inventory — not enrolled"}</dd></div>
        <div><dt>Agent ID</dt><dd>{client.id}</dd></div>
      </dl>
      <div className="management-actions"><CopyValue value={client.id} label="Copy agent ID" /><button className="primary-button" disabled={client.status === "offline"} onClick={onTerminal}>Open terminal</button><button className="secondary-button" disabled={client.status === "offline"} onClick={() => onOperate(client.id)}>Stage operation</button></div>
    </section>
    <FileManager clientId={client.id} />
  </>;
}
