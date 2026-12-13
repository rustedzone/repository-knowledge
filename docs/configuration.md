# Configuration and contract

## File map in a consuming repository

| Path | Owner | Purpose |
| --- | --- | --- |
| `.repo-knowledge/policy/*` | Toolkit | Installed shared policy and defaults. |
| `.repo-knowledge/schemas/*` | Toolkit | Installed JSON Schema interfaces. |
| `.repo-knowledge/tools/coverage-hashes.sh`, `.ps1` | Toolkit | Read-only batch SHA-256 helpers for reviewed coverage citations; installed and updated with the toolkit. |
| `.agents/skills/repository-knowledge/*` | Toolkit | Shared Codex and Antigravity IDE skill. |
| `.claude/skills/repository-knowledge/*` | Toolkit | Claude Code skill. |
| `.cursor/skills/repository-knowledge/*` | Toolkit | Cursor skill. |
| `.agents/rules/repository-knowledge.md` | Toolkit | Antigravity IDE prompt-routing rule. |
| `.claude/rules/repository-knowledge.md` | Toolkit | Claude Code prompt-routing rule. |
| `.cursor/rules/repository-knowledge.mdc` | Toolkit | Cursor always-applied prompt-routing rule. |
| `.codex/hooks.json` nested `SessionStart` entry | Shared | Toolkit owns only its exact Codex preflight command; all unrelated hook configuration is consumer-owned. |
| `.claude/settings.json` nested `SessionStart` entry | Shared | Toolkit owns only its exact Claude Code preflight command; all unrelated settings and hooks are consumer-owned. |
| `.agents/hooks.json` `repository-knowledge-preflight` entry | Shared | Toolkit owns only its named Antigravity preflight entries; all other hook configuration is consumer-owned. |
| `.cursor/hooks.json` nested `sessionStart` entry | Shared | Toolkit owns only its exact Cursor preflight command; all unrelated hook configuration is consumer-owned. |
| `.repo-knowledge/toolkit.json` | Toolkit-generated | Version, source, agent adapters, per-agent preflight modes, context profile, ownership manifest, and managed-file digests. |
| `AGENTS.md` managed block | Toolkit | Codex prompt routing; surrounding instructions remain consumer-owned. |
| `.repo-knowledge/repository.json` | Consumer | Repository identity, knowledge routes, and CI mode. |
| `.repo-knowledge/local-invariants.json` | Consumer | Repository-specific objective or semantic contracts. |
| `.repo-knowledge/local-impact-rules.json` | Consumer | Additional globs, classifiers, and enforced mappings. |
| `.repo-knowledge/scan-state.json` | Consumer-generated | Last structural inventory, module and root-file fingerprints, and scan commit provenance. |
| `.repo-knowledge/semantic-coverage.json` | Consumer | Optional versioned assessment of traced capabilities, source evidence, and known gaps. |
| `.repo-knowledge/doc-impact.json` | Consumer-generated | Decision bound to the current material changed-path fingerprint. |
| `.repo-knowledge/schemas/work-evidence.schema.json` | Toolkit | Interface for a strict-session completion receipt bound to current file content and successful checks. |
| `.repo-knowledge/schemas/semantic-coverage.schema.json` | Toolkit | Interface for the optional semantic coverage report. |
| `docs/**` | Consumer | Generated catalogs and maintained semantic knowledge. |

The release binary is installed on developer machines and CI runners, not committed into the consuming repository. The managed skill includes platform bootstrap helpers so a clone with a missing command can recover its pinned binary after explicit user permission; those helpers remain toolkit-owned and their digests are recorded in the manifest.

Toolkit-managed adapter rules and skills are excluded from structural scan inventory and ignored by default documentation-impact classification. A shared hook container is excluded from scan only when removing the toolkit entry leaves it empty; a container with consumer settings remains normal repository evidence. Hook containers are not blanket-ignored by documentation-impact classification because that would conceal consumer hook changes.

