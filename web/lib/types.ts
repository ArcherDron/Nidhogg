export type View = "overview" | "agent" | "fleet" | "operations" | "listeners" | "skills" | "administrators" | "audit";
export type UserRole = "Superuser" | "Normal user";

export interface Client {
  id: string;
  hostname: string;
  ipAddress: string;
  os: string;
  status: "online" | "offline" | "attention";
  risk: "low" | "guarded" | "elevated" | "unknown";
  cpu: number;
  memory: number;
  lastSeen: string;
  agentBuild: string;
  listenerId?: string;
}

export interface Skill {
  id: number;
  name: string;
  description: string;
  category: string;
  riskLevel: string;
  enabled: boolean;
  updatedAt?: string;
}

export interface Administrator {
  id: number;
  name: string;
  email: string;
  role: UserRole;
  status: string;
  lastActive?: string;
  createdAt?: string;
}

export interface CommandJob {
  id: string;
  command: string;
  scope: "client" | "all";
  targetId?: string;
  targetCount: number;
  status: string;
  requestedBy: string;
  createdAt: string;
  approvedBy?: string;
  approvedAt?: string;
  finishedAt?: string;
  updatedAt?: string;
}

export interface AuditEvent {
  id: number;
  actor: string;
  action: string;
  resource: string;
  createdAt: string;
}

export interface CommandExecution {
  id: string;
  jobId: string;
  clientId: string;
  hostname: string;
  status: string;
  output: string;
  exitCode: number | null;
  sequence: number;
  startedAt?: string;
  finishedAt?: string;
  updatedAt: string;
}

export interface CommandDetails { job: CommandJob; executions: CommandExecution[] }
export interface ClientTelemetry { id: number; clientId: string; cpu: number; memory: number; status: string; createdAt: string }
export interface ClientDetails { client: Client; telemetry: ClientTelemetry[]; commands: CommandJob[]; sampleLimit: number }
export interface TerminalCapabilities { clientId: string; hostname: string; shells: string[] }
export interface TerminalSession { id: string; clientId: string; ownerEmail: string; shell: string; status: string; createdBy: string; createdAt: string; closedAt?: string; updatedAt: string }
export interface TerminalCommand { id: string; sessionId: string; clientId: string; shell: string; command: string; status: string; output: string; exitCode: number | null; sequence: number; requestedBy: string; createdAt: string; startedAt?: string; finishedAt?: string; updatedAt: string }
export interface TerminalSessionDetails { session: TerminalSession; commands: TerminalCommand[] }
export type FileOperation = "list" | "upload" | "download" | "archive" | "unarchive" | "execute";
export interface FileJob { id: string; clientId: string; operation: FileOperation; path: string; destination?: string; archivePath?: string; status: string; result?: string; error?: string; requestedBy: string; sequence: number; createdAt: string; startedAt?: string; finishedAt?: string; updatedAt: string }
export interface FileEntry { name: string; path: string; kind: "directory" | "file"; size?: number; modifiedAt?: string; extension?: string }
export interface EnrollmentToken {
  id: string;
  listenerId: string;
  ownerEmail: string;
  createdBy: string;
  expiresAt: string;
  usedAt?: string;
  revokedAt?: string;
  createdAt: string;
}
export interface InvitationDelivery { url: string; expiresAt: string; delivery: "sent" | "manual" | "failed"; email: string }
export interface ListenerInput {
  name: string;
  protocol: ListenerProtocol;
  bindAddress: string;
  port: number;
  publicHost: string;
  tlsMode: ListenerTLSMode;
  parameters: Record<string, unknown>;
}

export type ListenerProtocol = "https" | "wss" | "quic";
export type ListenerTLSMode = "automatic" | "provided" | "external";

export interface Listener {
  id: string;
  name: string;
  protocol: ListenerProtocol;
  status: string;
  bindAddress: string;
  port: number;
  publicHost: string;
  tlsMode: ListenerTLSMode;
  certificateStatus: "missing" | "uploaded" | "not_required";
  certificateFileName?: string;
  privateKeyFileName?: string;
  certificateFileSize?: number;
  privateKeyFileSize?: number;
  parameters: Record<string, unknown>;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface Macro {
  id: number;
  name: string;
  kind: "macro" | "variable";
  description: string;
  template: string;
  enabled: boolean;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface ChatMessage {
  id: number;
  role: "user" | "assistant";
  content: string;
  createdAt: string;
}

export interface DashboardData {
  endpoints: { total: number; online: number; attention: number };
  openCommands: number;
  threatLevel: string;
  telemetry: Array<{ label: string; healthy: number; signals: number }>;
  updatedAt: string;
}

export interface AgentStatus {
  connected: boolean;
  mode: string;
  model: string;
}
