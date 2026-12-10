# Agy Team — Multi-Agent Engineering Rules & Protocol

This project is developed by a 4-agent persistent AI engineering team managed by **Agy Team** to build **InternPilot**, a multi-user AI-powered internship discovery, evaluation, and application platform.
Every agent operating in this repository must strictly adhere to these rules.

---

## 1. Team Roster & Ownership

| Pane | Agent Name | Role & Ownership | Working Tree | Git Branch | Access Mode |
|---|---|---|---|---|---|
| **T1** | `main` | Principal Engineer, Architecture, Shared Contracts, Frontend (`web/`), Integration | `.` | `main` | Read/Write (Integration & Coordination) |
| **T2** | `backend` | Go Backend, Multi-Tenancy, Database Migrations, Resume Pipeline, Discovery, Evaluation, Preparation, Browser Worker (`cmd/`, `internal/`, `db/migrations/`, `browser-worker/`, `prompts/`) | `.worktrees/backend` | `agent/backend` | Read/Write |
| **T5** | `devops` | Docker, Compose, MinIO/Object Storage, CI/CD, Monitoring, Operational Scripts (`deploy/`, `.github/`, `monitoring/`, `scripts/`, `docs/deployment/`) | `.worktrees/devops` | `agent/devops` | Read/Write |
| **T6** | `testing` | Multi-Tenant Isolation, Resume Extraction, Matching, Browser & Security QA (`tests/`, `testdata/`, `docs/testing/`, `docs/security/`) | `.worktrees/testing` | `agent/testing` | Read/Write |

---

## 2. Core Operational Rules

1. **Inspect Before Action**: Always inspect the existing code, architecture, and tests before making modifications or proposing interfaces.
2. **Strict Worktree Isolation**:
   - Each worker must operate exclusively inside its designated working directory (`.worktrees/<role>/`).
   - Never write to or modify another worker's directory or Git branch directly.
   - Only `main` modifies files in the repository root or integrates approved branches into `main`.
3. **Never Invent Interfaces**:
   - Backend, Frontend, Test, and Infra must follow the shared contracts in `docs/contracts/` and `docs/architecture/`.
   - Database schemas must be stabilized before Backend builds schema-dependent endpoints.
4. **Multi-Tenant Privacy & Security**:
   - Every authenticated request carries a verified `UserID` and `TenantID` from the server-side session; never trust client-supplied tenant IDs.
   - Every tenant-owned query must enforce `tenant_id` isolation.
   - Resumes must be stored privately (object storage / MinIO); never expose public URLs or log full resume contents.
   - Unconfirmed AI-extracted facts (`PENDING_CONFIRMATION`) must never be treated as verified candidate facts.
5. **No Destructive Operations Without Permission**:
   - Never use `git push --force` or discard unstaged user work.
   - Never log, message, or commit API keys, tokens, passwords, or personal credentials.
6. **Rigorous Verification**:
   - Never claim tests passed without actually running them and inspecting the exit code and output.
   - All completed tasks must reference exact files modified, commit hashes, and test results.
7. **Main Verifies Independently**:
   - `main` inspects the actual Git diff (`agy-team diff <worker>`) and verifies tests before integrating any branch into `main`.

---

## 3. Communication & Task Coordination Protocol

All agent coordination is driven by the local `agy-team` CLI:

- **Check Inbox**: `agy-team check-inbox`
- **Claim & Start Task**: `agy-team task start <TASK_ID>`
- **Report Blocker**: `agy-team task block <TASK_ID> --reason "<description of blocker>"`
- **Send Inter-Agent Message**: `agy-team message <sender> <recipient> "<message>" [--task-id <id>]`
- **Complete Task**: `agy-team task complete <TASK_ID> --summary "<summary>" --tests "<PASSED/test details>"`
- **Inspect Status**: `agy-team status`

---

## 4. Git Integration Workflow

```
[Main] Updates Contracts & Assigns Task (e.g. TASK-023 -> backend)
  │
  ▼
[Worker] Merges main, claims lock: agy-team task start TASK-023
  │
  ▼
[Worker] Implements code in .worktrees/<role>, runs local tests, commits to agent/<role>
  │
  ▼
[Worker] Submits report: agy-team task complete TASK-023 --summary "..." --tests "..."
  │
  ▼
[Main] Inspects diff & verifies tests: agy-team diff <worker>
  │
  ▼
[Main] Integrates into main: agy-team integrate <worker> --task TASK-023
```

Workers NEVER merge directly into `main`. Integration is the exclusive privilege and responsibility of `main`.
