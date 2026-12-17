"use client";

import { useCallback, useState, type FormEvent } from "react";
import { api } from "@/lib/api";
import type { EnrollmentToken, Listener } from "@/lib/types";
import { CopyValue, dateTime, Dialog, ErrorNotice, errorMessage, useRemote } from "./management-ui";

function tokenStatus(token: EnrollmentToken) {
  if (token.revokedAt) return "revoked";
  if (token.usedAt) return "used";
  if (new Date(token.expiresAt).getTime() <= Date.now()) return "expired";
  return "ready";
}

export function EnrollmentDialog({ listeners, onClose }: { listeners: Listener[]; onClose: () => void }) {
  const active = listeners.filter((listener) => listener.status === "active");
  const [listenerId, setListenerId] = useState(active[0]?.id ?? "");
  const [expiry, setExpiry] = useState(60);
  const [issued, setIssued] = useState<{ token: string; enrollment: EnrollmentToken } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const load = useCallback((signal: AbortSignal) => api.enrollmentTokens(signal), []);
  const remote = useRemote(load, 30000);
  async function generate(event: FormEvent) {
    event.preventDefault(); setBusy(true); setError(null); setIssued(null);
    try { setIssued(await api.createEnrollmentToken(listenerId, expiry)); remote.refresh(); }
    catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }
  async function revoke(id: string) {
    setBusy(true); setError(null);
    try { await api.revokeEnrollmentToken(id); if (issued?.enrollment.id === id) setIssued(null); remote.refresh(); }
    catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }
  return <Dialog title="Agent enrollment" onClose={onClose}>
    <p className="management-note">Single-use tokens enroll one agent under the selected listener’s owner. The credential is shown once.</p>
    <form className="management-form" onSubmit={generate}>
      <label>Active listener<select required value={listenerId} onChange={(e) => setListenerId(e.target.value)}><option value="" disabled>Select a listener</option>{active.map((listener) => <option key={listener.id} value={listener.id}>{listener.name} · {listener.createdBy}</option>)}</select></label>
      {active.length === 0 && <p>Activate a listener in Transport listeners first.</p>}
      <label>Expires in<select value={expiry} onChange={(e) => setExpiry(Number(e.target.value))}><option value={15}>15 minutes</option><option value={60}>1 hour</option><option value={1440}>24 hours</option></select></label>
      <button className="primary-button" disabled={busy || !listenerId}>{busy ? "Working…" : "Generate bootstrap token"}</button>
    </form>
    <ErrorNotice error={error ?? remote.error} />
    {issued && <div className="issued-secret"><label className="management-label">Bootstrap token<input readOnly value={issued.token} onFocus={(e) => e.target.select()} /></label><CopyValue value={issued.token} label="Copy token" /><p>Expires {dateTime(issued.enrollment.expiresAt)}. Submit to <code>POST /api/v1/device/enroll</code> with hostname, OS and agent build.</p></div>}
    <h3>Recent tokens</h3>
    <div className="management-list">{remote.data?.map((token) => <div key={token.id} className="management-list-row"><div><strong>{listeners.find((item) => item.id === token.listenerId)?.name ?? token.listenerId}</strong><small>{tokenStatus(token)} · expires {dateTime(token.expiresAt)}</small><small>{token.ownerEmail}</small></div>{tokenStatus(token) === "ready" && <button className="secondary-button" disabled={busy} onClick={() => void revoke(token.id)}>Revoke</button>}</div>)}</div>
    {remote.data?.length === 0 && <p>No tokens generated yet.</p>}
  </Dialog>;
}
