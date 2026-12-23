# Nidhogg Command

Nidhogg Command is an AI-assisted operations dashboard for defensive Windows fleet administration. This first slice provides the management plane: a responsive command-center UI, a Gin/GORM API, SQLite persistence, an OpenAI-compatible model bridge, and approval-aware operation queues.

## Included

- Live command-center view with endpoint health, risk, telemetry, and recommendations
- Sentinel chat with persisted history and an OpenAI-compatible provider bridge
- Local contextual fallback when no AI provider is configured
- Agent skill policy controls with an audit record
- Windows endpoint inventory and per-client operation targeting
- Fleet-wide command requests that require approval
- Cookie-backed operator authentication with `Superuser` and `Normal user` roles
- Superuser access to every listener, agent, operator, capability, and fleet-wide action
- Normal-user access to owned listeners and agents, AI assistance, and single-node operation staging
- Responsive desktop and mobile layouts
- Seeded development data for immediate evaluation

## Architecture

```text
web/                 Next.js 16 dashboard
api/cmd/server/      Go service entry point
api/internal/app/    Gin routes, GORM models, model bridge, and tests
api/internal/listener/ Protocol-specific HTTPS, WSS, and raw QUIC servers
docker-compose.yml   Local container deployment
```

The API now supports listener lifecycle management, single-use enrollment tokens, authenticated agent task pickup, incremental results, operator invitations and per-agent telemetry. The frontend polls command output and telemetry while their detail views are open. A native Windows/Rust execution client is not included in this repository.

## Management workflows

1. **Listeners:** select a listener name to inspect its configuration, edit it, activate, disable or delete it. Active listeners must be disabled before edits/deletion. Activation binds an HTTPS, WSS, or raw QUIC server on the configured address and port and enables enrollment/task pickup. QUIC uses ALPN `mte/1` and one envelope per bidirectional stream. External TLS requires uploaded files before activation; automatic TLS creates a self-signed certificate that agents must explicitly trust. Agent-provided TLS is not supported by the server runtime. A listener with enrolled agents can be disabled but cannot be deleted.
2. **Commands:** single-agent jobs queue immediately. Fleet-wide jobs freeze their target set at creation and require approval from a different superuser. Open a job to approve/cancel it and inspect output per agent. Cancelling an unclaimed task is immediate; a running task stays `cancelling` until the agent acknowledges it or reports its actual terminal result.
3. **Enrollment:** Node network → Enroll agent generates a single-use token for an active listener. Tokens expire after 5–1440 minutes and can be revoked. Agents inherit the listener owner's account. Raw bootstrap tokens and device credentials are only returned once; only hashes are persisted.
4. **Operators:** superusers can edit roles, disable/enable accounts, and generate/resend invitations. Role/status changes revoke sessions; the last active superuser cannot be disabled or demoted. Invitations expire after 48 hours and issuing another invalidates the previous link. Accepting one sets a password and activates the account.
5. **Agent details:** select an agent hostname for metadata, resource history, and recent visible jobs. History contains actual reported samples, not generated chart data. The view shows up to 240 samples from the selected 1-hour to 7-day window and a table of the newest 20.

Changes to seeded operator roles/status and listener configuration/deletion survive restarts.

### Invitation email

Without SMTP, the UI returns a copyable invitation link and explicitly shows manual delivery. To email invitations, configure:

```text
SMTP_ADDRESS=smtp.example.com:587
SMTP_USERNAME=...
SMTP_PASSWORD=...
SMTP_FROM=Nidhogg <nidhogg@example.com>
```

SMTP uses STARTTLS and bounded connection timeouts. `ALLOWED_ORIGIN` (Compose: `PUBLIC_WEB_URL`) determines the acceptance-link base URL. Email failures are shown in the UI with a manual delivery link. An invitation token is carried in the URL fragment to keep it out of HTTP request logs.

### Device API contract

All paths below are under `/api/v1`. Device routes use `Authorization: Bearer <credential>`, separate from operator cookies. Bootstrap enrollment is the only device request without a device credential.

### Listener agent builds

