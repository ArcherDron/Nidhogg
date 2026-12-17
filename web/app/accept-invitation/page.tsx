"use client";

import { useState, type FormEvent } from "react";
import Link from "next/link";
import { api } from "@/lib/api";

export default function AcceptInvitation() {
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  async function submit(event: FormEvent) {
    event.preventDefault(); setError("");
    if (password !== confirm) { setError("Passwords do not match"); return; }
    const token = new URLSearchParams(window.location.hash.slice(1)).get("token");
    if (!token) { setError("Invitation link is missing its token"); return; }
    setBusy(true);
    try {
      await api.acceptInvitation(token, password);
      window.history.replaceState(null, "", "/accept-invitation");
      setPassword(""); setConfirm(""); setDone(true);
    } catch (reason) { setError(reason instanceof Error ? reason.message : "Could not accept invitation"); }
    finally { setBusy(false); }
  }
  return <main className="auth-shell"><section className="auth-card"><span className="auth-eyebrow">NIDHOGG / OPERATOR ACCESS</span><h1>{done ? "Account activated" : "Accept invitation"}</h1>
    {done ? <><p>Your password is set. You can now sign in.</p><Link className="primary-button auth-submit" href="/">Go to sign in →</Link></> : <form onSubmit={submit}>
      <div className="form-group"><label htmlFor="password">Set password</label><input id="password" type="password" autoComplete="new-password" minLength={8} maxLength={72} required value={password} onChange={(e) => setPassword(e.target.value)} /></div>
      <div className="form-group"><label htmlFor="confirm">Confirm password</label><input id="confirm" type="password" autoComplete="new-password" required value={confirm} onChange={(e) => setConfirm(e.target.value)} /></div>
      {error && <p className="auth-error" role="alert">{error}</p>}
      <button className="primary-button auth-submit" disabled={busy}>{busy ? "Activating…" : "Activate account"}</button>
    </form>}
  </section></main>;
}
