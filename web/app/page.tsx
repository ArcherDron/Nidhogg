"use client";

import {
  Activity,
  Bot,
  BrainCircuit,
  Check,
  ChevronDown,
  CircleAlert,
  Clock3,
  Crosshair,
  Cpu,
  Ellipsis,
  Eye,
  Fingerprint,
  Gauge,
  HardDrive,
  History,
  LayoutDashboard,
  LockKeyhole,
  Menu,
  Network,
  Plus,
  Radio,
  RefreshCw,
  Search,
  Send,
  Server,
  Settings2,
  SlidersHorizontal,
  Sparkles,
  Terminal,
  UserCog,
  Users,
  Wifi,
  WifiOff,
  X,
  Zap,
} from "lucide-react";
import Image from "next/image";
import { FormEvent, ReactNode, useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import { api, ApiError } from "@/lib/api";
import { ListenerDetails } from "@/components/listener-details";
import { CommandStream } from "@/components/command-stream";
import { EnrollmentDialog } from "@/components/enrollment";
import { OperatorDetails } from "@/components/operator-details";
import { AgentDetails } from "@/components/agent-details";
import { UserLogs } from "@/components/user-logs";
import type { Administrator, AgentStatus, ChatMessage, Client, CommandJob, DashboardData, Listener, ListenerProtocol, ListenerTLSMode, Macro, Skill, View } from "@/lib/types";

const now = new Date().toISOString();

const previewClients: Client[] = [
  { id: "clt-aurora-01", hostname: "WS-FIN-042", ipAddress: "10.24.8.42", os: "Windows 11 Pro", status: "online", risk: "low", cpu: 18, memory: 46, lastSeen: now, agentBuild: "2.4.1" },
  { id: "clt-aurora-02", hostname: "SRV-DC-01", ipAddress: "10.24.0.10", os: "Windows Server 2022", status: "online", risk: "guarded", cpu: 31, memory: 64, lastSeen: now, agentBuild: "2.4.1" },
  { id: "clt-aurora-03", hostname: "WS-OPS-117", ipAddress: "10.24.12.117", os: "Windows 10 Enterprise", status: "attention", risk: "elevated", cpu: 76, memory: 82, lastSeen: now, agentBuild: "2.3.8" },
  { id: "clt-aurora-04", hostname: "WS-ENG-208", ipAddress: "10.24.16.208", os: "Windows 11 Pro", status: "online", risk: "low", cpu: 12, memory: 38, lastSeen: now, agentBuild: "2.4.1" },
  { id: "clt-aurora-05", hostname: "SRV-FILE-02", ipAddress: "10.24.0.24", os: "Windows Server 2019", status: "offline", risk: "unknown", cpu: 0, memory: 0, lastSeen: now, agentBuild: "2.3.8" },
];

const previewListeners: Listener[] = [
  { id: "lst-aurora-https", name: "Primary HTTPS ingress", protocol: "https", status: "draft", bindAddress: "0.0.0.0", port: 8443, publicHost: "control.nidhogg.local", tlsMode: "external", certificateStatus: "missing", parameters: { path: "/agent/connect", idleTimeoutSeconds: 90, maxBodyBytes: 1048576 }, createdBy: "alex@nidhogg.local", createdAt: now, updatedAt: now },
  { id: "lst-aurora-wss", name: "Realtime WSS channel", protocol: "wss", status: "draft", bindAddress: "127.0.0.1", port: 9443, publicHost: "stream.nidhogg.local", tlsMode: "automatic", certificateStatus: "not_required", parameters: { path: "/realtime", pingIntervalSeconds: 25, maxMessageBytes: 262144 }, createdBy: "alex@nidhogg.local", createdAt: now, updatedAt: now },
];

const previewMacros: Macro[] = [
  { id: 1, name: "agent.id", kind: "variable", description: "The enrolled agent identity at connection time.", template: "{{ agent.id }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 2, name: "request.job_type", kind: "variable", description: "The type of work requested from the agent.", template: "{{ request.job_type }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 3, name: "request.job_id", kind: "variable", description: "The identifier of the current request.", template: "{{ request.job_id }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 4, name: "request.data", kind: "variable", description: "The request payload supplied to the agent.", template: "{{ request.data }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 5, name: "answer.job_id", kind: "variable", description: "The job identifier returned in an agent answer.", template: "{{ answer.job_id }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 6, name: "answer.data", kind: "variable", description: "The response payload returned by the agent.", template: "{{ answer.data }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 7, name: "b64encode", kind: "macro", description: "Encode a value as standard base64.", template: "{{ b64encode(request.data) }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 8, name: "b64decode", kind: "macro", description: "Decode a standard base64 value.", template: "{{ b64decode(request.data) }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 9, name: "b64encode_url", kind: "macro", description: "Encode a value as URL-safe base64.", template: "{{ b64encode_url(request.data) }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 10, name: "b64decode_url", kind: "macro", description: "Decode a URL-safe base64 value.", template: "{{ b64decode_url(request.data) }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 11, name: "xor", kind: "macro", description: "XOR a value with a supplied key.", template: "{{ xor(\"abcd\", request.data) }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
  { id: 12, name: "random_char", kind: "macro", description: "Generate a random string with the requested length.", template: "{{ random_char(16) }}", enabled: true, createdBy: "system", createdAt: now, updatedAt: now },
];

const previewSkills: Skill[] = [
  { id: 1, name: "Attack surface mapping", description: "Correlate node signals and rank reachable paths by operational value.", category: "Recon", riskLevel: "Passive", enabled: true },
  { id: 2, name: "Node reconnaissance", description: "Inspect system identity, resources and command-channel telemetry.", category: "Operations", riskLevel: "Passive", enabled: true },
  { id: 3, name: "Command planner", description: "Stage scoped PowerShell actions with impact and authority checks.", category: "Execution", riskLevel: "Controlled", enabled: true },
  { id: 4, name: "Identity graphing", description: "Map operator identities, access roles and credential relationships.", category: "Identity", riskLevel: "Passive", enabled: false },
  { id: 5, name: "Access path chaining", description: "Model authorized movement paths across controlled Windows nodes.", category: "Execution", riskLevel: "Restricted", enabled: false },
];

const previewAdmins: Administrator[] = [
  { id: 1, name: "Alex Morgan", email: "alex@nidhogg.local", role: "Superuser", status: "active", lastActive: now },
  { id: 2, name: "Nora Chen", email: "nora@nidhogg.local", role: "Normal user", status: "active", lastActive: now },
  { id: 3, name: "Mika Reyes", email: "mika@nidhogg.local", role: "Normal user", status: "active", lastActive: now },
  { id: 4, name: "Jordan Bell", email: "jordan@nidhogg.local", role: "Normal user", status: "invited" },
];

const previewDashboard: DashboardData = {
  endpoints: { total: 5, online: 3, attention: 1 },
  openCommands: 0,
  threatLevel: "Active",
  telemetry: [
    { label: "00:00", healthy: 68, signals: 8 }, { label: "04:00", healthy: 72, signals: 11 },
    { label: "08:00", healthy: 64, signals: 19 }, { label: "12:00", healthy: 78, signals: 14 },
    { label: "16:00", healthy: 84, signals: 9 }, { label: "20:00", healthy: 80, signals: 12 },
  ],
  updatedAt: now,
};

const navItems: Array<{ id: View; label: string; icon: typeof Activity }> = [
  { id: "overview", label: "Campaign overview", icon: LayoutDashboard },
  { id: "agent", label: "Nidhogg AI", icon: BrainCircuit },
  { id: "fleet", label: "Node network", icon: Network },
  { id: "operations", label: "Command execution", icon: Terminal },
  { id: "listeners", label: "Transport listeners", icon: Radio },
  { id: "skills", label: "Capability arsenal", icon: SlidersHorizontal },
  { id: "administrators", label: "Operators", icon: Users },
  { id: "audit", label: "User logs", icon: History },
];

const viewMeta: Record<View, { eyebrow: string; title: string; description: string }> = {
  overview: { eyebrow: "Active campaign", title: "Campaign overview", description: "Operational reach, command channels and priority nodes." },
  agent: { eyebrow: "Operator intelligence", title: "Nidhogg AI", description: "Map, reason and stage actions across authorized target space." },
  fleet: { eyebrow: "Execution infrastructure", title: "Node network", description: "Controlled Windows nodes, channel state and operational value." },
  operations: { eyebrow: "Remote execution", title: "Command execution", description: "Stage scoped, auditable actions across active nodes." },
  listeners: { eyebrow: "Transport control", title: "Listener control", description: "Define secure communication channels for authorized agent enrollment." },
  skills: { eyebrow: "Operator loadout", title: "Capability arsenal", description: "Control the reasoning and planning capabilities available to Nidhogg." },
  administrators: { eyebrow: "Command authority", title: "Operators", description: "Manage privileged operators and campaign roles." },
  audit: { eyebrow: "Superuser oversight", title: "User logs", description: "Review audited user and system activity." },
};

export default function Dashboard() {
  const [user, setUser] = useState<Administrator | null>(null);
  const [authLoading, setAuthLoading] = useState(true);
  const [activeView, setActiveView] = useState<View>("overview");
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [apiOnline, setApiOnline] = useState<boolean | null>(null);
  const [dashboard, setDashboard] = useState(previewDashboard);
  const [clients, setClients] = useState(previewClients);
  const [listeners, setListeners] = useState(previewListeners);
  const [macros, setMacros] = useState(previewMacros);
  const [skills, setSkills] = useState(previewSkills);
  const [administrators, setAdministrators] = useState(previewAdmins);
  const [commands, setCommands] = useState<CommandJob[]>([]);
  const [messages, setMessages] = useState<ChatMessage[]>([
    { id: 1, role: "assistant", content: "Nidhogg AI online. I can map connected nodes, analyze access paths, or stage a scoped operation.", createdAt: now },
  ]);
  const [agentStatus, setAgentStatus] = useState<AgentStatus>({ connected: false, mode: "local fallback", model: "nidhogg-operator" });
  const [operationTarget, setOperationTarget] = useState(previewClients[0].id);
  const [toast, setToast] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [alertsOpen, setAlertsOpen] = useState(false);

  useEffect(() => {
    const expire = () => { setUser(null); setApiOnline(false); };
    window.addEventListener("nidhogg:session-expired", expire);
    return () => window.removeEventListener("nidhogg:session-expired", expire);
  }, []);

  useEffect(() => {
    let active = true;
    api.me()
      .then((currentUser) => {
        if (!active) return;
        setUser(currentUser);
        return Promise.all([api.dashboard(), api.clients(), api.listeners(), api.macros(), api.skills(), currentUser.role === "Superuser" ? api.administrators() : Promise.resolve([]), api.commands(), api.messages(), api.agentStatus()]);
      })
      .then((data) => {
        if (!active || !data) return;
         const [dashboardData, clientData, listenerData, macroData, skillData, adminData, commandData, messageData, statusData] = data;
         setDashboard(dashboardData);
         setClients(clientData);
         setOperationTarget(clientData.find((client) => client.status !== "offline")?.id ?? clientData[0]?.id ?? "");
        setListeners(listenerData);
        setMacros(macroData);
        setSkills(skillData);
        setAdministrators(adminData);
        setCommands(commandData);
        setMessages(messageData);
        setAgentStatus(statusData);
        setApiOnline(true);
      })
      .catch(() => {
        if (!active) return;
        setDashboard({ ...previewDashboard, endpoints: { total: 0, online: 0, attention: 0 }, openCommands: 0, telemetry: [], updatedAt: new Date().toISOString() });
        setClients([]);
        setListeners([]);
        setMacros([]);
        setSkills([]);
        setAdministrators([]);
        setCommands([]);
        setMessages([]);
        setApiOnline(false);
      })
      .finally(() => active && setAuthLoading(false));
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), 3200);
    return () => window.clearTimeout(timer);
  }, [toast]);

  function navigate(view: View) {
    setActiveView(view);
    setSidebarOpen(false);
  }

  function openOperations(clientId: string) {
    setOperationTarget(clientId);
    navigate("operations");
  }

  async function signOut() {
    await api.logout().catch(() => undefined);
    setUser(null);
    setApiOnline(null);
  }

  async function refreshWorkspace() {
    if (!user || refreshing) return;
    setRefreshing(true);
    try {
      const currentUser = await api.me();
      const [dashboardData, clientData, listenerData, macroData, skillData, adminData, commandData, messageData, statusData] = await Promise.all([
        api.dashboard(),
        api.clients(),
        api.listeners(),
        api.macros(),
        api.skills(),
        currentUser.role === "Superuser" ? api.administrators() : Promise.resolve([]),
        api.commands(),
        api.messages(),
        api.agentStatus(),
      ]);
       setUser(currentUser);
       setDashboard(dashboardData);
       setClients(clientData);
       setOperationTarget((currentTarget) => clientData.some((client) => client.id === currentTarget && client.status !== "offline")
         ? currentTarget
         : clientData.find((client) => client.status !== "offline")?.id ?? clientData[0]?.id ?? "");
      setListeners(listenerData);
      setMacros(macroData);
      setSkills(skillData);
      setAdministrators(adminData);
      setCommands(commandData);
      setMessages(messageData);
      setAgentStatus(statusData);
      setApiOnline(true);
      setToast("Workspace data refreshed");
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        setUser(null);
      }
      setApiOnline(false);
      setToast("Could not refresh workspace data");
    } finally {
      setRefreshing(false);
    }
  }

  function handleAuthenticated(currentUser: Administrator) {
    setUser(currentUser);
    setAuthLoading(false);
    window.location.reload();
  }

  if (authLoading) return <AuthLoading />;
  if (!user) return <LoginScreen onAuthenticated={handleAuthenticated} />;

  const isSuperuser = user.role === "Superuser";
  const visibleNavItems = navItems.filter((item) => !["administrators", "audit"].includes(item.id) || isSuperuser);
  const meta = viewMeta[activeView];

  return (
    <div className="app-shell">
      <div className="ambient ambient-one" />
      <div className="ambient ambient-two" />
      {sidebarOpen && <button className="sidebar-scrim" aria-label="Close navigation" onClick={() => setSidebarOpen(false)} />}

      <aside className={`sidebar ${sidebarOpen ? "sidebar-open" : ""}`}>
        <div className="brand">
          <div className="brand-mark"><Image src="/nidhogg-logo.png" alt="Nidhogg dragon" width={43} height={48} priority /></div>
          <div><strong>NIDHOGG</strong><small>COMMAND / 01</small></div>
          <button className="icon-button close-sidebar" onClick={() => setSidebarOpen(false)} aria-label="Close menu"><X size={18} /></button>
        </div>

        <div className="workspace-switcher">
          <div className="workspace-icon"><Crosshair size={17} /></div>
          <div><small>CAMPAIGN</small><strong>Blacksite / Alpha</strong></div>
          <ChevronDown size={15} />
        </div>

        <nav className="main-nav" aria-label="Primary navigation">
          <span className="nav-label">OPERATIONS</span>
          {visibleNavItems.filter((item) => ["overview", "agent", "fleet", "operations"].includes(item.id)).map((item) => <NavButton key={item.id} item={item} active={activeView === item.id} onClick={() => navigate(item.id)} />)}
          <span className="nav-label nav-label-spaced">CONTROL</span>
          {visibleNavItems.filter((item) => ["listeners", "skills", "administrators", "audit"].includes(item.id)).map((item) => <NavButton key={item.id} item={item} active={activeView === item.id} onClick={() => navigate(item.id)} />)}
        </nav>

        <div className="sidebar-foot">
          <div className="network-state">
            <div className="pulse-dot"><span /></div>
             <div><strong>{apiOnline === false ? "API unavailable" : "Command mesh active"}</strong><small>{apiOnline === false ? "Refresh to reconnect" : `${dashboard.endpoints.total} nodes`}</small></div>
            <Radio size={15} />
          </div>
           <button className="profile-button" onClick={() => void signOut()} title="Sign out">
             <Avatar name={user.name} />
             <span><strong>{user.name}</strong><small>{user.role}</small></span>
             <Ellipsis size={17} />
          </button>
        </div>
      </aside>

      <main className="main-content">
        <header className="topbar">
          <button className="icon-button menu-button" onClick={() => setSidebarOpen(true)} aria-label="Open navigation"><Menu size={20} /></button>
          <div className="page-heading"><span>{meta.eyebrow}</span><h1>{meta.title}</h1><p>{meta.description}</p></div>
          <div className="top-actions">
            <div className={`connection-pill ${apiOnline === false ? "is-offline" : ""}`}>
              <span /> {apiOnline === null ? "Connecting" : apiOnline ? "Live system" : "Connection lost"}
            </div>
             <button className="icon-button notification-button" aria-label="Alerts" aria-expanded={alertsOpen} onClick={() => setAlertsOpen(!alertsOpen)}><CircleAlert size={18} /><i>{clients.filter((client) => client.status === "attention").length + (dashboard.openCommands > 0 ? 1 : 0)}</i></button>
             {alertsOpen && <AlertsPopover clients={clients} openCommands={dashboard.openCommands} onNavigate={(view) => { setAlertsOpen(false); navigate(view); }} />}
             <button className="icon-button" aria-label="Refresh workspace" title="Refresh workspace" onClick={() => void refreshWorkspace()} disabled={refreshing}><RefreshCw size={17} className={refreshing ? "spin" : ""} /></button>
             <button className="quick-action" onClick={() => navigate("agent")}><Sparkles size={16} /> Ask Nidhogg</button>
          </div>
        </header>

        <div className="content-canvas">
          {activeView === "overview" && <Overview dashboard={dashboard} clients={clients} onNavigate={navigate} onOperate={openOperations} />}
           {activeView === "agent" && <AgentPanel messages={messages} setMessages={setMessages} status={agentStatus} skills={skills} clients={clients} dashboard={dashboard} userName={user.name} apiOnline={apiOnline} onToast={setToast} />}
            {activeView === "fleet" && <FleetPanel clients={clients} listeners={listeners} skills={skills} onOperate={openOperations} />}
            {activeView === "operations" && <OperationsPanel clients={clients} commands={commands} setCommands={setCommands} initialTarget={operationTarget} actorEmail={user.email} apiOnline={apiOnline} canManage={isSuperuser} onToast={setToast} />}
            {activeView === "listeners" && <ListenersPanel listeners={listeners} setListeners={setListeners} macros={macros} apiOnline={apiOnline} onToast={setToast} />}
           {activeView === "skills" && <SkillsPanel skills={skills} setSkills={setSkills} status={agentStatus} apiOnline={apiOnline} canManage={isSuperuser} onToast={setToast} />}
             {activeView === "administrators" && isSuperuser && <AdministratorsPanel administrators={administrators} setAdministrators={setAdministrators} macros={macros} actorId={user.id} apiOnline={apiOnline} onToast={setToast} />}
             {activeView === "audit" && isSuperuser && <UserLogs />}
        </div>
      </main>

      {toast && <div className="toast" role="status" aria-live="polite"><Check size={16} />{toast}</div>}
    </div>
  );
}

function AlertsPopover({ clients, openCommands, onNavigate }: { clients: Client[]; openCommands: number; onNavigate: (view: View) => void }) {
  const priorityNodes = clients.filter((client) => client.status === "attention");
  return <div className="top-popover alerts-popover" role="status"><div className="popover-heading"><span>COMMAND ALERTS</span><strong>{priorityNodes.length + (openCommands > 0 ? 1 : 0)} active</strong></div>{priorityNodes.map((client) => <button key={client.id} onClick={() => onNavigate("fleet")}><CircleAlert size={14} /><span><strong>{client.hostname} needs review</strong><small>Elevated telemetry requires operator attention.</small></span><span>↗</span></button>)}{openCommands > 0 && <button onClick={() => onNavigate("operations")}><Clock3 size={14} /><span><strong>{openCommands} staged action{openCommands === 1 ? "" : "s"}</strong><small>Review command authority requests.</small></span><span>↗</span></button>}{priorityNodes.length === 0 && openCommands === 0 && <p className="popover-empty">No active alerts.</p>}</div>;
}

function AuthLoading() {
  return <main className="auth-shell"><div className="auth-card"><div className="auth-mark"><Image src="/nidhogg-logo.png" alt="Nidhogg dragon" width={43} height={48} priority /></div><span className="auth-eyebrow">SECURE COMMAND ACCESS</span><h1>Loading operator session</h1><p>Verifying your Nidhogg identity and access policy.</p><div className="auth-spinner" /></div></main>;
}

function LoginScreen({ onAuthenticated }: { onAuthenticated: (user: Administrator) => void }) {
  const [email, setEmail] = useState("alex@nidhogg.local");
  const [password, setPassword] = useState("ChangeMe123!");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      onAuthenticated(await api.login(email, password));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not sign in");
    } finally {
      setSubmitting(false);
    }
  }

  return <main className="auth-shell"><div className="auth-card"><div className="auth-brand"><div className="auth-mark"><Image src="/nidhogg-logo.png" alt="Nidhogg dragon" width={43} height={48} priority /></div><div><strong>NIDHOGG</strong><small>COMMAND / 01</small></div></div><span className="auth-eyebrow">SECURE COMMAND ACCESS</span><h1>Sign in to Nidhogg</h1><p>Authenticate to access authorized campaign infrastructure.</p><form onSubmit={submit}><div className="form-group"><label htmlFor="login-email">Operator email</label><input id="login-email" type="email" autoComplete="username" required value={email} onChange={(event) => setEmail(event.target.value)} /></div><div className="form-group"><label htmlFor="login-password">Password</label><input id="login-password" type="password" autoComplete="current-password" required value={password} onChange={(event) => setPassword(event.target.value)} /></div>{error && <div className="auth-error" role="alert"><CircleAlert size={15} />{error}</div>}<button className="primary-button auth-submit" disabled={submitting}>{submitting ? "Authenticating..." : "Enter command center"}<span>→</span></button></form><small className="auth-development-note">Development accounts use the seeded password. Change it before deployment.</small></div></main>;
}

function NavButton({ item, active, onClick }: { item: (typeof navItems)[number]; active: boolean; onClick: () => void }) {
  const Icon = item.icon;
  return <button className={`nav-button ${active ? "active" : ""}`} onClick={onClick}><Icon size={18} /><span>{item.label}</span>{item.id === "agent" && <i>AI</i>}</button>;
}

function Overview({ dashboard, clients, onNavigate, onOperate }: { dashboard: DashboardData; clients: Client[]; onNavigate: (view: View) => void; onOperate: (id: string) => void }) {
  const attentionClient = clients.find((client) => client.status === "attention");
  return (
    <div className="view-stack fade-in">
      <section className="metric-grid">
        <MetricCard label="Controlled nodes" value={String(dashboard.endpoints.total).padStart(2, "0")} detail={`${dashboard.endpoints.online} active command channels`} tone="green" trend="+2 this month" />
        <MetricCard label="Campaign stance" value={dashboard.threatLevel} detail="Infrastructure nominal" tone="amber" trend="Stable 6h" />
        <MetricCard label="Priority nodes" value={String(dashboard.endpoints.attention).padStart(2, "0")} detail="High-value telemetry deviation" tone="red" trend="Inspect now" />
        <MetricCard label="Staged actions" value={String(dashboard.openCommands).padStart(2, "0")} detail="Queued or awaiting authority" tone="blue" trend="Tracked" />
      </section>

      <section className="overview-grid">
         <div className="panel telemetry-panel">
           <PanelHeader eyebrow="24 HOUR WINDOW" title="Operational telemetry" action={<span className="live-label"><Clock3 size={12} /> Updated {formatRelativeTime(dashboard.updatedAt)}</span>} />
           <div className="chart-summary"><div><strong>{telemetryAverage(dashboard.telemetry)}%</strong><span>Operational reach</span></div><div className="chart-legend"><span><i className="legend-green" />Active channels</span><span><i className="legend-amber" />Recon signals</span></div></div>
          <TelemetryChart data={dashboard.telemetry} />
        </div>

        <div className="panel posture-panel">
          <PanelHeader eyebrow="ATTACK PATH ENGINE" title="Access pulse" action={<span className="live-label"><i /> LIVE</span>} />
          <div className="radar-wrap">
             <div className="pulse-stats"><span><small>Controlled nodes</small><strong>{dashboard.endpoints.total}</strong></span><span><small>Priority routes</small><strong className="amber-text">{String(dashboard.endpoints.attention).padStart(2, "0")}</strong></span><span><small>Open actions</small><strong>{String(dashboard.openCommands).padStart(2, "0")}</strong></span></div>
          </div>
          <button className="agent-insight" onClick={() => onNavigate("agent")}><Sparkles size={16} /><span><strong>Nidhogg insight</strong><small>One node offers a stronger validation path.</small></span><span className="arrow">↗</span></button>
        </div>
      </section>

      <section className="bottom-grid">
        <div className="panel fleet-preview">
          <PanelHeader eyebrow="COMMAND MESH" title="Node network" action={<button className="text-button accent" onClick={() => onNavigate("fleet")}>View all nodes ↗</button>} />
          <div className="endpoint-list">
            {clients.slice(0, 4).map((client) => <EndpointRow key={client.id} client={client} onOperate={onOperate} />)}
          </div>
        </div>
        <div className="panel priority-panel">
          <PanelHeader eyebrow="NEXT MOVE" title="Recommended operation" action={<span className="severity-tag">TIER 2 · CONTROLLED</span>} />
          {attentionClient ? <>
            <div className="priority-visual"><div><span className="mono-label">{attentionClient.hostname}</span><h3>Inspect high-value node</h3><p>Resource pressure and an older agent build make this the strongest validation target.</p></div></div>
            <div className="evidence-row"><span><Cpu size={14} /> CPU {attentionClient.cpu}%</span><span><HardDrive size={14} /> MEM {attentionClient.memory}%</span><span><Crosshair size={14} /> v{attentionClient.agentBuild}</span></div>
            <button className="primary-button full-button" onClick={() => onOperate(attentionClient.id)}>Stage node operation <span>→</span></button>
          </> : <div className="empty-state"><Check size={24} /><p>No priority actions right now.</p></div>}
        </div>
      </section>
    </div>
  );
}

function MetricCard({ label, value, detail, tone, trend }: { label: string; value: string; detail: string; tone: string; trend: string }) {
  return <article className={`metric-card tone-${tone}`}><div className="metric-top"><span className="metric-trend">{trend}</span></div><div className="metric-value">{value}</div><h3>{label}</h3><p>{detail}</p></article>;
}

function PanelHeader({ eyebrow, title, action }: { eyebrow: string; title: string; action?: ReactNode }) {
  return <div className="panel-header"><div><span>{eyebrow}</span><h2>{title}</h2></div>{action}</div>;
}

function TelemetryChart({ data }: { data: DashboardData["telemetry"] }) {
  const points = data.map((item, index) => `${index * 20},${100 - item.healthy}`).join(" ");
  const areaPoints = `0,100 ${points} 100,100`;
  return <div className="telemetry-chart"><svg viewBox="0 0 100 100" preserveAspectRatio="none" role="img" aria-label="Command-channel reach over 24 hours"><defs><linearGradient id="area-fill" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="var(--green)" stopOpacity=".24" /><stop offset="100%" stopColor="var(--green)" stopOpacity="0" /></linearGradient></defs><g className="grid-lines"><line x1="0" x2="100" y1="20" y2="20" /><line x1="0" x2="100" y1="45" y2="45" /><line x1="0" x2="100" y1="70" y2="70" /><line x1="0" x2="100" y1="95" y2="95" /></g><polygon points={areaPoints} fill="url(#area-fill)" /><polyline points={points} fill="none" stroke="var(--green)" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />{data.map((item, index) => <circle key={item.label} cx={index * 20} cy={100 - item.healthy} r="1.2" fill="var(--surface-solid)" stroke="var(--green-bright)" strokeWidth=".8" vectorEffect="non-scaling-stroke" />)}</svg><div className="chart-labels">{data.map((item) => <span key={item.label}>{item.label}</span>)}</div></div>;
}

function EndpointRow({ client, onOperate }: { client: Client; onOperate: (id: string) => void }) {
  return <div className="endpoint-row"><div className={`endpoint-symbol ${client.status}`}><Server size={17} /><i /></div><div className="endpoint-name"><strong>{client.hostname}</strong><span>{client.ipAddress}</span></div><div className="endpoint-os"><small>OPERATING SYSTEM</small><span>{client.os}</span></div><div className="resource"><small>CPU</small><span>{client.cpu}%</span><i><b style={{ width: `${client.cpu}%` }} /></i></div><div className="resource"><small>MEMORY</small><span>{client.memory}%</span><i><b style={{ width: `${client.memory}%` }} /></i></div><RiskBadge risk={client.risk} /><button className="row-action" onClick={() => onOperate(client.id)} aria-label={`Operate on ${client.hostname}`}><Terminal size={15} /></button></div>;
}

function RiskBadge({ risk }: { risk: Client["risk"] }) {
  const labels: Record<Client["risk"], string> = { low: "stable", guarded: "monitored", elevated: "priority", unknown: "dormant" };
  return <span className={`risk-badge risk-${risk}`}><i />{labels[risk]}</span>;
}

function AgentPanel({ messages, setMessages, status, skills, clients, dashboard, userName, apiOnline, onToast }: { messages: ChatMessage[]; setMessages: (messages: ChatMessage[]) => void; status: AgentStatus; skills: Skill[]; clients: Client[]; dashboard: DashboardData; userName: string; apiOnline: boolean | null; onToast: (message: string) => void }) {
  const [input, setInput] = useState("");
  const [sending, setSending] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const [contextOpen, setContextOpen] = useState(false);
  const chatEnd = useRef<HTMLDivElement>(null);
  const composerRef = useRef<HTMLTextAreaElement>(null);
  const priorityClient = clients.find((client) => client.status === "attention") ?? clients[0];

  useEffect(() => { chatEnd.current?.scrollIntoView({ behavior: "smooth" }); }, [messages, sending]);

  async function sendMessage(text: string) {
    const clean = text.trim();
    if (!clean || sending) return;
    const optimistic: ChatMessage = { id: Date.now(), role: "user", content: clean, createdAt: new Date().toISOString() };
    const nextMessages = [...messages, optimistic];
    setMessages(nextMessages);
    setInput("");
    setSending(true);
    try {
      const response = await api.chat(clean);
      setMessages([...nextMessages, response.message]);
    } catch {
      const fallback: ChatMessage = { id: Date.now() + 1, role: "assistant", content: apiOnline === false ? "The API is offline. Start the Go service to use Nidhogg AI and persist this campaign session." : "Nidhogg AI could not reach its reasoning provider. Check the model connection and try again.", createdAt: new Date().toISOString() };
      setMessages([...nextMessages, fallback]);
      onToast("Agent provider could not be reached");
    } finally { setSending(false); }
  }

  function submit(event: FormEvent) { event.preventDefault(); void sendMessage(input); }

  return <div className="agent-layout fade-in">
    <section className="panel chat-panel">
       <div className="chat-header"><div className="operator-avatar"><BrainCircuit size={23} /><span /></div><div><h2>Nidhogg AI</h2><p><i /> {status.connected ? `${status.model} connected` : "Local campaign context"}</p></div><button className="icon-button" aria-label="AI controls" aria-expanded={menuOpen} onClick={() => setMenuOpen(!menuOpen)}><Ellipsis size={19} /></button>{menuOpen && <div className="chat-menu"><strong>AI controls</strong><span>Responses use your role-scoped campaign context.</span><button onClick={() => { setContextOpen(true); setMenuOpen(false); }}><Eye size={13} /> Inspect grounding</button><button onClick={() => { setMenuOpen(false); composerRef.current?.focus(); onToast("Ready for a new analysis prompt"); }}>Start a new prompt</button></div>}</div>
       {contextOpen && <div className="agent-context-note"><div><strong>Current grounding</strong><span>{status.connected ? `${status.model} provider connected` : "Local fallback provider active"} · {skills.filter((skill) => skill.enabled).length} capabilities armed</span></div><button className="icon-button" onClick={() => setContextOpen(false)} aria-label="Close grounding details"><X size={15} /></button></div>}
      <div className="chat-context"><Crosshair size={13} /> Grounded in authorized campaign context <span>·</span> Operator authority enforced</div>
      <div className="messages">
        <div className="chat-date"><span>Current campaign session</span></div>
          {messages.map((message) => <ChatBubble key={`${message.id}-${message.createdAt}`} message={message} userName={userName} onInspect={() => setContextOpen(true)} />)}
        {sending && <div className="message assistant"><div className="message-avatar"><Bot size={16} /></div><div className="message-body typing"><i /><i /><i /></div></div>}
        <div ref={chatEnd} />
      </div>
       <div className="suggestions"><button onClick={() => void sendMessage("Which node has the highest operational value?")}>Rank priority nodes</button><button onClick={() => void sendMessage("Map current node reachability")}>Map node reachability</button><button onClick={() => void sendMessage(`Plan a scoped validation on ${priorityClient?.hostname ?? "my authorized nodes"}`)}>Stage scoped validation</button></div>
       <form className="chat-composer" onSubmit={submit}><div className="composer-field"><Sparkles size={17} /><textarea ref={composerRef} value={input} onChange={(event) => setInput(event.target.value)} onKeyDown={(event) => { if (event.key === "Enter" && !event.shiftKey) { event.preventDefault(); void sendMessage(input); } }} placeholder="Ask Nidhogg about this campaign..." rows={1} /><button disabled={!input.trim() || sending} aria-label="Send message"><Send size={17} /></button></div><div className="composer-note"><span>Validate high-impact actions before execution.</span><span>↵ send · ⇧↵ new line</span></div></form>
    </section>

    <aside className="agent-rail">
       <div className="panel context-card"><PanelHeader eyebrow="TARGET CONTEXT" title="Campaign grounding" /><div className="context-score"><div className="score-ring"><strong>{contextQuality(dashboard, clients)}</strong><small>%</small></div><div><strong>Context quality</strong><span>{clients.length > 0 ? "Fresh telemetry available" : "No authorized nodes available"}</span></div></div><div className="context-list"><span><Network size={15} />{clients.length} controlled node{clients.length === 1 ? "" : "s"}<i className="ok-dot" /></span><span><Clock3 size={15} />Updated {formatRelativeTime(dashboard.updatedAt)}<i className="ok-dot" /></span><span><Fingerprint size={15} />Identity graph active<i className="ok-dot" /></span></div></div>
      <div className="panel active-skills"><PanelHeader eyebrow="ARSENAL" title="Active capabilities" /><div>{skills.filter((skill) => skill.enabled).map((skill) => <span key={skill.id}><Check size={13} />{skill.name}</span>)}</div></div>
      <div className="panel guardrail-card"><div className="guardrail-icon"><Crosshair size={20} /></div><div><strong>Operator gate active</strong><p>Nidhogg can stage actions, but execution requires explicit command authority.</p></div></div>
    </aside>
  </div>;
}

function ChatBubble({ message, userName, onInspect }: { message: ChatMessage; userName: string; onInspect: () => void }) {
  return <div className={`message ${message.role}`}><div className="message-avatar">{message.role === "assistant" ? <Bot size={16} /> : <span>{initials(userName)}</span>}</div><div><div className="message-meta"><strong>{message.role === "assistant" ? "Nidhogg AI" : userName}</strong><span>{formatTime(message.createdAt)}</span></div><div className="message-body">{message.content}</div>{message.role === "assistant" && <div className="message-actions"><button onClick={onInspect}><Eye size={13} /> Inspect context</button><button onClick={onInspect} aria-label="More message actions">···</button></div>}</div></div>;
}

function FleetPanel({ clients, listeners, skills, onOperate }: { clients: Client[]; listeners: Listener[]; skills: Skill[]; onOperate: (id: string) => void }) {
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("all");
  const [columnsOpen, setColumnsOpen] = useState(false);
  const [columns, setColumns] = useState({ system: true, lastSeen: true, status: true });
  const [enrolling, setEnrolling] = useState(false);
  const [detailId, setDetailId] = useState<string | null>(null);
  const filtered = clients.filter((client) => (filter === "all" || client.status === filter) && `${client.hostname} ${client.ipAddress} ${client.os}`.toLowerCase().includes(query.toLowerCase()));
  const gridTemplateColumns = ["minmax(180px,1.3fr)", columns.system ? "minmax(160px,1.3fr)" : "", columns.lastSeen ? "100px" : "", columns.status ? "100px" : "", "82px"].filter(Boolean).join(" ");
  function toggleColumn(column: keyof typeof columns) {
    setColumns({ ...columns, [column]: !columns[column] });
  }

  const detailClient = detailId ? clients.find((client) => client.id === detailId) : undefined;
  if (detailClient) return <AgentDetails client={detailClient} skills={skills} onClose={() => setDetailId(null)} onOperate={(id) => { setDetailId(null); onOperate(id); }} />;

  return <div className="view-stack fade-in">
    <section className="fleet-summary"><div><span className="summary-icon green"><Wifi size={18} /></span><p><strong>{clients.filter((client) => client.status === "online").length}</strong><small>Active channels</small></p></div><div><span className="summary-icon amber"><Activity size={18} /></span><p><strong>{clients.filter((client) => client.status === "attention").length}</strong><small>Priority nodes</small></p></div><div><span className="summary-icon muted"><WifiOff size={18} /></span><p><strong>{clients.filter((client) => client.status === "offline").length}</strong><small>Dormant</small></p></div><div className="enrollment-card"><Fingerprint size={18} /><span><strong>Node registration</strong><small>Single-use bootstrap tokens</small></span><button onClick={() => setEnrolling(true)}>Enroll agent</button></div></section>
    <section className="panel fleet-table-panel">
      <div className="table-toolbar"><div className="search-field"><Search size={16} /><input aria-label="Search nodes" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search nodes, IP or operating system" /></div>
        <div className="filter-tabs">{["all", "online", "attention", "offline"].map((item) => <button type="button" key={item} className={filter === item ? "active" : ""} onClick={() => setFilter(item)}>{item}</button>)}</div>
         <div className="toolbar-popover-wrap"><button className="secondary-button" type="button" aria-expanded={columnsOpen} onClick={() => setColumnsOpen(!columnsOpen)}><Settings2 size={15} /> Columns</button>{columnsOpen && <div className="column-popover"><strong>Visible columns</strong>{(["system", "lastSeen", "status"] as Array<keyof typeof columns>).map((column) => <label key={column}><input type="checkbox" checked={columns[column]} onChange={() => toggleColumn(column)} />{column === "lastSeen" ? "Last contact" : column[0].toUpperCase() + column.slice(1)}</label>)}</div>}</div>
      </div>
      <div className="fleet-table">
         <div className="fleet-table-head" style={{ gridTemplateColumns }}><span>Node</span>{columns.system && <span>System</span>}{columns.lastSeen && <span>Last contact</span>}{columns.status && <span>Status</span>}<span /></div>
        {filtered.map((client) => <div className="fleet-table-row" style={{ gridTemplateColumns }} key={client.id}>
          <div className="table-endpoint"><div className={`endpoint-symbol ${client.status}`}><Server size={17} /><i /></div><span><button className="text-button accent" onClick={() => setDetailId(client.id)} aria-label={`Details for ${client.hostname}`}><strong>{client.hostname}</strong></button><small>{client.ipAddress}</small></span></div>
          {columns.system && <div className="system-cell"><strong>{client.os}</strong><small>Agent {client.agentBuild}</small></div>}
           {columns.lastSeen && <div className="last-seen"><span className={client.status}>●</span>{formatRelativeTime(client.lastSeen)}</div>}
           {columns.status && <div className={`account-status ${client.status}`}><i />{client.status}</div>}
          <button className="operate-button" disabled={client.status === "offline"} onClick={() => onOperate(client.id)}><Terminal size={14} /> Stage</button>
        </div>)}
        {filtered.length === 0 && <div className="empty-state"><Search size={25} /><p>No nodes match this view.</p></div>}
      </div>
    </section>
    {enrolling && <EnrollmentDialog listeners={listeners} onClose={() => setEnrolling(false)} />}
  </div>;
}

type ListenerParameter = { key: string; value: string };
type ListenerFormState = {
  name: string;
  protocol: ListenerProtocol;
  bindAddress: string;
  port: string;
  publicHost: string;
  tlsMode: ListenerTLSMode;
  parameters: ListenerParameter[];
  certificateFile: File | null;
  privateKeyFile: File | null;
};

const listenerPresets: Record<ListenerProtocol, { port: number; tlsMode: ListenerTLSMode; parameters: ListenerParameter[] }> = {
  https: { port: 8443, tlsMode: "external", parameters: [{ key: "path", value: "/agent/connect" }, { key: "idleTimeoutSeconds", value: "90" }, { key: "maxBodyBytes", value: "1048576" }] },
  wss: { port: 9443, tlsMode: "automatic", parameters: [{ key: "path", value: "/realtime" }, { key: "pingIntervalSeconds", value: "25" }, { key: "maxMessageBytes", value: "262144" }] },
  quic: { port: 4433, tlsMode: "automatic", parameters: [{ key: "alpn", value: "mte/1" }, { key: "idleTimeoutSeconds", value: "60" }, { key: "maxStreams", value: "16" }] },
};

function initialListenerForm(): ListenerFormState {
  const preset = listenerPresets.https;
  return { name: "", protocol: "https", bindAddress: "0.0.0.0", port: String(preset.port), publicHost: "", tlsMode: preset.tlsMode, parameters: preset.parameters.map((parameter) => ({ ...parameter })), certificateFile: null, privateKeyFile: null };
}

function parseListenerParameter(value: string): unknown {
  const trimmed = value.trim();
  if (trimmed === "true") return true;
  if (trimmed === "false") return false;
  if (trimmed !== "" && !Number.isNaN(Number(trimmed))) return Number(trimmed);
  return trimmed;
}

function ListenersPanel({ listeners, setListeners, macros, apiOnline, onToast }: { listeners: Listener[]; setListeners: Dispatch<SetStateAction<Listener[]>>; macros: Macro[]; apiOnline: boolean | null; onToast: (message: string) => void }) {
  const [form, setForm] = useState<ListenerFormState>(initialListenerForm);
  const [mode, setMode] = useState<"simple" | "advanced">("simple");
  const [fieldTab, setFieldTab] = useState<"request" | "response">("request");
  const [saving, setSaving] = useState(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const selectedListener = listeners.find((listener) => listener.id === selectedId);
  const protocolParameters = form.parameters.filter((parameter) => parameter.key !== "httpMethod" && !parameter.key.startsWith("request.") && !parameter.key.startsWith("response."));
  const activeHeaderPrefix = `${fieldTab}.header.`;
  const activeHeaders = form.parameters
    .map((parameter, index) => ({ parameter, index }))
    .filter(({ parameter }) => parameter.key.startsWith(activeHeaderPrefix));
  const bodyKey = `${fieldTab}.body`;
  const bodyIndex = form.parameters.findIndex((parameter) => parameter.key === bodyKey);
  const bodyValue = bodyIndex < 0 ? "" : form.parameters[bodyIndex].value;

  function changeProtocol(protocol: ListenerProtocol) {
    const preset = listenerPresets[protocol];
    setForm({ ...form, protocol, port: String(preset.port), tlsMode: preset.tlsMode, parameters: preset.parameters.map((parameter) => ({ ...parameter })) });
  }

  function updateParameter(index: number, field: keyof ListenerParameter, value: string) {
    setForm({ ...form, parameters: form.parameters.map((parameter, parameterIndex) => parameterIndex === index ? { ...parameter, [field]: value } : parameter) });
  }

  function setParameter(key: string, value: string) {
    const index = form.parameters.findIndex((parameter) => parameter.key === key);
    if (index < 0) setForm({ ...form, parameters: [...form.parameters, { key, value }] });
    else updateParameter(index, "value", value);
  }

  function appendParameterToken(key: string, token: string) {
    const current = form.parameters.find((parameter) => parameter.key === key)?.value ?? "";
    setParameter(key, `${current}${current ? " " : ""}${token}`);
  }

  function macroTemplateForTab(template: string) {
    return fieldTab === "response"
      ? template.replaceAll("request.data", "response.data")
      : template.replaceAll("response.data", "request.data");
  }

  function draftWithAgent() {
    setMode("advanced");
    setForm({
      name: "Agent HTTPS ingress",
      protocol: "https",
      bindAddress: "0.0.0.0",
      port: "8443",
      publicHost: "control.nidhogg.local",
      tlsMode: "external",
      parameters: listenerPresets.https.parameters.map((parameter) => ({ ...parameter })),
      certificateFile: null,
      privateKeyFile: null,
    });
    onToast("Nidhogg drafted a reviewable HTTPS listener");
  }

  function insertToken(index: number, token: string) {
    setForm({ ...form, parameters: form.parameters.map((parameter, parameterIndex) => parameterIndex === index ? { ...parameter, value: `${parameter.value}${parameter.value ? " " : ""}${token}` } : parameter) });
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    const name = form.name.trim();
    const port = Number(form.port);
    if (!name || !Number.isInteger(port) || port < 1 || port > 65535) {
      onToast("Add a listener name and valid port");
      return;
    }
    if (form.tlsMode === "external" && (!form.certificateFile || !form.privateKeyFile)) {
      onToast("External TLS requires a certificate and private key");
      return;
    }
    const parameters = Object.fromEntries(form.parameters.filter((parameter) => parameter.key.trim()).map((parameter) => [
      parameter.key.trim(),
      parameter.key.startsWith("request.") || parameter.key.startsWith("response.") || parameter.key === "httpMethod"
        ? parameter.value
        : parseListenerParameter(parameter.value),
    ]));
    setSaving(true);
    try {
      let created = await api.createListener({ name, protocol: form.protocol, bindAddress: form.bindAddress.trim() || "0.0.0.0", port, publicHost: form.publicHost.trim(), tlsMode: form.tlsMode, parameters });
      setListeners((previous) => [created, ...previous]);
      setForm(initialListenerForm());
      setMode("simple");
      if (form.tlsMode === "external" && form.certificateFile && form.privateKeyFile) {
        try {
          created = await api.uploadListenerCertificates(created.id, form.certificateFile, form.privateKeyFile);
          setListeners((previous) => previous.map((item) => item.id === created.id ? created : item));
        } catch (reason) {
          setSelectedId(created.id);
          onToast(`Draft saved; retry TLS upload in details. ${reason instanceof Error ? reason.message : ""}`);
          return;
        }
      }
      onToast(`${created.name} saved as a listener draft`);
    } catch (error) {
      onToast(error instanceof Error ? error.message : "Could not create listener");
    } finally {
      setSaving(false);
    }
  }

  return <div className="view-stack fade-in">
    <section className="listener-summary">
      <div className="listener-stat"><span className="summary-icon green"><Radio size={18} /></span><p><strong>{listeners.length}</strong><small>Configured listeners</small></p></div>
      <div className="listener-stat"><span className="summary-icon amber"><LockKeyhole size={18} /></span><p><strong>{listeners.filter((listener) => listener.tlsMode !== "provided").length}</strong><small>Managed TLS channels</small></p></div>
      <div className="listener-stat"><span className="summary-icon muted"><Settings2 size={18} /></span><p><strong>{listeners.reduce((total, listener) => total + Object.keys(listener.parameters ?? {}).length, 0)}</strong><small>Transport parameters</small></p></div>
      <div className="listener-note"><Sparkles size={18} /><span><strong>Agent-ready, operator-gated</strong><small>Configurations are stored here first. Runtime binding comes in the Rust agent phase.</small></span></div>
    </section>

    <section className="listeners-layout">
      <div className="panel listener-list-panel">
        <PanelHeader eyebrow="COMMUNICATION SURFACES" title="Configured listeners" action={<span className="policy-badge"><LockKeyhole size={13} /> {listeners.filter((listener) => listener.status === "active").length} active</span>} />
        <div className="listener-list">
          {listeners.length === 0 && <div className="empty-state"><Radio size={27} /><strong>No listeners configured</strong><p>Create a secure channel definition to get started.</p></div>}
          {listeners.map((listener) => <article className="listener-row" key={listener.id}>
            <div className={`listener-symbol protocol-${listener.protocol}`}><Radio size={18} /><i /></div>
            <div className="listener-identity"><button className="text-button accent" aria-label={`Manage ${listener.name}`} onClick={() => setSelectedId(listener.id)}><strong>{listener.name}</strong></button><span>{listener.publicHost || "No public host"}:{listener.port}</span><small>{listener.status} · Details / actions →</small></div>
            <span className={`protocol-badge protocol-${listener.protocol}`}>{listener.protocol.toUpperCase()}</span>
            <div className="listener-route"><small>BIND</small><span>{listener.bindAddress}</span><small>{Object.keys(listener.parameters ?? {}).length} custom fields</small></div>
            <span className={`listener-status ${listener.certificateStatus === "missing" ? "missing" : ""}`}><i />{listener.certificateStatus === "missing" ? "cert missing" : listener.status}</span>
          </article>)}
        </div>
      </div>

      <section className="panel listener-builder">
         <div className="listener-builder-header"><div><span>NEW TRANSPORT DEFINITION</span><h2>Create a listener</h2><p>Create a secure channel definition for the agents assigned to your account.</p></div><button className="secondary-button" type="button" onClick={draftWithAgent}><Sparkles size={15} /> Ask Nidhogg to draft</button></div>
         <div className="builder-mode"><button type="button" className={mode === "simple" ? "active" : ""} onClick={() => setMode("simple")}>Basic setup</button><button type="button" className={mode === "advanced" ? "active" : ""} onClick={() => setMode("advanced")}><Settings2 size={13} /> Advanced parameters</button></div>
         <form onSubmit={submit}>
          <div className="form-group"><label htmlFor="listener-name">Listener name</label><input id="listener-name" required value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} placeholder="e.g. Production agent ingress" /></div>
          <div className="form-group"><label>Communication protocol</label><div className="protocol-picker">
            {(["https", "wss", "quic"] as ListenerProtocol[]).map((protocol) => <button type="button" key={protocol} className={form.protocol === protocol ? "active" : ""} onClick={() => changeProtocol(protocol)}><span className={`protocol-glyph protocol-${protocol}`}>{protocol === "https" ? <LockKeyhole size={16} /> : protocol === "wss" ? <Radio size={16} /> : <Network size={16} />}</span><span><strong>{protocol.toUpperCase()}</strong><small>{protocol === "https" ? "Request / response" : protocol === "wss" ? "Realtime stream" : "Low-latency transport"}</small></span></button>)}
          </div></div>
            <div className="form-grid">
            <div className="form-group"><label htmlFor="listener-host">Public hostname</label><input id="listener-host" value={form.publicHost} onChange={(event) => setForm({ ...form, publicHost: event.target.value })} placeholder="control.example.com" /></div>
            <div className="form-group"><label htmlFor="listener-port">Port</label><input id="listener-port" type="number" min="1" max="65535" required value={form.port} onChange={(event) => setForm({ ...form, port: event.target.value })} /></div>
          </div>
          {form.tlsMode === "external" && <div className="certificate-upload"><div className="certificate-upload-heading"><div><label>External certificate files</label><small>Files are stored in a protected server-side volume and never exposed to the dashboard.</small></div><span className="certificate-required">CERT + KEY</span></div><div className="certificate-pickers"><label className="file-picker"><LockKeyhole size={16} /><span><strong>Certificate chain</strong><small>{form.certificateFile?.name ?? "PEM, CRT or CER"}</small></span><input type="file" accept=".pem,.crt,.cer,.p12,.pfx" onChange={(event) => setForm({ ...form, certificateFile: event.target.files?.[0] ?? null })} /></label><label className="file-picker"><LockKeyhole size={16} /><span><strong>Private key</strong><small>{form.privateKeyFile?.name ?? "PEM or KEY"}</small></span><input type="file" accept=".pem,.key,.p12,.pfx" onChange={(event) => setForm({ ...form, privateKeyFile: event.target.files?.[0] ?? null })} /></label></div></div>}
          {mode === "advanced" && <div className="advanced-fields">
             <div className="form-grid"><div className="form-group"><label htmlFor="listener-bind">Bind address</label><input id="listener-bind" value={form.bindAddress} onChange={(event) => setForm({ ...form, bindAddress: event.target.value })} placeholder="0.0.0.0" /></div><div className="form-group"><label htmlFor="listener-tls">TLS material</label><div className="select-wrap"><LockKeyhole size={16} /><select id="listener-tls" value={form.tlsMode} onChange={(event) => setForm({ ...form, tlsMode: event.target.value as ListenerTLSMode })}><option value="automatic">Managed automatically</option><option value="external">External certificate reference</option><option value="provided">Provided by agent</option></select><ChevronDown size={15} /></div></div></div>
              <section className="listener-custom-fields">
               <div className="parameter-heading"><div><label>Exchange fields</label><small>Set templated headers and envelope data separately for each direction.</small></div></div>
               <div className="builder-mode" role="tablist" aria-label="Exchange direction">
                 <button type="button" role="tab" aria-selected={fieldTab === "request"} className={fieldTab === "request" ? "active" : ""} onClick={() => setFieldTab("request")}>Request</button>
                 <button type="button" role="tab" aria-selected={fieldTab === "response"} className={fieldTab === "response" ? "active" : ""} onClick={() => setFieldTab("response")}>Response</button>
                </div>
                {fieldTab === "request" && form.protocol === "https" && <div className="form-group listener-method-control"><label htmlFor="listener-http-method">HTTPS request method</label><div className="select-wrap listener-method-select"><select id="listener-http-method" value={form.parameters.find((parameter) => parameter.key === "httpMethod")?.value ?? "POST"} onChange={(event) => setParameter("httpMethod", event.target.value)}><option>GET</option><option>POST</option><option>PUT</option><option>PATCH</option><option>DELETE</option></select><ChevronDown size={17} /></div></div>}
                {fieldTab === "request" && <><div className="parameter-heading"><div><label>Protocol parameters</label><small>These settings belong to the listener request. Use numbers and booleans without quotes.</small></div><button type="button" className="text-button accent" onClick={() => setForm({ ...form, parameters: [...form.parameters, { key: "", value: "" }] })}><Plus size={14} /> Add field</button></div><div className="parameter-list">{protocolParameters.map((parameter) => {
                  const index = form.parameters.indexOf(parameter);
                  return <div className="parameter-editor" key={`${index}-${parameter.key}`}><div className="parameter-row"><input aria-label={`Protocol parameter ${index + 1} name`} value={parameter.key} onChange={(event) => updateParameter(index, "key", event.target.value)} placeholder="parameterName" /><span>=</span><button type="button" className="row-action" aria-label={`Remove protocol parameter ${index + 1}`} onClick={() => setForm({ ...form, parameters: form.parameters.filter((_, parameterIndex) => parameterIndex !== index) })}><X size={14} /></button></div><div className="rich-editor"><div className="rich-toolbar"><span>RICH VALUE</span><select aria-label={`Insert macro for parameter ${index + 1}`} value="" onChange={(event) => { if (event.target.value) insertToken(index, event.target.value); }}><option value="">Insert placeholder</option>{macros.filter((macro) => macro.enabled).map((macro) => <option key={macro.id} value={macro.template}>{macro.name}</option>)}</select><button type="button" onClick={() => insertToken(index, "{{ agent.id }}")}>+ agent.id</button></div><textarea aria-label={`Protocol parameter ${index + 1} value`} value={parameter.value} onChange={(event) => updateParameter(index, "value", event.target.value)} placeholder="Enter text, JSON, or {{ fixed token }}..." rows={2} spellCheck={false} /></div></div>;
                })}</div></>}
                <div className="parameter-heading"><div><label>{fieldTab === "request" ? "Outgoing headers" : "Response headers"}</label><small>{form.protocol === "quic" ? `QUIC carries ${fieldTab} fields as metadata.` : fieldTab === "response" && form.protocol === "wss" ? "WSS response headers are sent during the upgrade; use listener.id-only templates." : "Header names are fixed; values can use supported placeholders."}</small></div><button type="button" className="text-button accent" onClick={() => setForm({ ...form, parameters: [...form.parameters, { key: `${activeHeaderPrefix}X-Custom-Field`, value: "" }] })}><Plus size={14} /> Add header</button></div>
                <div className="parameter-list">{activeHeaders.map(({ parameter, index }) => <div className="parameter-editor" key={`${index}-${parameter.key}`}><div className="parameter-row"><input aria-label={`${fieldTab} header ${index + 1} name`} value={parameter.key.slice(activeHeaderPrefix.length)} onChange={(event) => updateParameter(index, "key", `${activeHeaderPrefix}${event.target.value}`)} placeholder="X-Custom-Field" /><span>:</span><button type="button" className="row-action" aria-label={`Remove ${fieldTab} header ${index + 1}`} onClick={() => setForm({ ...form, parameters: form.parameters.filter((_, parameterIndex) => parameterIndex !== index) })}><X size={14} /></button></div><div className="rich-editor"><div className="rich-toolbar"><span>HEADER VALUE</span><select aria-label={`Insert placeholder for ${fieldTab} header ${index + 1}`} value="" onChange={(event) => { if (event.target.value) insertToken(index, macroTemplateForTab(event.target.value)); }}><option value="">Insert placeholder</option>{macros.filter((macro) => macro.enabled).map((macro) => <option key={macro.id} value={macro.template}>{macro.name}</option>)}</select></div><textarea aria-label={`${fieldTab} header ${index + 1} value`} value={parameter.value} onChange={(event) => updateParameter(index, "value", event.target.value)} placeholder='Example: {{ agent.id }}' rows={2} spellCheck={false} /></div></div>)}</div>
                <div className="form-group"><label htmlFor="listener-envelope-data">{fieldTab === "request" ? "Request envelope data template" : "Response envelope data template"}</label><div className="rich-editor"><div className="rich-toolbar"><span>ENVELOPE DATA</span><select aria-label="Insert envelope placeholder" value="" onChange={(event) => { if (event.target.value) appendParameterToken(bodyKey, macroTemplateForTab(event.target.value)); }}><option value="">Insert placeholder</option>{macros.filter((macro) => macro.enabled).map((macro) => <option key={macro.id} value={macro.template}>{macro.name}</option>)}</select><button type="button" onClick={() => appendParameterToken(bodyKey, "{{ agent.id }}")}>+ agent.id</button></div><textarea id="listener-envelope-data" value={bodyValue} onChange={(event) => setParameter(bodyKey, event.target.value)} placeholder='Leave empty to preserve envelope data; e.g. {"status":"accepted"}' rows={3} spellCheck={false} /></div></div>
             </section>
          </div>}
          <div className="listener-guardrail"><LockKeyhole size={16} /><span><strong>Secure transport required</strong><small>HTTPS, WSS and QUIC configurations are encrypted-channel definitions. Listener runtime and credentials remain outside this form.</small></span></div>
          <div className="command-footer"><p><Fingerprint size={13} /> Creation is recorded in the operator ledger</p><button className="primary-button" disabled={saving || apiOnline !== true}><Plus size={16} />{saving ? "Saving..." : "Create listener draft"}</button></div>
         </form>
      </section>
    </section>
    {selectedListener && <ListenerDetails key={selectedListener.id} listener={selectedListener} onChange={(updated) => setListeners((previous) => previous.map((item) => item.id === updated.id ? updated : item))} onDelete={(id) => setListeners((previous) => previous.filter((item) => item.id !== id))} onClose={() => setSelectedId(null)} />}
  </div>;
}

function OperationsPanel({ clients, commands, setCommands, initialTarget, actorEmail, apiOnline, canManage, onToast }: { clients: Client[]; commands: CommandJob[]; setCommands: Dispatch<SetStateAction<CommandJob[]>>; initialTarget: string; actorEmail: string; apiOnline: boolean | null; canManage: boolean; onToast: (message: string) => void }) {
  const [scope, setScope] = useState<"client" | "all">("client");
  const [target, setTarget] = useState(initialTarget);
  const [command, setCommand] = useState("Get-ComputerInfo | Select-Object WindowsProductName, WindowsVersion, OsUptime");
  const [submitting, setSubmitting] = useState(false);
  const onlineCount = clients.filter((client) => client.status !== "offline").length;
  const selectedTarget = clients.some((client) => client.id === target && client.status !== "offline")
    ? target
    : clients.find((client) => client.status !== "offline")?.id ?? "";

  async function queueCommand(event: FormEvent) {
    event.preventDefault();
    if (!command.trim() || submitting || apiOnline !== true || onlineCount === 0) return;
    if (scope === "all" && !canManage) {
      onToast("Wide-scope commands require superuser access");
      return;
    }
    setSubmitting(true);
    try {
      const job = await api.createCommand({ command, scope, targetId: scope === "client" ? selectedTarget : undefined });
      setCommands((previous) => [job, ...previous]);
      onToast(scope === "all" ? "Campaign action submitted for authority" : "Node action staged securely");
    } catch (error) { onToast(error instanceof Error ? error.message : "Could not queue action"); }
    finally { setSubmitting(false); }
  }

  return <div className="operations-layout fade-in">
    <section className="panel command-builder"><PanelHeader eyebrow="POWERSHELL · OPERATOR CHANNEL" title="Stage an operation" action={<span className="policy-badge"><Crosshair size={13} /> Authority enforced</span>} />
      <form onSubmit={queueCommand}>
         <div className="form-group"><label>Execution scope</label><div className="scope-picker"><button type="button" className={scope === "client" ? "active" : ""} onClick={() => setScope("client")}><Server size={16} /><span><strong>Single node</strong><small>Target one controlled system</small></span></button><button type="button" className={scope === "all" ? "active" : ""} disabled={!canManage} onClick={() => setScope("all")}><Network size={16} /><span><strong>All active nodes</strong><small>{canManage ? `${onlineCount} targets · authority required` : "Superuser access required"}</small></span></button></div></div>
         {scope === "client" && <div className="form-group"><label htmlFor="target">Execution node</label><div className="select-wrap"><Server size={16} /><select id="target" value={selectedTarget} onChange={(event) => setTarget(event.target.value)}>{clients.map((client) => <option key={client.id} value={client.id} disabled={client.status === "offline"}>{client.hostname} · {client.ipAddress}{client.status === "offline" ? " (dormant)" : ""}</option>)}</select><ChevronDown size={15} /></div></div>}
        <div className="form-group"><div className="label-row"><label htmlFor="command">PowerShell command</label><span>Constrained language mode</span></div><div className="code-editor"><div className="editor-bar"><span /><span /><span /><small>operation.ps1</small><b>PS</b></div><div className="editor-body"><span className="line-number">1</span><textarea id="command" value={command} onChange={(event) => setCommand(event.target.value)} spellCheck={false} rows={6} /></div></div></div>
        <div className={`impact-card ${scope === "all" ? "elevated" : ""}`}><div><CircleAlert size={18} /><span><strong>{scope === "all" ? "Wide execution scope" : "Focused execution"}</strong><small>{scope === "all" ? `This action targets ${onlineCount} nodes and requires a second operator.` : "This action targets one node and will be fully tracked."}</small></span></div><span className="impact-level">{scope === "all" ? "AUTHORITY" : "FOCUSED"}</span></div>
        <div className="command-footer"><p><LockKeyhole size={13} /> Results appear when an enrolled agent reports them</p><button className="primary-button" disabled={!command.trim() || submitting || apiOnline !== true || onlineCount === 0}><Zap size={16} /> {submitting ? "Staging..." : scope === "all" ? "Request authority" : "Stage operation"}</button></div>
      </form>
    </section>
     <CommandStream commands={commands} setCommands={setCommands} actor={actorEmail} superuser={canManage} />
  </div>;
}

function SkillsPanel({ skills, setSkills, status, apiOnline, canManage, onToast }: { skills: Skill[]; setSkills: (skills: Skill[]) => void; status: AgentStatus; apiOnline: boolean | null; canManage: boolean; onToast: (message: string) => void }) {
  async function toggleSkill(skill: Skill) {
    if (!canManage) {
      onToast("Only superusers can change capabilities");
      return;
    }
    const updated = skills.map((item) => item.id === skill.id ? { ...item, enabled: !item.enabled } : item);
    setSkills(updated);
    try {
      if (apiOnline !== false) await api.updateSkill(skill.id, !skill.enabled);
      onToast(`${skill.name} ${skill.enabled ? "disabled" : "enabled"}`);
    } catch { setSkills(skills); onToast("Could not update capability loadout"); }
  }
  return <div className="view-stack fade-in">
     <section className="model-banner"><div className="model-visual"><div><BrainCircuit size={28} /></div><span /><i /></div><div className="model-copy"><span>OFFENSIVE REASONING ENGINE</span><h2>{status.model}</h2><p>{status.connected ? "Connected to your OpenAI-compatible operator model." : "Local campaign context is active. Configure the API environment to connect a reasoning model."}</p></div><div className="model-status"><span className={status.connected ? "connected" : "fallback"}><i />{status.connected ? "Provider connected" : "Local engine"}</span><button className="secondary-button" disabled={!canManage} onClick={() => onToast(status.connected ? `${status.model} is connected through the configured provider` : "Configure AI_BASE_URL and AI_API_KEY to connect a provider")}><Settings2 size={15} /> Connection details</button></div></section>
     <section><div className="section-heading"><div><span>CAPABILITY LOADOUT</span><h2>Operator arsenal</h2><p>Enabled capabilities define the context and planning tools available to Nidhogg.</p></div><div className="enabled-count"><strong>{skills.filter((skill) => skill.enabled).length}</strong><span>of {skills.length}<small>armed</small></span></div></div><div className="skills-grid">{skills.map((skill) => <article className={`skill-card ${skill.enabled ? "enabled" : ""}`} key={skill.id}><div className="skill-card-top"><span className={`skill-icon category-${skill.category.toLowerCase()}`}>{skill.category === "Recon" ? <Gauge size={20} /> : skill.category === "Operations" ? <Network size={20} /> : skill.category === "Identity" ? <UserCog size={20} /> : <Zap size={20} />}</span><button role="switch" aria-checked={skill.enabled} disabled={!canManage} className={`toggle ${skill.enabled ? "on" : ""}`} onClick={() => void toggleSkill(skill)}><span /></button></div><span className="skill-category">{skill.category}</span><h3>{skill.name}</h3><p>{skill.description}</p><div className="skill-footer"><span className={`risk-level ${skill.riskLevel.toLowerCase()}`}><i />{skill.riskLevel} profile</span><button disabled={!canManage} onClick={() => onToast(`${skill.name} uses the current ${skill.riskLevel.toLowerCase()} policy profile`)}>Configure <span>→</span></button></div></article>)}</div></section>
     <section className="panel policy-panel"><div className="policy-icon"><Crosshair size={22} /></div><div><strong>Global execution doctrine</strong><p>Wide-scope execution, access chaining and identity actions require explicit operator authority.</p></div><button className="secondary-button" disabled={!canManage} onClick={() => onToast("Doctrine: wide-scope execution requires superuser authority and approval")}>Review doctrine</button></section>
  </div>;
}

function AdministratorsPanel({ administrators, setAdministrators, macros, actorId, apiOnline, onToast }: { administrators: Administrator[]; setAdministrators: Dispatch<SetStateAction<Administrator[]>>; macros: Macro[]; actorId: number; apiOnline: boolean | null; onToast: (message: string) => void }) {
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState({ name: "", email: "", password: "", role: "Normal user", status: "active" });
  const [saving, setSaving] = useState(false);
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<"all" | "active" | "invited" | "disabled">("all");
  const [filterOpen, setFilterOpen] = useState(false);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const selectedOperator = administrators.find((admin) => admin.id === selectedId);
  const visibleAdministrators = administrators.filter((admin) => (statusFilter === "all" || admin.status === statusFilter) && `${admin.name} ${admin.email} ${admin.role}`.toLowerCase().includes(query.toLowerCase()));

  async function invite(event: FormEvent) {
    event.preventDefault(); setSaving(true);
    try {
       const admin = await api.createAdministrator(form);
       setAdministrators((previous) => [...previous, admin]); setModalOpen(false); setForm({ name: "", email: "", password: "", role: "Normal user", status: "active" });
       if (admin.status === "invited") setSelectedId(admin.id);
       onToast(`Operator account created for ${admin.email}`);
    } catch (error) { onToast(error instanceof Error ? error.message : "Could not invite operator"); }
    finally { setSaving(false); }
  }

  return <div className="view-stack fade-in">
    <section className="admin-stat-row"><div className="admin-stat"><Users size={19} /><span><strong>{administrators.length}</strong><small>Total operators</small></span></div><div className="admin-stat"><Crosshair size={19} /><span><strong>{administrators.filter((admin) => admin.status === "active").length}</strong><small>Active operators</small></span></div><div className="admin-stat"><Clock3 size={19} /><span><strong>{administrators.filter((admin) => admin.status === "invited").length}</strong><small>Pending invitations</small></span></div><button className="primary-button" onClick={() => setModalOpen(true)}><Plus size={16} /> Add operator</button></section>
       <section className="panel administrators-panel">
         <div className="table-toolbar"><div className="search-field"><Search size={16} /><input aria-label="Search command operators" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search command operators" /></div><div className="toolbar-popover-wrap"><button className="secondary-button" type="button" aria-expanded={filterOpen} onClick={() => setFilterOpen(!filterOpen)}><SlidersHorizontal size={15} /> Filter</button>{filterOpen && <div className="filter-popover"><strong>Account status</strong>{(["all", "active", "invited", "disabled"] as const).map((status) => <button key={status} className={statusFilter === status ? "active" : ""} onClick={() => { setStatusFilter(status); setFilterOpen(false); }}>{status}</button>)}</div>}</div></div>
         <div className="admin-table-head"><span>Operator</span><span>Command role</span><span>Status</span><span>Last active</span><span /></div>
         {visibleAdministrators.map((admin) => <div className="admin-row" key={admin.id}>
           <div className="admin-identity"><Avatar name={admin.name} /><span><strong>{admin.name}</strong><small>{admin.email}</small></span></div>
           <span className={`role-badge role-${admin.role.toLowerCase().replace(" ", "-")}`}><Crosshair size={13} />{admin.role}</span><span className={`account-status ${admin.status}`}><i />{admin.status}</span>
           <span className="last-active">{admin.status === "invited" ? "Invitation pending" : admin.lastActive ? formatRelativeTime(admin.lastActive) : "No activity recorded"}</span>
           <button className="icon-button" aria-label={`Manage ${admin.name}`} title="Manage operator" onClick={() => setSelectedId(admin.id)}><Ellipsis size={17} /></button>
         </div>)}
         {visibleAdministrators.length === 0 && <div className="empty-state"><Search size={25} /><p>No operators match this view.</p></div>}
       </section>
     <section className="panel macro-library"><PanelHeader eyebrow="SYSTEM RUNTIME VOCABULARY" title="Fixed macros & variables" action={<span className="policy-badge"><LockKeyhole size={13} /> Read only</span>} /><div className="macro-library-note"><Sparkles size={16} /><span>These definitions are fixed by the agent protocol and are available in the listener rich editor. They are evaluated only by an authorized Rust agent runtime.</span></div><div className="macro-list">{macros.map((macro) => <div className="macro-row" key={macro.id}><span className={`macro-kind ${macro.kind}`}>{macro.kind === "macro" ? "ƒ" : "◇"}</span><div><strong>{macro.name}</strong><small>{macro.description}</small></div><code>{macro.template}</code><span className="account-status"><i />fixed</span></div>)}</div></section>
      <section className="access-note"><Fingerprint size={20} /><div><strong>Command authority is tracked</strong><p>Operator role changes and sensitive actions are written to the operation ledger.</p></div><span className="policy-badge">Recorded automatically</span></section>
      {modalOpen && <div className="modal-backdrop"><div className="modal" role="dialog" aria-modal="true" aria-label="Add operator">
        <div className="modal-header"><div><span>COMMAND AUTHORITY</span><h2>Add campaign operator</h2></div><button className="icon-button" onClick={() => setModalOpen(false)} aria-label="Close dialog"><X size={18} /></button></div>
        <form onSubmit={invite}>
          <div className="form-group"><label htmlFor="admin-name">Operator name</label><input id="admin-name" required value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} /></div>
          <div className="form-group"><label htmlFor="admin-email">Operator email</label><input id="admin-email" type="email" required value={form.email} onChange={(event) => setForm({ ...form, email: event.target.value })} /></div>
          <label className="management-label">Account setup<select value={form.status} onChange={(event) => setForm({ ...form, status: event.target.value })}><option value="active">Set password now</option><option value="invited">Invite operator</option></select></label>
          {form.status === "active" && <div className="form-group"><label htmlFor="admin-password">Temporary password</label><input id="admin-password" type="password" minLength={8} maxLength={72} required value={form.password} onChange={(event) => setForm({ ...form, password: event.target.value })} /></div>}
          <div className="form-group"><label htmlFor="admin-role">Account role</label><div className="select-wrap"><Crosshair size={16} /><select id="admin-role" value={form.role} onChange={(event) => setForm({ ...form, role: event.target.value })}><option>Normal user</option><option>Superuser</option></select><ChevronDown size={15} /></div></div>
          <div className="modal-actions"><button type="button" className="secondary-button" onClick={() => setModalOpen(false)}>Cancel</button><button className="primary-button" disabled={saving || apiOnline !== true}>{saving ? "Creating..." : "Create operator account"}</button></div>
        </form>
      </div></div>}
      {selectedOperator && <OperatorDetails key={selectedOperator.id} operator={selectedOperator} actorId={actorId} onSaved={(updated) => setAdministrators((previous) => previous.map((item) => item.id === updated.id ? updated : item))} onClose={() => setSelectedId(null)} />}
  </div>;
}

function Avatar({ name }: { name: string }) {
  return <span className="avatar">{initials(name)}</span>;
}

function initials(name: string) {
  return name.split(" ").filter(Boolean).map((part) => part[0]).slice(0, 2).join("").toUpperCase() || "?";
}

function telemetryAverage(data: DashboardData["telemetry"]) {
  if (data.length === 0) return 0;
  return Math.round(data.reduce((total, item) => total + item.healthy, 0) / data.length);
}

function contextQuality(dashboard: DashboardData, clients: Client[]) {
  if (clients.length === 0) return 0;
  const telemetryScore = dashboard.telemetry.length > 0 ? 50 : 0;
  const currentNodesScore = dashboard.endpoints.total > 0 ? 35 : 0;
  const freshDataScore = dashboard.updatedAt ? 15 : 0;
  return Math.min(100, telemetryScore + currentNodesScore + freshDataScore);
}


function formatRelativeTime(value: string) {
  const timestamp = new Date(value).getTime();
  if (!Number.isFinite(timestamp)) return "unknown";
  const seconds = Math.max(0, Math.round((Date.now() - timestamp) / 1000));
  if (seconds < 10) return "seconds ago";
  if (seconds < 60) return `${seconds}s ago`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  return `${Math.round(minutes / 60)}h ago`;
}

function formatTime(value: string) {
  return new Intl.DateTimeFormat("en", { hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}
