"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { X, Copy } from "lucide-react";

export function Dialog({ title, children, onClose }: { title: string; children: ReactNode; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    const previous = document.activeElement as HTMLElement | null;
    dialog?.showModal();
    return () => { dialog?.close(); previous?.focus(); };
  }, []);
  return <dialog ref={ref} className="management-dialog" aria-label={title} onCancel={(event) => { event.preventDefault(); onClose(); }} onClick={(event) => { if (event.target === ref.current) onClose(); }}>
    <div className="management-dialog-body">
      <header><h2>{title}</h2><button className="icon-button" aria-label="Close dialog" onClick={onClose}><X size={20} /></button></header>
      {children}
    </div>
  </dialog>;
}

export function ErrorNotice({ error }: { error: string | null }) {
  return error ? <p className="auth-error" role="alert">{error}</p> : null;
}
export function errorMessage(error: unknown) { return error instanceof Error ? error.message : "Request failed"; }
export function dateTime(value?: string) { return value ? new Date(value).toLocaleString() : "—"; }
export function isPending(status: string) { return ["queued", "awaiting approval", "running", "cancelling"].includes(status); }

export function CopyValue({ value, label = "Copy" }: { value: string; label?: string }) {
  const [message, setMessage] = useState("");
  return <span className="copy-value"><button className="secondary-button" onClick={async () => {
    try {
      if (navigator.clipboard?.writeText) await navigator.clipboard.writeText(value);
      else throw new Error("clipboard unavailable");
      setMessage("Copied");
    } catch {
      const field = document.createElement("textarea");
      field.value = value; field.setAttribute("readonly", ""); field.style.position = "fixed"; field.style.opacity = "0";
      document.body.appendChild(field); field.select();
      const copied = document.execCommand("copy");
      field.remove();
      setMessage(copied ? "Copied" : "Select and copy the value manually");
    }
  }}><Copy size={14} />{label}</button><small role="status">{message}</small><code className="copy-value-text">{value}</code></span>;
}

// Sequential polling avoids overlapping requests and is cancelled on close/navigation.
export function useRemote<T>(load: (signal: AbortSignal) => Promise<T>, interval = 0, keepPolling?: (data: T) => boolean) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function run() {
      let more = true;
      try {
        const next = await load(controller.signal);
        if (controller.signal.aborted) return;
        setData(next); setError(null);
        more = keepPolling ? keepPolling(next) : true;
      } catch (reason) { if (!controller.signal.aborted) setError(errorMessage(reason)); }
      if (!controller.signal.aborted && interval && more) {
        timer = setTimeout(() => { void run(); }, interval);
      }
    }
    void run();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [load, interval, revision, keepPolling]);
  return { data, error, refresh: () => setRevision((value) => value + 1) };
}
