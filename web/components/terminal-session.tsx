"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { Check, ChevronDown, CornerDownLeft, Eraser, Terminal as TerminalIcon, X } from "lucide-react";
import { api } from "@/lib/api";
import type { TerminalCapabilities, TerminalSessionDetails } from "@/lib/types";
import { ErrorNotice, errorMessage } from "./management-ui";

export function TerminalSession({ clientId, hostname, onClose }: { clientId: string; hostname: string; onClose: () => void }) {
  const [capabilities, setCapabilities] = useState<TerminalCapabilities | null>(null);
  const [shell, setShell] = useState("");
  const [session, setSession] = useState<TerminalSessionDetails | null>(null);
  const [command, setCommand] = useState("");
  const [historyIndex, setHistoryIndex] = useState(-1);
  const [historyDraft, setHistoryDraft] = useState("");
  const [hiddenCommandIds, setHiddenCommandIds] = useState<Set<string>>(new Set());
  const [interruptedCommands, setInterruptedCommands] = useState<Map<string, string>>(new Map());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const outputRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let active = true;
    void api.terminalCapabilities(clientId).then((result) => {
      if (!active) return;
      setCapabilities(result);
      setShell((current) => current || result.shells[0] || "");
    }).catch((reason: unknown) => {
      if (active) setError(errorMessage(reason));
    });
    return () => { active = false; };
  }, [clientId]);

  const sessionId = session?.session.id;
  const refreshSession = useCallback(async () => {
    if (!sessionId) return;
    try { setSession(await api.terminalSession(sessionId)); }
    catch (reason) { setError(errorMessage(reason)); }
  }, [sessionId]);

  useEffect(() => {
    if (!session || session.session.status !== "open") return;
    const timer = window.setInterval(() => void refreshSession(), 2000);
    return () => window.clearInterval(timer);
  }, [refreshSession, session]);
  const lastCommand = session?.commands[session.commands.length - 1];
  const lastCommandOutput = lastCommand?.output;
  useEffect(() => {
    const output = outputRef.current;
    if (output) output.scrollTop = output.scrollHeight;
  }, [session?.commands.length, lastCommandOutput]);

  async function openSession() {
    if (!shell) return;
    setBusy(true); setError(null);
    try {
      const created = await api.createTerminalSession(clientId, shell);
      setSession({ session: created, commands: [] });
      window.setTimeout(() => inputRef.current?.focus(), 0);
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }

  async function sendCommand(event: FormEvent) {
    event.preventDefault();
    const value = command.trim();
    if (!session || !value) return;
    setBusy(true); setError(null);
    try {
      const created = await api.createTerminalCommand(session.session.id, value);
      setSession((current) => current ? { ...current, commands: [...current.commands, created] } : current);
      setCommand("");
      setHistoryIndex(-1);
      setHistoryDraft("");
      window.setTimeout(() => inputRef.current?.focus(), 0);
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }

  function handleCommandKeyDown(event: KeyboardEvent<HTMLElement>) {
    if (!session) return;
    if (event.ctrlKey && event.key.toLowerCase() === "c") {
      event.preventDefault();
      const activeCommand = [...session.commands].reverse().find((item) => item.status === "running" && !interruptedCommands.has(item.id));
      if (activeCommand) {
        setInterruptedCommands((current) => new Map(current).set(activeCommand.id, activeCommand.output));
      } else {
        setCommand("");
      }
      return;
    }
    if (event.ctrlKey && event.key.toLowerCase() === "l") {
      event.preventDefault();
      setHiddenCommandIds(new Set(session.commands.map((item) => item.id)));
      return;
    }
    if (event.target !== inputRef.current) return;
    const history = session.commands.map((item) => item.command);
    if (event.key === "ArrowUp") {
      if (!history.length) return;
      event.preventDefault();
      if (historyIndex === -1) setHistoryDraft(command);
      const next = historyIndex === -1 ? history.length - 1 : Math.max(0, historyIndex - 1);
      setHistoryIndex(next);
      setCommand(history[next]);
    } else if (event.key === "ArrowDown" && historyIndex !== -1) {
      event.preventDefault();
      const next = historyIndex + 1;
      if (next >= history.length) {
        setHistoryIndex(-1);
        setCommand(historyDraft);
      } else {
        setHistoryIndex(next);
        setCommand(history[next]);
      }
    }
  }

  function clearScreen() {
    if (!session) return;
    setHiddenCommandIds(new Set(session.commands.map((item) => item.id)));
    inputRef.current?.focus();
  }

  const visibleCommands = session?.commands.filter((item) => !hiddenCommandIds.has(item.id)) ?? [];
  const prompt = shell === "cmd" ? "C:\\>" : "PS>";

  async function closeSession() {
    if (!session) { onClose(); return; }
    setBusy(true);
    try { await api.closeTerminalSession(session.session.id); onClose(); }
    catch (reason) { setError(errorMessage(reason)); setBusy(false); }
  }

  return <section className="terminal-workspace panel" aria-label={`Terminal for ${hostname}`} onKeyDown={handleCommandKeyDown}>
    <header className="terminal-workspace-header">
      <div className="terminal-title">
        <span className="terminal-lights" aria-hidden="true"><i /><i /><i /></span>
        <span className="terminal-icon"><TerminalIcon size={16} /></span>
        <div><span className="eyebrow">LIVE SHELL</span><h3>{hostname}</h3></div>
      </div>
      <div className="terminal-header-actions">
        {session && <span className={`terminal-status ${session.session.status}`}><i />{session.session.status}</span>}
        <button className="terminal-close-button" disabled={busy} onClick={() => void closeSession()}><X size={14} /> Close</button>
      </div>
    </header>
    <ErrorNotice error={error} />
    {!session ? <div className="terminal-setup">
      <div className="terminal-setup-copy">
        <span className="terminal-kicker">REMOTE CONSOLE</span>
        <h3>Start an interactive session</h3>
        <p>Commands are sent to the enrolled agent and recorded in the operator ledger. This session is not approval-gated.</p>
      </div>
      <div className="terminal-setup-controls">
        <label className="management-label">Agent shell<select value={shell} onChange={(event) => setShell(event.target.value)} disabled={!capabilities?.shells?.length}><option value="">Select a reported shell</option>{capabilities?.shells?.map((item) => <option key={item} value={item}>{item}</option>)}</select></label>
        <button className="primary-button terminal-start-button" disabled={busy || !shell} onClick={() => void openSession()}>{busy ? "Opening…" : "Open terminal session"}<ChevronDown size={14} /></button>
      </div>
      {!capabilities?.shells?.length && <p className="empty-state">This agent has not reported any available shells.</p>}
    </div> : <div className="terminal-shell">
      <div className="terminal-shell-toolbar">
        <span><i /> {session.session.shell} <b>·</b> {session.session.status}</span>
        <div><small>↑↓ history</small><small>Ctrl+C interrupt locally</small><small>Ctrl+L clear</small><button className="terminal-clear-button" onClick={clearScreen}><Eraser size={13} /> Clear</button></div>
      </div>
      <div ref={outputRef} className="terminal-output" role="log" aria-live="polite">
        {visibleCommands.length === 0 ? <div className="terminal-empty"><TerminalIcon size={22} /><span>{session.commands.length ? "Screen cleared" : "Ready for input"}</span><small>Type a command below and press Enter</small></div> : visibleCommands.map((item) => <article key={item.id}>
          <div className="terminal-command-line"><span className="terminal-prompt">{item.shell === "cmd" ? "C:\\>" : "PS>"}</span><code>{item.command}</code></div>
          <pre>{interruptedCommands.has(item.id) ? `${interruptedCommands.get(item.id) ? `${interruptedCommands.get(item.id)}\n` : ""}⟦Stopped waiting in this terminal. The agent may still be running this command.⟧` : item.output || "Waiting for agent output…"}</pre>
          <small className={`terminal-command-status ${interruptedCommands.has(item.id) ? "interrupted" : item.status}`}><i />{interruptedCommands.has(item.id) ? "interrupted locally" : item.status}{!interruptedCommands.has(item.id) && item.exitCode !== null ? ` · exit ${item.exitCode}` : ""}{item.status === "completed" && !interruptedCommands.has(item.id) && <Check size={12} />}</small>
        </article>)}
      </div>
      <form className="terminal-command-form" onSubmit={sendCommand}>
        <span className="terminal-prompt" aria-hidden="true">{prompt}</span>
        <input ref={inputRef} aria-label="Terminal command" autoComplete="off" autoCapitalize="off" spellCheck={false} value={command} onChange={(event) => { setCommand(event.target.value); setHistoryIndex(-1); }} placeholder="Type a command and press Enter" disabled={busy || session.session.status !== "open"} />
        <button className="terminal-send-button" aria-label="Send command" title="Send command (Enter)" disabled={busy || !command.trim() || session.session.status !== "open"}><CornerDownLeft size={16} /></button>
      </form>
      <div className="terminal-footer"><span>{session.commands.length} command{session.commands.length === 1 ? "" : "s"} · persistent session</span><span>Enter send · ↑↓ history · Ctrl+C local interrupt · Ctrl+L clear</span></div>
    </div>}
  </section>;
}
