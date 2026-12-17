"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { ChevronRight, File, Folder, Grid2X2, List, MoreHorizontal, RefreshCw } from "lucide-react";
import { api } from "@/lib/api";
import type { FileEntry, FileJob, FileOperation } from "@/lib/types";
import { ErrorNotice, dateTime, errorMessage, useRemote } from "./management-ui";

type ViewMode = "details" | "tiles";

function parseEntries(job?: FileJob): FileEntry[] {
  if (!job?.result) return [];
  try {
    const parsed = JSON.parse(job.result) as { entries?: FileEntry[] } | FileEntry[];
    const entries = Array.isArray(parsed) ? parsed : parsed.entries;
    return Array.isArray(entries) ? entries.filter((entry) => entry?.name && entry?.path && (entry.kind === "directory" || entry.kind === "file")) : [];
  } catch {
    return [];
  }
}

function formatSize(size?: number) {
  if (size === undefined) return "—";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  if (size < 1024 * 1024 * 1024) return `${(size / 1024 / 1024).toFixed(1)} MB`;
  return `${(size / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

export function FileManager({ clientId }: { clientId: string }) {
  const [path, setPath] = useState("C:\\");
  const [view, setView] = useState<ViewMode>("details");
  const [selected, setSelected] = useState<FileEntry | null>(null);
  const [menu, setMenu] = useState<string | null>(null);
  const [pendingList, setPendingList] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback((signal: AbortSignal) => api.fileJobs(clientId, signal), [clientId]);
  const remote = useRemote(load, 2500);
  const jobs = remote.data ?? [];
  const listJob = pendingList ? jobs.find((job) => job.id === pendingList) : undefined;
  const entries = useMemo(() => parseEntries(listJob), [listJob]);

  async function requestList(nextPath = path) {
    setBusy(true); setError(null); setSelected(null); setMenu(null);
    try {
      const job = await api.createFileJob(clientId, "list", nextPath);
      setPath(nextPath); setPendingList(job.id); remote.refresh();
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }

  async function queue(operation: FileOperation, entry = selected) {
    if (!entry) return;
    setBusy(true); setError(null); setMenu(null);
    try {
      await api.createFileJob(clientId, operation, entry.path, undefined, operation === "archive" || operation === "unarchive" ? `${entry.path}.zip` : undefined);
      remote.refresh();
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }

  useEffect(() => {
    if (pendingList && listJob && ["completed", "failed", "cancelled"].includes(listJob.status)) {
      if (listJob.status !== "completed" && listJob.error) setError(listJob.error);
    }
  }, [listJob, pendingList]);

  const crumbs = path.split(/[\\/]/).filter(Boolean);
  return <section className="file-manager panel">
    <div className="section-heading"><div><span className="eyebrow">REMOTE FILESYSTEM</span><h3>File manager</h3></div><div className="file-view-toggle"><button className={view === "details" ? "active" : ""} aria-label="Details view" onClick={() => setView("details")}><List size={15} /></button><button className={view === "tiles" ? "active" : ""} aria-label="Icon view" onClick={() => setView("tiles")}><Grid2X2 size={15} /></button></div></div>
    <p className="management-note">Browse the agent filesystem. Actions are sent to the agent as audited jobs.</p>
    <ErrorNotice error={error || remote.error} />
    <div className="file-toolbar"><button className="secondary-button" disabled={busy} onClick={() => void requestList()}><RefreshCw size={14} /> Refresh</button><nav className="file-breadcrumb" aria-label="Current path"><button onClick={() => void requestList("C:\\")}>This PC</button>{crumbs.map((crumb, index) => <span key={`${crumb}-${index}`}><ChevronRight size={13} /><button onClick={() => void requestList(`${crumbs.slice(0, index + 1).join("\\")}\\`)}>{crumb}</button></span>)}</nav></div>
    <div className={view === "details" ? "file-entries details" : "file-entries tiles"} onClick={() => setMenu(null)}>
      {view === "details" && <div className="file-entry-header"><span>Name</span><span>Type</span><span>Size</span><span>Modified</span><span /></div>}
      {entries.map((entry) => <div key={entry.path} className={`file-entry ${selected?.path === entry.path ? "selected" : ""}`} onClick={(event) => { event.stopPropagation(); setSelected(entry); }} onDoubleClick={() => entry.kind === "directory" ? void requestList(entry.path) : void queue("download", entry)}>
        <div className="file-entry-name">{entry.kind === "directory" ? <Folder size={18} /> : <File size={18} />}<strong>{entry.name}</strong></div>
        {view === "details" && <><span>{entry.kind === "directory" ? "File folder" : entry.extension || "File"}</span><span>{entry.kind === "directory" ? "—" : formatSize(entry.size)}</span><span>{dateTime(entry.modifiedAt)}</span></>}
        {view === "tiles" && <small>{entry.kind === "directory" ? "Folder" : formatSize(entry.size)}</small>}
        <div className="file-entry-menu"><button aria-label={`Actions for ${entry.name}`} onClick={(event) => { event.stopPropagation(); setSelected(entry); setMenu(menu === entry.path ? null : entry.path); }}><MoreHorizontal size={17} /></button>{menu === entry.path && <div className="file-context-menu" onClick={(event) => event.stopPropagation()}>{entry.kind === "directory" && <button onClick={() => void requestList(entry.path)}>Open</button>}<button onClick={() => void queue("download", entry)}>Download</button><button onClick={() => void queue("archive", entry)}>Archive ZIP</button>{entry.kind === "file" && <button onClick={() => void queue("execute", entry)}>Execute</button>}</div>}</div>
      </div>)}
      {!entries.length && <div className="file-empty"><Folder size={28} /><p>{listJob?.status === "queued" || listJob?.status === "running" ? "Waiting for the agent to return this folder…" : "No directory listing received yet."}</p><small>Use Refresh to request the current folder from the agent.</small></div>}
    </div>
    <div className="file-manager-footer"><span>{entries.length} object{entries.length === 1 ? "" : "s"} · {selected ? `Selected: ${selected.name}` : "Nothing selected"}</span><span>{pendingList ? `Listing job ${listJob?.status ?? "queued"}` : "No listing requested"}</span></div>
    <h4>Recent file jobs</h4>
    <div className="management-list">{jobs.slice(0, 8).map((job) => <div className="management-list-row" key={job.id}><div><strong>{job.operation} · {job.path}</strong><small>{job.status} · {dateTime(job.createdAt)}{job.error ? ` · ${job.error}` : ""}</small></div></div>)}</div>
  </section>;
}
