"use client";

import { useState } from "react";
import { ArrowLeft, PackageCheck, Send } from "lucide-react";
import type { Client, Skill } from "@/lib/types";
import { CopyValue, dateTime } from "./management-ui";
import { TerminalSession } from "./terminal-session";
import { FileManager } from "./file-manager";

type StagedBofyPackage = {
  id: number;
  modules: Skill[];
  createdAt: string;
};

export function AgentDetails({ client, skills, onClose, onOperate }: { client: Client; skills: Skill[]; onClose: () => void; onOperate: (id: string) => void }) {
  const [terminal, setTerminal] = useState<{ id: string; hostname: string } | null>(null);
  return <main className="agent-detail-page view-stack fade-in">
    <header className="detail-page-header"><button className="secondary-button" onClick={onClose}><ArrowLeft size={15} /> Back to agents</button><div><span className="eyebrow">AGENT CONTROL</span><h2>Agent workspace</h2></div></header>
    <AgentWorkspace client={client} skills={skills} onOperate={onOperate} onTerminal={() => setTerminal({ id: client.id, hostname: client.hostname })} />
    {terminal && <TerminalSession clientId={terminal.id} hostname={terminal.hostname} onClose={() => setTerminal(null)} />}
  </main>;
}

function AgentWorkspace({ client, skills, onOperate, onTerminal }: { client: Client; skills: Skill[]; onOperate: (id: string) => void; onTerminal: () => void }) {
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
    <BofyModules skills={skills} />
    <FileManager clientId={client.id} />
  </>;
}

function BofyModules({ skills }: { skills: Skill[] }) {
  const availableModules = skills.filter((skill) => skill.enabled);
  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [stagedPackages, setStagedPackages] = useState<StagedBofyPackage[]>([]);

  function toggleModule(id: number) {
    setSelectedIds((current) => current.includes(id) ? current.filter((value) => value !== id) : [...current, id]);
  }

  function stagePackage() {
    const modules = availableModules.filter((skill) => selectedIds.includes(skill.id));
    if (!modules.length) return;
    setStagedPackages((current) => [{ id: Date.now(), modules, createdAt: new Date().toISOString() }, ...current]);
    setSelectedIds([]);
  }

  return <section className="bofy-module-panel panel">
    <div className="section-heading"><div><span className="eyebrow">AGENT MODULES</span><h3>BOFY module loadout</h3></div><span className="bofy-module-count">{availableModules.length} available</span></div>
    <p className="management-note">Choose enabled Capability Arsenal modules to assemble a BOFY package for this agent. This frontend preview does not transfer or execute modules on the agent.</p>
    {availableModules.length === 0 ? <p className="empty-state">No enabled modules are available in the Capability Arsenal.</p> : <div className="bofy-module-list">
      {availableModules.map((skill) => <label className={`bofy-module-option ${selectedIds.includes(skill.id) ? "selected" : ""}`} key={skill.id}>
        <input type="checkbox" checked={selectedIds.includes(skill.id)} onChange={() => toggleModule(skill.id)} />
        <span className="bofy-module-copy"><strong>{skill.name}</strong><small>{skill.description}</small></span>
        <span className="bofy-module-meta">{skill.category} · {skill.riskLevel}</span>
      </label>)}
    </div>}
    <div className="bofy-module-actions"><span>{selectedIds.length} selected</span><button className="primary-button" disabled={!selectedIds.length} onClick={stagePackage}><Send size={14} /> Send as BOFY</button></div>
    {stagedPackages.length > 0 && <div className="bofy-staged-list">
      <h4>Frontend staging history</h4>
      {stagedPackages.map((item) => <article className="bofy-staged-item" key={item.id}>
        <PackageCheck size={16} /><span><strong>{item.modules.map((module) => module.name).join(", ")}</strong><small>Local preview · not delivered · {dateTime(item.createdAt)}</small></span>
      </article>)}
    </div>}
  </section>;
}