The listener detail dialog can build and download a configured, trusted Rust
project for `x86_64-pc-windows-msvc`. The API runs Cargo's default debug
profile through the `msvc-wine-rust` linker. No production agent is included;
`api/testdata/build-fixture` is a nonfunctional compilation fixture.

The API container provides Rust, the MSVC Rust target and Wine, but it does
not include Microsoft build tools or the Windows SDK. On a Linux host, follow
the [msvc-wine-rust instructions](https://github.com/est31/msvc-wine-rust)
to review and accept the applicable Microsoft licenses and provision its
`extracted` directory. The project warns that compiling C/C++ dependencies is
not supported. Mount that complete provisioned directory and the trusted Rust
source into the API container using the provided Compose override:

```bash
export MSVC_WINE_DIR=/absolute/path/to/msvc-wine-rust
export AGENT_SOURCE_DIR=/absolute/path/to/rust/project
export AGENT_BINARY_NAME=nidhogg-worker
export AGENT_BUILD_FEATURES=nidhogg-worker
docker compose -f docker-compose.yml -f docker-compose.builder.example.yml up --build -d
```

The project must contain `Cargo.toml`, a matching binary target and a
`Cargo.lock` suitable for a read-only source mount. Optional
`AGENT_BUILD_FEATURES` is a comma-separated Cargo feature list passed to that
build. The builder sets
`NIDHOGG_LISTENER_CONFIG` to a temporary UTF-8 JSON file with `listenerId`,
`protocol`, `publicHost`, `port`, `tlsMode`, and `parameters`. The agent must
explicitly read this file at compile time, for example with
`include_str!(env!("NIDHOGG_LISTENER_CONFIG"))`; the builder cannot verify
that a project actually embeds or uses it. No enrollment token or server TLS
private key is included automatically. Custom parameters can contain secrets:
if the agent embeds them, anyone with the executable can extract them.

The `multi-transport-envelope` Rust project can be built with
`AGENT_BINARY_NAME=nidhogg-worker` and
`AGENT_BUILD_FEATURES=nidhogg-worker`. Its `build.rs` validates and embeds the
listener JSON. This worker currently performs one authenticated HTTPS or WSS
envelope exchange; it does not claim or execute Nidhogg tasks.

Only listener owners and superusers may request a build. Builds run one at a
time, time out after ten minutes, use a temporary target directory, and are
audited. Cargo build scripts and dependencies execute code: configure only
trusted source and toolchains, and use an isolated deployment for builds.
Compiler output is not returned to the browser. The generated fixture is
only for checking the compiler and is not an operational agent.

### Multi-transport envelope

The server now exposes the compatible transport envelope on:

```text
POST /transport/listeners/:listenerId/https
GET  /transport/listeners/:listenerId/wss
```

HTTPS carries one JSON envelope in each direction; WSS carries one binary
envelope in each direction. Both require the enrolled device bearer credential,
enforce the 1 MiB wire limit, and use the Rust module's `client_id`, `msg_id`,
optional `job_id`, and standard padded-base64 `data` fields. The shared
`PayloadCipher` implements the Rust XChaCha20-Poly1305 version-1 format for
callers with an independently provisioned 32-byte key. Listener protocol
servers are isolated in `api/internal/listener`; QUIC uses raw QUIC over UDP
with ALPN `mte/1`, not HTTP/3.

The API container publishes TCP and UDP listener ports 8443–8453, plus UDP
port 4433 for the default QUIC preset, in addition to port 8080. When using
Docker Compose, bind listeners to `0.0.0.0` and use those published ports;
other ports require an explicit host port mapping. Active
listeners are restored at startup. If a saved listener cannot bind or its
certificate cannot load, it is disabled and recorded as `listener.start_failed`
rather than preventing the API from starting.

| Method / path | Body / response |
| --- | --- |
| `POST /device/enroll` | `{ "token": "...", "hostname": "WS-001", "os": "Windows 11", "agentBuild": "1.0" }` → `{ client, credential }` |
| `POST /device/heartbeat` | `{ "cpu": 12, "memory": 48 }` (0–100) → updated agent; retains 7 days of samples |
| `POST /device/tasks/claim` | Atomically claims one queued task for that agent; `{ execution, command }` or `204` |
| `GET /device/tasks/:id` | Returns task status and last accepted sequence; agents use it to observe cancellation |
| `POST /device/tasks/:id/results` | `{ "sequence": 1, "status": "running", "output": "cumulative stdout/stderr" }` |

Result sequences start at 1 and increase by one. Output is a cumulative snapshot, capped at 1 MiB per task. Exact retries are idempotent; stale/out-of-order updates are rejected. Terminal status is `completed`, `failed`, or `cancelled`; completed/failed results require `exitCode` (zero for completed). A disconnected agent's running task is not automatically re-executed, avoiding duplicate side effects.

The Rust repository includes a one-shot transport probe. Build it from the
listener details action, enroll the device separately, then provide the
one-time-issued device credential at runtime:

```powershell
$env:NIDHOGG_DEVICE_CREDENTIAL = "<device-credential>"
.\nidhogg-worker.exe --client-id <enrolled-client-id> --data "local smoke"
```

The probe sends one `TransportMessage` and reports the correlated reply. It
does not enroll devices, poll jobs, or execute commands. Use the **Enroll
agent** panel action to issue a single-use token and enroll the device first.

The conversation packet contract is also defined for transport integration:

```json
{"agent_id":"alex_33"}
{"agent_id":"alex_33","job_id":"j_1","job_type":"render_cmd","data":"ipconfig /all"}
{"agent_id":"alex_33","job_id":"j_1","status":"success","data":"command output"}
```

The Go API validates these packets through `JobRequest`, `JobAssignment`, and
`JobResult`; file and other job types will use the same contract.

Disabled listeners stop enrollment and new task claims. Existing agents can still report results/telemetry and acknowledge cancellation. Disabling an owner account blocks its agent credentials and revokes unused bootstrap tokens.

Operator API additions:

```text
GET/PATCH/DELETE /listeners/:id
POST /listeners/:id/activate
POST /listeners/:id/disable
GET /commands/:id
POST /commands/:id/approve
POST /commands/:id/cancel
GET/POST /enrollment-tokens
DELETE /enrollment-tokens/:id
PATCH /administrators/:id
POST /administrators/:id/invitation
POST /auth/accept-invitation
GET /clients/:id?hours=24
```

## Local Development

Requirements: Go 1.24 or newer, Node.js 22 or newer, and npm.

Install and start the API:

```bash
go -C api mod download
make api
```

In another terminal, install and start the dashboard:

```bash
npm --prefix web install
make web
```

Open `http://localhost:3000`. The API listens on `http://localhost:8080` and creates `api/nidhogg.db` on first start.

### Seeded development accounts

All seeded development accounts use the password `ChangeMe123!`:

| Account | Role |
| --- | --- |
| `alex@nidhogg.local` | Superuser |
| `nora@nidhogg.local` | Normal user |
| `mika@nidhogg.local` | Normal user |

Change or replace these credentials before any shared or production deployment.

## AI Provider

The model bridge accepts an OpenAI-compatible `/chat/completions` API. Configure it before starting the API:

```bash
export AI_BASE_URL="https://api.openai.com/v1"
export AI_API_KEY="your-provider-key"
export AI_MODEL="your-model-id"
make api
```

Without those values, Sentinel uses a labeled local fallback based on current fleet context. Keys remain server-side and are never exposed to Next.js.

## Containers

```bash
docker compose up --build
```

For a remote deployment, set `PUBLIC_WEB_URL` and `PUBLIC_API_URL` before building. `PUBLIC_API_URL` must be reachable by the operator's browser, not only from inside the Compose network.

## Verification

```bash
make test
make lint
make build
```

## Security Boundary

This is a management-plane foundation, not a production-ready remote administration service. Before connecting real clients, add SSO or passkeys, password rotation and recovery, mTLS device identity, signed task envelopes, allowlisted command policies, two-person approval for disruptive actions, rate limiting, immutable external audit storage, and encrypted result retention.
