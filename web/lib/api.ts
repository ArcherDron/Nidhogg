import type { Administrator, AgentStatus, AuditEvent, ChatMessage, Client, ClientDetails, CommandJob, CommandDetails, DashboardData, EnrollmentToken, FileJob, FileOperation, InvitationDelivery, Listener, ListenerInput, Macro, Skill, TerminalCapabilities, TerminalCommand, TerminalSession, TerminalSessionDetails, UserRole } from "./types";

const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1";
export class ApiError extends Error {
  constructor(message: string, public status: number) { super(message); }
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const isMultipart = typeof FormData !== "undefined" && options?.body instanceof FormData;
  const response = await fetch(`${API_URL}${path}`, {
    ...options,
    credentials: "include",
    cache: "no-store",
    headers: isMultipart ? { ...options?.headers } : { "Content-Type": "application/json", ...options?.headers },
  });
  if (!response.ok) {
    const payload = await response.json().catch(() => ({ error: `Request failed (${response.status})` }));
    if (response.status === 401 && path !== "/auth/login" && path !== "/auth/accept-invitation" && typeof window !== "undefined") {
      window.dispatchEvent(new Event("nidhogg:session-expired"));
    }
    throw new ApiError(payload.error ?? `Request failed with status ${response.status}`, response.status);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export const api = {
  login: (email: string, password: string) =>
    request<Administrator>("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) }),
  me: () => request<Administrator>("/auth/me"),
  logout: () => request<void>("/auth/logout", { method: "POST" }),
  dashboard: () => request<DashboardData>("/dashboard"),
  clients: () => request<Client[]>("/clients"),
  skills: () => request<Skill[]>("/skills"),
  administrators: () => request<Administrator[]>("/administrators"),
  auditEvents: (actor?: string, signal?: AbortSignal) => request<AuditEvent[]>(`/audit-events${actor ? `?actor=${encodeURIComponent(actor)}` : ""}`, { signal }),
  commands: (signal?: AbortSignal) => request<CommandJob[]>("/commands", { signal }),
  listeners: () => request<Listener[]>("/listeners"),
  createListener: (payload: ListenerInput) => request<Listener>("/listeners", { method: "POST", body: JSON.stringify(payload) }),
  listener: (id: string, signal?: AbortSignal) => request<Listener>(`/listeners/${id}`, { signal }),
  buildListenerAgent: async (id: string) => {
    const response = await fetch(`${API_URL}/listeners/${encodeURIComponent(id)}/agent-build`, { method: "POST", credentials: "include", cache: "no-store" });
    if (!response.ok) {
      const payload = await response.json().catch(() => ({ error: `Build failed (${response.status})` }));
      if (response.status === 401 && typeof window !== "undefined") window.dispatchEvent(new Event("nidhogg:session-expired"));
      throw new ApiError(payload.error ?? `Build failed (${response.status})`, response.status);
    }
    return response.blob();
  },
  updateListener: (id: string, payload: ListenerInput) => request<Listener>(`/listeners/${id}`, { method: "PATCH", body: JSON.stringify(payload) }),
  listenerAction: (id: string, action: "activate" | "disable") => request<Listener>(`/listeners/${id}/${action}`, { method: "POST" }),
  deleteListener: (id: string) => request<void>(`/listeners/${id}`, { method: "DELETE" }),
  command: (id: string, signal?: AbortSignal) => request<CommandDetails>(`/commands/${id}`, { signal }),
  commandAction: (id: string, action: "approve" | "cancel") => request<CommandJob>(`/commands/${id}/${action}`, { method: "POST" }),
  client: (id: string, hours: number, signal?: AbortSignal) => request<ClientDetails>(`/clients/${id}?hours=${hours}`, { signal }),
  terminalCapabilities: (id: string, signal?: AbortSignal) => request<TerminalCapabilities>(`/clients/${id}/terminal/capabilities`, { signal }),
  createTerminalSession: (id: string, shell: string) => request<TerminalSession>(`/clients/${id}/terminal/sessions`, { method: "POST", body: JSON.stringify({ shell }) }),
  terminalSession: (id: string, signal?: AbortSignal) => request<TerminalSessionDetails>(`/terminal/sessions/${id}`, { signal }),
  createTerminalCommand: (id: string, command: string) => request<TerminalCommand>(`/terminal/sessions/${id}/commands`, { method: "POST", body: JSON.stringify({ command }) }),
  closeTerminalSession: (id: string) => request<TerminalSession>(`/terminal/sessions/${id}/close`, { method: "POST" }),
  fileJobs: (id: string, signal?: AbortSignal) => request<FileJob[]>(`/clients/${id}/files/jobs`, { signal }),
  createFileJob: (id: string, operation: FileOperation, path: string, destination?: string, archivePath?: string) =>
    request<FileJob>(`/clients/${id}/files/jobs`, { method: "POST", body: JSON.stringify({ operation, path, destination, archivePath }) }),
  fileJob: (id: string, signal?: AbortSignal) => request<FileJob>(`/files/jobs/${id}`, { signal }),
  enrollmentTokens: (signal?: AbortSignal) => request<EnrollmentToken[]>("/enrollment-tokens", { signal }),
  createEnrollmentToken: (listenerId: string, expiresInMinutes: number) => request<{ enrollment: EnrollmentToken; token: string }>("/enrollment-tokens", { method: "POST", body: JSON.stringify({ listenerId, expiresInMinutes }) }),
  revokeEnrollmentToken: (id: string) => request<void>(`/enrollment-tokens/${id}`, { method: "DELETE" }),
  updateAdministrator: (id: number, payload: { role?: UserRole; status?: string }) => request<Administrator>(`/administrators/${id}`, { method: "PATCH", body: JSON.stringify(payload) }),
  resendInvitation: (id: number) => request<InvitationDelivery>(`/administrators/${id}/invitation`, { method: "POST" }),
  acceptInvitation: (token: string, password: string) => request<void>("/auth/accept-invitation", { method: "POST", body: JSON.stringify({ token, password }) }),
  uploadListenerCertificates: (id: string, certificate: File, privateKey: File) => {
    const body = new FormData();
    body.append("certificate", certificate);
    body.append("privateKey", privateKey);
    return request<Listener>(`/listeners/${id}/certificates`, { method: "POST", body });
  },
  macros: () => request<Macro[]>("/macros"),
  messages: () => request<ChatMessage[]>("/agent/messages"),
  agentStatus: () => request<AgentStatus>("/agent/status"),
  updateSkill: (id: number, enabled: boolean) =>
    request<Skill>(`/skills/${id}`, { method: "PATCH", body: JSON.stringify({ enabled }) }),
  createAdministrator: (payload: { name: string; email: string; password: string; role: string; status?: string }) =>
    request<Administrator>("/administrators", { method: "POST", body: JSON.stringify(payload) }),
  createCommand: (payload: { command: string; scope: "client" | "all"; targetId?: string }) =>
    request<CommandJob>("/commands", { method: "POST", body: JSON.stringify(payload) }),
  chat: (message: string) =>
    request<{ message: ChatMessage; source: string }>("/agent/chat", {
      method: "POST",
      body: JSON.stringify({ message }),
    }),
};
