"use client";

import { useState } from "react";
import { api } from "@/lib/api";
import type { Administrator, InvitationDelivery, UserRole } from "@/lib/types";
import { CopyValue, dateTime, Dialog, ErrorNotice, errorMessage } from "./management-ui";

export function OperatorDetails({ operator, actorId, onSaved, onClose }: { operator: Administrator; actorId: number; onSaved: (operator: Administrator) => void; onClose: () => void }) {
  const [role, setRole] = useState(operator.role);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [invitation, setInvitation] = useState<InvitationDelivery | null>(null);
  async function update(payload: { role?: UserRole; status?: string }) {
    setBusy(true); setError(null);
    try {
      const saved = await api.updateAdministrator(operator.id, payload);
      onSaved(saved);
      if (operator.id === actorId) window.location.reload();
    } catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }
  async function resend() {
    setBusy(true); setError(null); setInvitation(null);
    try { setInvitation(await api.resendInvitation(operator.id)); }
    catch (reason) { setError(errorMessage(reason)); }
    finally { setBusy(false); }
  }
  return <Dialog title={`Manage ${operator.name}`} onClose={onClose}>
    <dl className="detail-grid"><div><dt>Email</dt><dd>{operator.email}</dd></div><div><dt>Status</dt><dd>{operator.status}</dd></div><div><dt>Last active</dt><dd>{dateTime(operator.lastActive)}</dd></div><div><dt>Created</dt><dd>{dateTime(operator.createdAt)}</dd></div></dl>
    <CopyValue value={operator.email} label="Copy email" />
    <form className="management-form" onSubmit={(event) => { event.preventDefault(); void update({ role }); }}>
      <label>Account role<select value={role} onChange={(e) => setRole(e.target.value as UserRole)}><option>Normal user</option><option>Superuser</option></select></label>
      <button className="primary-button" disabled={busy || role === operator.role}>Save role</button>
    </form>
    <p className="management-note">Role and status changes end existing operator sessions.</p>
    <div className="management-actions">
      <button className="secondary-button" disabled={busy} onClick={() => void update({ status: operator.status === "disabled" ? "active" : "disabled" })}>{operator.status === "disabled" ? "Enable account" : "Disable account"}</button>
      {operator.status === "invited" && <button className="secondary-button" disabled={busy} onClick={() => void resend()}>Resend invitation</button>}
    </div>
    <ErrorNotice error={error} />
    {invitation && <div className="issued-secret">
      <p role="status">{invitation.delivery === "sent" ? `Invitation emailed to ${invitation.email}.` : invitation.delivery === "failed" ? "Email delivery failed. Share this link manually." : "Email is not configured. Share this invitation link manually."}</p>
      <label className="management-label">Invitation link<input readOnly value={invitation.url} onFocus={(e) => e.target.select()} /></label><CopyValue value={invitation.url} label="Copy invitation" />
      <p>Expires {dateTime(invitation.expiresAt)}. Previous invitation links have been invalidated.</p>
    </div>}
  </Dialog>;
}