`audit` checks scan freshness against the current inventory and warns about drift. A snapshot-only commit leaves the scan fresh. For the scan input scope and compatibility with older snapshots, see [operation guidance](../skills/repository-knowledge/references/operations.md#audit).

The generated inventory is an optional structural appendix. Semantic guides, `docs/index.md`, and capability routes are consumer-owned knowledge maintained by agents and humans after evidence inspection. An empty `capabilities` list causes `audit` to report `no-knowledge-routes`.

An explicit semantic rescan may add `.repo-knowledge/semantic-coverage.json`. `coverage-check` validates its structure, paths, and cited file digests; it does not judge the truth of a trace or detect every missing capability. The report is loaded on demand, not injected into preflight. A missing report does not alter `audit` or `doctor`; CI treats it according to `ci.coverage_enforcement` below. The report is ignored by documentation-impact classification so it cannot stand in for a guide change.

`ci.coverage_enforcement` controls the separate diff-scoped coverage check. `off` is the default for existing installations. `advisory` publishes findings without blocking; if the report is absent, the result is `not_assessed`. `changed` fails when the report is absent or an affected citation points to a missing or stale file. It does not fail on old, untouched stale citations. Added material files without citations produce advisory findings in either active mode. This setting is independent of `ci.enforcement`, which controls documentation impact. Set it in `.repo-knowledge/repository.json` and update CI to a release containing `coverage-impact` together.

Run `repo-knowledge coverage-impact --worktree` before committing. This checks staged and unstaged changes against `HEAD`, includes non-ignored untracked files, and uses local file contents for digests. Pass `--base <full-object-id>` to include task changes that have already been committed. Local exit status is independent of `ci.coverage_enforcement`. A stale affected citation or a removed baseline report fails, and a repository without a baseline returns `not_assessed`. Review advisory additions against the affected capability's evidence in the ledger, `repository.json`, and `docs/index.md`.

## Per-agent preflight modes

`preflight_modes` is toolkit-generated installation metadata, not shared policy. `observe` is the default and only injects lifecycle context. `strict` adds the selected host's toolkit-managed tool gate and requires activation with selected documentation routes before repository-local discovery or mutation tools run. Updates retain recorded modes unless an explicit `--agent-preflight AGENT=MODE` flag changes them. `antigravity_preflight` is retained as a compatibility field for repositories installed by older releases.

`preflight_context` selects `full` or `compact` hook content and is also retained on update. `full` remains the default and injects bounded copies of the installed contract, repository configuration, and index. `compact` injects the safety/routing contract plus a bounded index, then requires the skill to read selected artifacts from disk. `hook-context --metrics` measures the base profile without creating a strict session and reports only its byte and character counts, generation milliseconds, artifact count, and route count; it never returns the measured content as telemetry. An actual strict hook invocation records the complete injected payload measurement, including its strict status block, in temporary session state.

The native reader accepts up to 1 MiB per regular knowledge file inside the installed root. Use a repository-relative documentation index and relative links whose targets stay inside the root. An invalid file prevents native context from loading. In strict mode the gate denies requests until the input is corrected and the session is activated again. The strict fingerprint includes the manifest as well as the three knowledge files.

The activation `workflow` is temporary session state, not installed policy. `standard` is the default. `scoped` is an agent-selected fast path for a clearly bounded low-risk fix. The completion validator deterministically escalates scoped work when the diff classifier finds API, authorization, persistence, integration, configuration, or deployment paths.

Strict sessions keep verification records in the existing owner-only temporary state directory. A record contains the command arguments, timestamps, exit code, output digest, and a content-sensitive worktree fingerprint—not command output, prompt text, source content, or documentation content. `evidence-report` accepts only successful records matching the current fingerprint. Evidence references are existence-checked paths with optional `#anchor` attribution; the runtime does not claim semantic validation of the anchor.

## Capabilities

A verified capability entry routes agents and audits to real documentation and evidence:

```json
{
  "id": "public-api",
  "documentation": ["docs/api/public-api.md"],
  "evidence": ["openapi/openapi.json", "src/http/"]
}
```

Do not copy scan signals directly into this list without verification. Capability absence means “not declared,” not “does not exist.”

## Local impact mappings

In enforced mode, a consumer may require a classified change to touch a particular documentation route:

```json
{
  "required_doc_mappings": {
    "persistence": ["docs/data/**"],
    "authorization": ["docs/security/authorization.md"]
  }
}
```

Only configure mappings deterministic enough to block a merge. Keep fuzzy semantic checks advisory.

## Impact acknowledgments

Run the binary instead of editing the fingerprint by hand:

```bash
repo-knowledge acknowledge \
  --impact not-required \
  --reason "Internal refactor; public behavior and operating model are unchanged."
```

The fingerprint covers material changed paths and statuses while excluding documentation and the acknowledgment itself. Any later material path change invalidates the decision.
