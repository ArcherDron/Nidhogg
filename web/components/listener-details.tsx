"use client";

import { useCallback, useState, type FormEvent } from "react";
import { api } from "@/lib/api";
import type { Listener, ListenerInput } from "@/lib/types";
import { CopyValue, dateTime, Dialog, ErrorNotice, errorMessage, useRemote } from "./management-ui";

export function ListenerDetails({ listener, onChange, onDelete, onClose }: { listener: Listener; onChange: (value: Listener) => void; onDelete: (id: string) => void; onClose: () => void }) {
  const load = useCallback((signal: AbortSignal) => api.listener(listener.id, signal), [listener.id]);
  const remote = useRemote(load);
  const current = remote.data ?? listener;
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function buildAgent() {
    setBusy(true); setError(null);
    try {
      const artifact = await api.buildListenerAgent(current.id);
      const url = URL.createObjectURL(artifact);
      const link = document.createElement("a");
      link.href = url;
      link.download = "nidhogg-agent.exe";
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }

  async function action(kind: "activate" | "disable" | "delete") {
    setBusy(true); setError(null);
    try {
      if (kind === "delete") { await api.deleteListener(current.id); onDelete(current.id); onClose(); }
      else { onChange(await api.listenerAction(current.id, kind)); remote.refresh(); }
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }
  return <Dialog title={current.name} onClose={onClose}>
    <ErrorNotice error={error ?? remote.error} />
    <p className="management-note">Activation starts this {current.protocol.toUpperCase()} listener on its bind address and port and enables enrollment. QUIC uses raw UDP with ALPN mte/1. Automatic TLS uses a self-signed certificate; use external TLS for a certificate trusted by agents. Agent-provided TLS is not supported by the server runtime.</p>
    <dl className="detail-grid">
      <div><dt>Status</dt><dd>{current.status}</dd></div><div><dt>Protocol</dt><dd>{current.protocol.toUpperCase()}</dd></div>
      <div><dt>Bind address</dt><dd>{current.bindAddress}:{current.port}</dd></div><div><dt>Public host</dt><dd>{current.publicHost || "Not set"}</dd></div>
      <div><dt>Owner</dt><dd>{current.createdBy}</dd></div><div><dt>TLS</dt><dd>{current.tlsMode} · {current.certificateStatus}</dd></div>
      <div><dt>Created</dt><dd>{dateTime(current.createdAt)}</dd></div><div><dt>Updated</dt><dd>{dateTime(current.updatedAt)}</dd></div>
      <div><dt>Certificate</dt><dd>{current.certificateFileName || "Not uploaded"}</dd></div><div><dt>Private key</dt><dd>{current.privateKeyFileName || "Not uploaded"}</dd></div>
    </dl>
    <label className="management-label">Listener ID<input readOnly value={current.id} /></label>
    <CopyValue value={current.id} label="Copy ID" />
    <h3>Transport parameters</h3><pre className="output-block">{JSON.stringify(current.parameters, null, 2)}</pre>
    <h3>Build agent</h3>
    <p className="management-note">Build the configured Rust project for x86-64 Windows MSVC with this listener&apos;s settings. The project must support the listener configuration contract. Build artifacts may contain sensitive settings.</p>
    <button className="secondary-button" disabled={busy || !!remote.error} onClick={() => void buildAgent()}>{busy ? "Working…" : "Build and download agent"}</button>
    <div className="management-actions">
      <button className="primary-button" disabled={busy || !!remote.error} onClick={() => void action(current.status === "active" ? "disable" : "activate")}>{current.status === "active" ? "Disable listener" : "Activate listener"}</button>
      <button className="secondary-button" disabled={busy || current.status === "active"} onClick={() => setEditing(!editing)}>{editing ? "Close editor" : "Edit configuration"}</button>
      <button className="secondary-button danger-button" disabled={busy || current.status === "active"} onClick={() => void action("delete")}>Delete listener</button>
    </div>
    {current.status === "active" && <p className="management-note">Disable this listener to edit or delete it.</p>}
    {editing && <ListenerEditor key={current.updatedAt} listener={current} onSaved={(value) => { onChange(value); remote.refresh(); setEditing(false); }} />}
    {current.tlsMode === "external" && current.status !== "active" && <CertificateForm listener={current} onSaved={(value) => { onChange(value); remote.refresh(); }} />}
  </Dialog>;
}

function ListenerEditor({ listener, onSaved }: { listener: Listener; onSaved: (value: Listener) => void }) {
  const [form, setForm] = useState<ListenerInput>({ name: listener.name, protocol: listener.protocol, bindAddress: listener.bindAddress, port: listener.port, publicHost: listener.publicHost, tlsMode: listener.tlsMode, parameters: listener.parameters });
  const [parameters, setParameters] = useState(JSON.stringify(listener.parameters, null, 2));
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  async function submit(event: FormEvent) {
    event.preventDefault(); setError(null); setBusy(true);
    try {
      const parsed = JSON.parse(parameters);
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error("Parameters must be a JSON object");
      onSaved(await api.updateListener(listener.id, { ...form, parameters: parsed }));
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }
  return <form className="management-form" onSubmit={submit}>
    <h3>Edit configuration</h3>
    <label>Name<input required minLength={2} maxLength={80} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
    <div className="management-columns">
      <label>Protocol<select value={form.protocol} onChange={(e) => setForm({ ...form, protocol: e.target.value as ListenerInput["protocol"] })}><option value="https">HTTPS</option><option value="wss">WSS</option><option value="quic">QUIC</option></select></label>
      <label>TLS mode<select value={form.tlsMode} onChange={(e) => setForm({ ...form, tlsMode: e.target.value as ListenerInput["tlsMode"] })}><option value="automatic">Automatic</option><option value="external">External certificate</option><option value="provided">Provided by agent</option></select></label>
      <label>Bind address<input required value={form.bindAddress} onChange={(e) => setForm({ ...form, bindAddress: e.target.value })} /></label>
      <label>Port<input type="number" min={1} max={65535} required value={form.port} onChange={(e) => setForm({ ...form, port: Number(e.target.value) })} /></label>
    </div>
    <label>Public host<input value={form.publicHost} onChange={(e) => setForm({ ...form, publicHost: e.target.value })} /></label>
    <label>Parameters (JSON)<textarea rows={7} value={parameters} onChange={(e) => setParameters(e.target.value)} spellCheck={false} /></label>
    <ErrorNotice error={error} /><button className="primary-button" disabled={busy}>{busy ? "Saving…" : "Save changes"}</button>
  </form>;
}

function CertificateForm({ listener, onSaved }: { listener: Listener; onSaved: (value: Listener) => void }) {
  const [certificate, setCertificate] = useState<File | null>(null);
  const [key, setKey] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  return <form className="management-form" onSubmit={async (event) => {
    event.preventDefault();
    if (!certificate || !key) return;
    setBusy(true); setError(null);
    try { onSaved(await api.uploadListenerCertificates(listener.id, certificate, key)); }
    catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }}>
    <h3>{listener.certificateStatus === "uploaded" ? "Replace TLS files" : "Upload TLS files"}</h3>
    <label>Certificate chain<input type="file" required accept=".pem,.crt,.cer,.p12,.pfx" onChange={(e) => setCertificate(e.target.files?.[0] ?? null)} /></label>
    <label>Private key<input type="file" required accept=".pem,.key,.p12,.pfx" onChange={(e) => setKey(e.target.files?.[0] ?? null)} /></label>
    <ErrorNotice error={error} /><button className="secondary-button" disabled={busy || !certificate || !key}>{busy ? "Uploading…" : "Upload certificates"}</button>
  </form>;
}
