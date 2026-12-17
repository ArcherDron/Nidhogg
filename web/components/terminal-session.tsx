"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { Check, ChevronDown, CornerDownLeft, Eraser, PackageCheck, Terminal as TerminalIcon, X } from "lucide-react";
import { api } from "@/lib/api";
import type { Skill, TerminalCapabilities, TerminalCommand, TerminalSessionDetails } from "@/lib/types";
import { ErrorNotice, errorMessage } from "./management-ui";

type LocalTerminalCommand = {
  id: string;
  sessionId: string;
  clientId: string;
  shell: "BOFY" | "HELP";
  command: string;
  status: "staged" | "failed" | "completed";
  output: string;
  exitCode: number | null;
  sequence: number;
  requestedBy: string;
  createdAt: string;
  updatedAt: string;
};

type BofyModule = {
  skill: Skill;
  name: string;
};

function toBofyName(name: string) {
  return name.trim().replace(/[^A-Za-z0-9_]+/g, "_").replace(/_+/g, "_").replace(/^_+|_+$/g, "");
}

function getBofyModules(skills: Skill[]): BofyModule[] {
  const usedNames = new Set<string>();
  return skills.filter((skill) => skill.enabled).flatMap((skill) => {
    const baseName = toBofyName(skill.name);
    if (!baseName) return [];
    let name = baseName;
    let suffix = 2;
    while (usedNames.has(name.toLowerCase())) name = `${baseName}_${suffix++}`;
    usedNames.add(name.toLowerCase());
    return [{ skill, name }];
  });
}

function isBofyInput(value: string) {
  return /^#bofy(?:\s|$)/i.test(value);
}

