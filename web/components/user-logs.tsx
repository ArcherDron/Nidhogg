"use client";

import { useCallback, useMemo, useState } from "react";
import { RefreshCw, Search } from "lucide-react";
import { api } from "@/lib/api";
import type { AuditEvent } from "@/lib/types";
import { dateTime, ErrorNotice, useRemote } from "./management-ui";

export function UserLogs() {
  const [query, setQuery] = useState("");
  const load = useCallback((signal: AbortSignal) => api.auditEvents(undefined, signal), []);
  const remote = useRemote(load);
  const events = useMemo(() => {
    const normalized = query.trim().toLowerCase();
    return (remote.data ?? []).filter((event) => !normalized || [event.actor, event.action, event.resource].some((value) => value.toLowerCase().includes(normalized)));
  }, [query, remote.data]);

  return <section className="user-logs-panel panel">
    <div className="panel-header"><div><span>SUPERUSER AUDIT</span><h2>User activity logs</h2></div><button className="secondary-button" onClick={remote.refresh}><RefreshCw size={14} /> Refresh</button></div>
    <p className="management-note">Audited user and system actions, newest first. The API limits this view to the 500 most recent events.</p>
    <div className="table-toolbar"><div className="search-field"><Search size={16} /><input aria-label="Search user logs" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Filter by actor, action, or resource" /></div><span className="user-logs-count">{events.length} events</span></div>
    <ErrorNotice error={remote.error} />
    {remote.data === null ? <p className="empty-state">{remote.error ? "Could not load activity logs." : "Loading activity logs…"}</p> : events.length === 0 ? <p className="empty-state">{query ? "No logs match this filter." : "No audit events have been recorded yet."}</p> : <div className="user-logs-table-wrap"><table className="management-table user-logs-table">
      <thead><tr><th>Time</th><th>Actor</th><th>Action</th><th>Resource</th></tr></thead>
      <tbody>{events.map((event: AuditEvent) => <tr key={event.id}><td>{dateTime(event.createdAt)}</td><td>{event.actor}</td><td><code>{event.action}</code></td><td><code>{event.resource || "—"}</code></td></tr>)}</tbody>
    </table></div>}
  </section>;
}
