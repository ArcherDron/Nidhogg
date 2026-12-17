"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api } from "@/lib/api";
import type { TerminalCapabilities, TerminalSessionDetails } from "@/lib/types";
import { Dialog, ErrorNotice, errorMessage } from "./management-ui";

export function TerminalSessionDialog({ clientId, hostname, onClose }: { clientId: string; hostname: string; onClose: () => void }) {
  const [capabilities, setCapabilities] = useState<TerminalCapabilities | null>(null);
  const [shell, setShell] = useState("");
  const [session, setSession] = useState<TerminalSessionDetails | null>(null);
  const [command, setCommand] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadCapabilities = useCallback(async () => {
    try {
      const result = await api.terminalCapabilities(clientId);
      setCapabilities(result);
      setShell((current) => current || result.shells[0] || "");
    } catch (reason) { setError(errorMessage(reason)); }
  }, [clientId]);

  const refreshSession = useCallback(async () => {
    if (!session?.session.id) return;
    try { setSession(await api.terminalSession(session.session.id)); }
    catch (reason) { setError(errorMessage(reason)); }
  }, [session?.session.id]);

  useEffect(() => { void loadCapabilities(); }, [loadCapabilities]);
  useEffect(() => {
    if (!session || session.session.status !== "open") return;
    const timer = window.setInterval(() => void refreshSession(), 2000);
    return () => window.clearInterval(timer);
  }, [refreshSession, session]);

  async function openSession() {
    if (!shell) return;
    setBusy(true); setError(null);
    try {
      const created = await api.createTerminalSession(clientId, shell);
      setSession({ session: created, commands: [] });
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }

  async function sendCommand(event: FormEvent) {
    event.preventDefault();
    if (!session || !command.trim()) return;
    setBusy(true); setError(null);
    try {
      const created = await api.createTerminalCommand(session.session.id, command.trim());
      setSession((current) => current ? { ...current, commands: [...current.commands, created] } : current);
      setCommand("");
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }

  async function closeSession() {
    if (!session) { onClose(); return; }
    setBusy(true);
    try { await api.closeTerminalSession(session.session.id); onClose(); }
    catch (reason) { setError(errorMessage(reason)); setBusy(false); }
  }

  return <Dialog title={`Terminal · ${hostname}`} onClose={() => void closeSession()}>
    <ErrorNotice error={error} />
    {!session ? <>
      <p className="management-note">Persistent terminal session. Commands are logged and are not approval-gated.</p>
      <label className="management-label">Agent shell<select value={shell} onChange={(event) => setShell(event.target.value)} disabled={!capabilities?.shells?.length}><option value="">Select a reported shell</option>{capabilities?.shells?.map((item) => <option key={item} value={item}>{item}</option>)}</select></label>
      {!capabilities?.shells?.length && <p className="empty-state">This agent has not reported any available shells.</p>}
      <button className="primary-button" disabled={busy || !shell} onClick={() => void openSession()}>{busy ? "Opening…" : "Open terminal session"}</button>
    </> : <>
      <div className="terminal-session-bar"><span><strong>{session.session.shell}</strong> · {session.session.status}</span><button className="secondary-button" disabled={busy} onClick={() => void closeSession()}>Close session</button></div>
      <div className="terminal-output" aria-live="polite">{session.commands.length === 0 ? <p>No commands sent.</p> : session.commands.map((item) => <article key={item.id}><code>{item.shell} &gt; {item.command}</code><pre>{item.output || "Waiting for agent output…"}</pre><small>{item.status}{item.exitCode === null ? "" : ` · exit ${item.exitCode}`}</small></article>)}</div>
      <form className="terminal-command-form" onSubmit={sendCommand}><input aria-label="Terminal command" value={command} onChange={(event) => setCommand(event.target.value)} placeholder={`Enter a ${session.session.shell} command`} disabled={busy || session.session.status !== "open"} /><button className="primary-button" disabled={busy || !command.trim()}>Send</button></form>
    </>}
  </Dialog>;
}
