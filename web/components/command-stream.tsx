"use client";

import { useCallback, useState, type Dispatch, type SetStateAction } from "react";
import { api } from "@/lib/api";
import type { CommandJob, CommandDetails } from "@/lib/types";
import { dateTime, Dialog, ErrorNotice, errorMessage, isPending, useRemote } from "./management-ui";

const pollCommand = (data: CommandDetails) => isPending(data.job.status);

export function CommandStream({ commands, setCommands, actor, superuser }: { commands: CommandJob[]; setCommands: Dispatch<SetStateAction<CommandJob[]>>; actor: string; superuser: boolean }) {
  const [selected, setSelected] = useState<string | null>(null);
  const [filter, setFilter] = useState("all");
  const load = useCallback(async (signal: AbortSignal) => {
    const jobs = await api.commands(signal);
    if (!signal.aborted) setCommands(jobs);
    return jobs;
  }, [setCommands]);
  const remote = useRemote(load, 5000);
  const visible = commands.filter((job) => filter === "all" || job.status === filter);
  return <aside className="panel jobs-panel">
    <div className="panel-header"><div><span>OPERATION STREAM</span><h2>Recent operations</h2></div><button className="secondary-button" onClick={remote.refresh}>Refresh</button></div>
    <div className="management-section">
      <label className="management-label">Status filter<select value={filter} onChange={(e) => setFilter(e.target.value)}>{["all", "awaiting approval", "queued", "running", "cancelling", "completed", "failed", "cancelled"].map((status) => <option key={status}>{status}</option>)}</select></label>
      <small className="management-note">Latest 20 jobs · refreshes every 5 seconds</small>
      <ErrorNotice error={remote.error} />
      {visible.length === 0 && <p className="empty-state">No operations match this view.</p>}
      <div className="management-list">{visible.map((job) => <button className="job-detail-button" key={job.id} onClick={() => setSelected(job.id)}><strong>{job.command}</strong><span>{job.status} · {job.targetCount} target{job.targetCount === 1 ? "" : "s"}</span><small>{dateTime(job.createdAt)} · View output →</small></button>)}</div>
    </div>
    {selected && <CommandOutput key={selected} id={selected} actor={actor} superuser={superuser} onChanged={(job) => { setCommands((jobs) => jobs.map((item) => item.id === job.id ? job : item)); remote.refresh(); }} onClose={() => setSelected(null)} />}
  </aside>;
}

export function CommandOutput({ id, actor, superuser, onChanged, onClose }: { id: string; actor: string; superuser: boolean; onChanged: (job: CommandJob) => void; onClose: () => void }) {
  const load = useCallback((signal: AbortSignal) => api.command(id, signal), [id]);
  const remote = useRemote(load, 2000, pollCommand);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const job = remote.data?.job;
  async function act(action: "approve" | "cancel") {
    setBusy(true); setError(null);
    try { onChanged(await api.commandAction(id, action)); remote.refresh(); }
    catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }
  return <Dialog title="Operation details & output" onClose={onClose}>
    <ErrorNotice error={error ?? remote.error} />
    {!job ? <p>{remote.error ? "Could not load operation." : "Loading operation…"}</p> : <>
      <dl className="detail-grid">
        <div><dt>Status</dt><dd>{job.status}</dd></div><div><dt>Targets</dt><dd>{job.targetCount}</dd></div>
        <div><dt>Requested by</dt><dd>{job.requestedBy}</dd></div><div><dt>Approved by</dt><dd>{job.approvedBy || "Not approved"}</dd></div>
        <div><dt>Created</dt><dd>{dateTime(job.createdAt)}</dd></div><div><dt>Finished</dt><dd>{dateTime(job.finishedAt)}</dd></div>
      </dl>
      <pre className="output-block">{job.command}</pre>
      <div className="management-actions">
        {job.status === "awaiting approval" && <button className="primary-button" disabled={busy || !superuser || job.requestedBy === actor} onClick={() => void act("approve")}>Approve operation</button>}
        {isPending(job.status) && job.status !== "cancelling" && <button className="secondary-button" disabled={busy} onClick={() => void act("cancel")}>Cancel operation</button>}
        <button className="secondary-button" onClick={remote.refresh}>Refresh output</button>
      </div>
      {job.status === "awaiting approval" && <p className="management-note">Approval requires a different superuser.</p>}
      {job.status === "cancelling" && <p className="management-note">Cancellation requested. Running agents must acknowledge before the operation becomes cancelled.</p>}
      <p className="management-note">{isPending(job.status) ? "Output refreshes every 2 seconds. Queued tasks wait for an enrolled agent to claim them." : "Operation finished. Automatic output polling stopped."}</p>
      {remote.data?.executions.map((task) => <section key={task.id} className="execution-result">
        <h3>{task.hostname}</h3><p className="management-note">{task.status} · Exit code: {task.exitCode ?? "—"} · Updated {dateTime(task.updatedAt)}</p>
        <pre className="output-block" aria-label={`Output from ${task.hostname}`}>{task.output || "No output received."}</pre>
      </section>)}
      {remote.data?.executions.length === 0 && <p>No execution records.</p>}
    </>}
  </Dialog>;
}