export function TerminalSession({ clientId, hostname, skills, onClose }: { clientId: string; hostname: string; skills: Skill[]; onClose: () => void }) {
  const [capabilities, setCapabilities] = useState<TerminalCapabilities | null>(null);
  const [shell, setShell] = useState("");
  const [session, setSession] = useState<TerminalSessionDetails | null>(null);
  const [command, setCommand] = useState("");
  const [historyIndex, setHistoryIndex] = useState(-1);
  const [historyDraft, setHistoryDraft] = useState("");
  const [hiddenCommandIds, setHiddenCommandIds] = useState<Set<string>>(new Set());
  const [interruptedCommands, setInterruptedCommands] = useState<Map<string, string>>(new Map());
  const [localCommands, setLocalCommands] = useState<LocalTerminalCommand[]>([]);
  const [activeSuggestionIndex, setActiveSuggestionIndex] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const outputRef = useRef<HTMLDivElement>(null);
  const localCommandSequence = useRef(0);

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
  const lastLocalCommand = localCommands[localCommands.length - 1];
  useEffect(() => {
    const output = outputRef.current;
    if (output) output.scrollTop = output.scrollHeight;
  }, [session?.commands.length, lastCommand?.output, localCommands.length, lastLocalCommand?.output]);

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

  function recordLocalCommand(value: string, localShell: LocalTerminalCommand["shell"], status: LocalTerminalCommand["status"], output: string) {
    if (!session) return;
    const now = new Date().toISOString();
    setLocalCommands((current) => [...current, {
      id: `local-${++localCommandSequence.current}`,
      sessionId: session.session.id,
      clientId,
      shell: localShell,
      command: value,
      status,
      output,
      exitCode: status === "failed" ? 2 : 0,
      sequence: session.commands.length + localCommands.length + 1,
      requestedBy: session.session.ownerEmail,
      createdAt: now,
      updatedAt: now,
    }]);
    setCommand("");
    setHistoryIndex(-1);
    setHistoryDraft("");
    setActiveSuggestionIndex(0);
    window.setTimeout(() => inputRef.current?.focus(), 0);
  }

  async function sendCommand(event: FormEvent) {
    event.preventDefault();
    const value = command.trim();
    if (!session || !value) return;
    if (/^#help(?:\s|$)/i.test(value)) {
      const hasArguments = value.slice("#help".length).trim().length > 0;
      const availableBofyNames = getBofyModules(skills).map((module) => module.name);
      const output = hasArguments
        ? "Usage: #help"
        : [
          "PREDEFINED TERMINAL COMMANDS",
          "#help — show this command reference.",
          "#bofy <bofy_name> -- <parameter> — stage an enabled BOFY module locally.",
          `Enabled BOFY names: ${availableBofyNames.join(", ") || "(none)"}.`,
          "BOFY names may contain only letters, numbers, and underscores; select a suggestion to insert a safe name.",
          "",
          "While entering #bofy, use ↑/↓ to browse suggestions and Enter or Tab to select one.",
          "Other input is sent to the agent shell. Ctrl+C interrupts waiting locally; Ctrl+L clears the screen.",
          "BOFY staging is a frontend preview only; it is not delivered to or executed by the agent.",
        ].join("\n");
      recordLocalCommand(value, "HELP", hasArguments ? "failed" : "completed", output);
      return;
    }
    if (isBofyInput(value)) {
      const match = value.match(/^#bofy\s+(.+?)\s+--(?:\s*([\s\S]*))?$/i);
      const moduleName = match?.[1]?.trim() ?? "";
      const parameter = match?.[2]?.trim() ?? "";
      const selectedModule = getBofyModules(skills).find((module) => module.name.toLowerCase() === moduleName.toLowerCase());
      let output: string;
      let status: LocalTerminalCommand["status"];
      if (!match) {
        status = "failed";
        output = "Usage: #bofy <bofy_name> -- <parameter>";
      } else if (!/^[A-Za-z0-9_]+$/.test(moduleName)) {
        status = "failed";
        output = "BOFY names can contain only letters, numbers, and underscores. Pick a name from the suggestions.";
      } else if (!selectedModule) {
        status = "failed";
        output = `Unknown BOFY module "${moduleName}". Pick an enabled module from the suggestions.`;
      } else if (!parameter) {
        status = "failed";
        output = "Add a parameter after --. Usage: #bofy <bofy_name> -- <parameter>";
      } else {
        status = "staged";
        output = `BOFY "${selectedModule.name}" (${selectedModule.skill.name}) staged locally for ${hostname}.\nParameters: ${parameter}.\nFrontend preview only — not delivered to or executed by the agent.`;
      }
      recordLocalCommand(value, "BOFY", status, output);
      return;
    }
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
      setHiddenCommandIds(new Set(displayCommands.map((item) => item.id)));
      return;
    }
    if (event.target !== inputRef.current) return;
    if (suggestions.length && event.key === "ArrowDown") {
      event.preventDefault();
      setActiveSuggestionIndex((index) => (index + 1) % suggestions.length);
      return;
    }
    if (suggestions.length && event.key === "ArrowUp") {
      event.preventDefault();
      setActiveSuggestionIndex((index) => (index - 1 + suggestions.length) % suggestions.length);
      return;
    }
    if (suggestions.length && (event.key === "Tab" || event.key === "Enter")) {
      event.preventDefault();
      const selectedSuggestion = suggestions[activeSuggestionIndex] ?? suggestions[0];
      if (selectedSuggestion) selectSuggestion(selectedSuggestion);
      return;
    }
    const history = displayCommands.map((item) => item.command);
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

  const bofySuggestionQuery = command.match(/^#bofy(?:\s+)?(.*)$/i);
  const bofyModules = getBofyModules(skills);
  const suggestions = bofySuggestionQuery && !bofySuggestionQuery[1].includes("--")
    ? bofyModules.filter((module) => module.name.toLowerCase().startsWith(bofySuggestionQuery[1].trim().toLowerCase()))
    : [];

  function selectSuggestion(module: BofyModule) {
    const nextCommand = `#bofy ${module.name} -- `;
    setCommand(nextCommand);
    setActiveSuggestionIndex(0);
    window.setTimeout(() => inputRef.current?.focus(), 0);
  }

  function clearScreen() {
    if (!session) return;
    setHiddenCommandIds(new Set(displayCommands.map((item) => item.id)));
    inputRef.current?.focus();
  }

  const displayCommands: Array<TerminalCommand | LocalTerminalCommand> = [...(session?.commands ?? []), ...localCommands]
    .sort((left, right) => left.createdAt.localeCompare(right.createdAt));
  const visibleCommands = displayCommands.filter((item) => !hiddenCommandIds.has(item.id));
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
        {visibleCommands.length === 0 ? <div className="terminal-empty"><TerminalIcon size={22} /><span>{displayCommands.length ? "Screen cleared" : "Ready for input"}</span><small>Type a command below and press Enter</small></div> : visibleCommands.map((item) => <article key={item.id}>
          <div className="terminal-command-line"><span className="terminal-prompt">{item.shell === "HELP" ? "HELP>" : item.shell === "BOFY" ? "BOFY>" : item.shell === "cmd" ? "C:\\>" : "PS>"}</span><code>{item.command}</code></div>
          <pre>{interruptedCommands.has(item.id) ? `${interruptedCommands.get(item.id) ? `${interruptedCommands.get(item.id)}\n` : ""}⟦Stopped waiting in this terminal. The agent may still be running this command.⟧` : item.output || "Waiting for agent output…"}</pre>
          <small className={`terminal-command-status ${interruptedCommands.has(item.id) ? "interrupted" : item.status}`}><i />{interruptedCommands.has(item.id) ? "interrupted locally" : item.status === "staged" ? "staged locally" : item.status}{!interruptedCommands.has(item.id) && item.exitCode !== null ? ` · exit ${item.exitCode}` : ""}{item.status === "completed" && !interruptedCommands.has(item.id) && <Check size={12} />}{item.status === "staged" && <PackageCheck size={12} />}</small>
        </article>)}
      </div>
      <div className="terminal-input-wrap">
        {suggestions.length > 0 && <div id="terminal-bofy-suggestions" className="terminal-bofy-suggestions" role="listbox" aria-label="BOFY module suggestions">
          <div className="terminal-bofy-suggestions-heading">BOFY modules <small>↑↓ navigate · Enter/Tab select</small></div>
          {suggestions.map((module, index) => <button id={`terminal-bofy-option-${module.skill.id}`} key={module.skill.id} type="button" role="option" aria-selected={index === activeSuggestionIndex} className={index === activeSuggestionIndex ? "active" : ""} onMouseDown={(event) => event.preventDefault()} onClick={() => selectSuggestion(module)}>
            <span><strong>{module.name}</strong><small>{module.skill.name} · {module.skill.description}</small></span><i>{module.skill.category}</i>
          </button>)}
        </div>}
        <form className="terminal-command-form" onSubmit={sendCommand}>
          <span className="terminal-prompt" aria-hidden="true">{prompt}</span>
          <input ref={inputRef} role="combobox" aria-label="Terminal command" aria-autocomplete="list" aria-expanded={suggestions.length > 0} aria-haspopup="listbox" aria-controls="terminal-bofy-suggestions" aria-activedescendant={suggestions[activeSuggestionIndex] ? `terminal-bofy-option-${suggestions[activeSuggestionIndex].skill.id}` : undefined} autoComplete="off" autoCapitalize="off" spellCheck={false} value={command} onChange={(event) => { setCommand(event.target.value); setHistoryIndex(-1); setActiveSuggestionIndex(0); }} placeholder="Command or #bofy <name> -- <parameter>" disabled={busy || session.session.status !== "open"} />
          <button className="terminal-send-button" aria-label="Send command" title="Send command (Enter)" disabled={busy || !command.trim() || session.session.status !== "open"}><CornerDownLeft size={16} /></button>
        </form>
      </div>
      <div className="terminal-footer"><span>{displayCommands.length} command{displayCommands.length === 1 ? "" : "s"} · persistent session</span><span>#bofy &lt;name&gt; -- &lt;parameter&gt; · ↑↓ history · Ctrl+C local interrupt · Ctrl+L clear</span></div>
    </div>}
  </section>;
}
