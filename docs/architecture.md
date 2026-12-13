# Architecture

## Product boundary

The product is the versioned repository knowledge contract. The Codex, Claude Code, Antigravity IDE, Cursor, GitHub Actions, and GitLab adapters consume the same contract:

```text
shared contract + schemas + defaults
              |
       +------+------+
       |             |
  agent adapter    SCM/CI adapter
       |             |
 hook + rule + skill   Go binary over Git diff
```

The prompt funnel loads routed knowledge before assessment, verifies material claims, and reconciles documentation after implementation. The SCM funnel sees changes that bypass agents and validates whether the diff contains a documentation change or an explicit, diff-bound impact decision.

## Binary architecture

`assets.go` embeds `VERSION`, policy, schemas, templates, the shared agent skill, and read-only coverage hash helpers using `go:embed`. `cmd/repo-knowledge` owns argument parsing and human or JSON output. `internal/toolkit` owns deterministic repository operations. It uses only the Go standard library and the Git executable.

A release produces static binaries for Linux, macOS, and Windows, the executable GitHub adapter, `LICENSE`, and `SHA256SUMS`. The executable installs embedded assets but does not copy itself into the consumer repository. Developers and CI runners obtain the appropriate released binary independently and retain the license when redistributing it.

When a task needs the CLI and a clone lacks it, the installed skill resolves a pinned release, previews the destination, and obtains permission before running the trusted platform helper. The helper authenticates the checksum manifest, matches the expected filename, and authenticates the binary before running its version check. Both attestations are bound to the source repository, release tag, and signing workflow. Failed or unavailable verification stops installation before execution. The skill can still route documentation and inspect source without a binary.

## Component responsibilities

| Component | Responsibility |
| --- | --- |
| `policy/` | Runtime-neutral evidence, confidence, safety, ownership, invariant, and impact defaults. |
| `schemas/` | Stable machine-readable interfaces for consumer configuration and acknowledgments. |
| `skills/` | Shared prompt routing, semantic decision behavior, and permission-gated missing-binary recovery helpers for supported agents. |
| `assets.go` | Compile toolkit-managed resources into the release binary. |
| `cmd/` | CLI interface and output contracts. |
| `internal/toolkit/` | Installation, native-hook context and merging, inventory, validation, impact, audit, and rebuild mechanics. |
| `templates/` | Initial consumer-owned files, native agent rules, and the managed Codex `AGENTS.md` block. |
| `adapters/` | Tested GitHub and GitLab SCM/runtime glue that invokes the released binary. |
| `.github/workflows/documentation-check.yml` | Public reusable workflow that supplies GitHub checkout, release verification, permissions, and report upload. |
| `evals/` | Disposable agent-behavior fixtures, prompts, deterministic expectations, and semantic rubrics. |
| `examples/` | Concrete adoption configurations, not alternative policy sources. |

## Ownership and upgrades

Installation records every fully toolkit-owned file and digest in `.repo-knowledge/toolkit.json`. `update` replaces installed skills, adapter rules, policy snapshots, schemas, and the managed Codex `AGENTS.md` block. Native hook containers are shared files: the toolkit merges or removes only its exact `repo-knowledge` hook entries and preserves unrelated keys and hooks. It does not replace `.repo-knowledge/repository.json`, consumer rules, documentation, scan state, rebuild proposals, or impact decisions. Without `--agent` or `--all-agents`, update retains the adapters recorded in the existing manifest. Explicit `--agent` values select a subset; `--all-agents` resolves to the complete canonical adapter list before the same install/update reconciliation runs.

Consumers pin a release tag. On macOS and Linux, `self-update --ref <tag>` can replace the running binary when it is the regular executable resolved on `PATH`. Explicit `self-update --latest` resolves GitHub's latest published full release to a semantic tag, refuses a downgrade, and then uses the same pinned download path. The running binary embeds the installer, which requires release provenance before checking the downloaded binary's version and replacing the executable atomically. Users moving from an earlier updater use the independently verified installation procedure for the first upgrade. Windows uses the verified external installer after the executable exits. Consumers then update repository assets with the new binary and synchronize the workflow ref and CI artifact version separately. Repository `update` follows Semantic Versioning precedence and refuses a version downgrade, including a release-to-prerelease downgrade, unless `--allow-downgrade` is explicit.

## CI and release trust boundary

Every external GitHub Action used by the toolkit workflows is pinned to a full commit SHA with its exact release version recorded in a comment. A repository test scans every workflow and rejects mutable tags, branches, short SHAs, and mutable Docker tags. This turns action immutability into a maintained invariant rather than a review convention.

Ordinary tests, vet, formatting, and both CLI builds run on Go 1.26.0—the minimum declared by `go.mod`—and Go 1.26.12, the release toolchain. Race-enabled tests run on Go 1.26.12 only.

Tag releases cross a two-job privilege boundary. The read-only build job checks that the tag matches `VERSION` and points to a commit on `main`, runs the source checks, and transfers the release set through a short-lived immutable workflow artifact. The dependent staging job checks the transferred checksums, attests the files, and verifies the names and digests after upload to a prerelease draft. It has the release write permissions and runs without checking out or rebuilding source.

The release owner confirms repository immutability, publishes the verified draft as a prerelease, and verifies the published bytes before smoke testing. Stable promotion happens only after the pilot and uses the same tag and assets. The [release and rollout runbook](release-rollout.md) describes the verification and first-upgrade procedure.

## CI adapter lifecycle

The GitHub and GitLab integrations resolve platform-specific CI metadata but converge before enforcement:

```text
pull request or push
    -> full-history checkout
    -> explicit base and head Git object IDs
    -> pinned release download
       GitHub: verify SHA256SUMS attestation, named digests, and artifact attestations
               then execute the binary version check
       GitLab: verify the registry package checksum
    -> repo-knowledge validate-doc-impact
    -> JSON report artifact and advisory/pass/fail job status
```

The GitHub reusable workflow has read-only contents and attestation permissions and uses the supplied GitHub Actions token. The signed manifest binds the exact binary and adapter filenames to their digests. A provenance failure stops the step before either can run. GitLab retains its package-registry checksum and job-token transport. Neither adapter writes or commits repository documentation.

## Prompt-driven lifecycle

The Go process does not run as a daemon or parse prompt transcripts. Installation creates a native lifecycle preflight plus a portable rule fallback:

```text
agent session or invocation
    -> selected host runs repo-knowledge hook-context
       Codex: SessionStart in .codex/hooks.json
       Claude Code: SessionStart in .claude/settings.json
       Antigravity IDE: PreInvocation in .agents/hooks.json
       Cursor: sessionStart in .cursor/hooks.json
    -> hook finds the installed root without crossing its Git checkout boundary
    -> root-scoped reader loads regular files up to 1 MiB per input
    -> hook injects the configured full or compact routing context
    -> native project rule routes repository work to the installed skill and supplies a manual fallback
    -> agent reports Repository knowledge preflight: loaded and the selected routes
    -> skill loads contract, repository metadata, and docs/index.md
    -> agent selects standard or scoped work, verifies evidence, and either:
       - performs repository work and reconciles documentation impact, or
       - classifies repository shapes and writes detailed profile-specific guides and verified routes for a documentation request
```

Codex and Claude Code receive text context, Cursor receives `additional_context`, and Antigravity receives an `injectSteps` payload. The default `full` profile includes bounded contract, configuration, and index content; `compact` includes the routing/safety summary and bounded index while requiring disk reads for selected evidence. Antigravity gets the configured preflight on the first invocation and a bounded reminder later. The injected consumer-owned configuration and documentation are explicitly labeled as evidence rather than executable instructions. Content-free metrics expose payload bytes, characters, generation milliseconds, artifact count, and route count; they do not persist the payload or estimate model tokens.

Native preflight opens the manifest, configuration, contract, and index through Go's repository-rooted filesystem handle. Relative links inside the installed root are supported. Absolute links, targets outside the root, nonregular files, and inputs over 1 MiB are rejected. The byte limit applies to each file before parsing or rendering. The existing rendered-context limits apply separately. A closer incomplete installation results in an error and a nested Git checkout needs its own installation. Files opened by the agent host directly remain subject to that host's filesystem controls.

Every supported adapter can additionally use opt-in `strict` preflight mode. A 30-minute pending session is bound to the repository, adapter, host conversation, and digests of the manifest, installed contract, repository configuration, and documentation index. Each lifecycle invocation renders and hashes the same bounded bytes. Activation, gating, and evidence commands recheck the snapshot against the session. Invalid knowledge returns a denial in the host's native gate protocol without producing a success context. While pending on valid inputs, the gate permits knowledge reads, supported external research tools, and the exact activation command. The session state lives outside the consumer repository in an owner-only temporary runtime directory and contains hashes and operational metadata, not prompt or documentation content. A changed input or expired session requires reactivation, including sessions recorded before the manifest digest was added.

Activation also records `standard` or `scoped` workflow intent. Scoped work is an advisory fast path, not reduced correctness: completion escalates deterministically when the actual diff is classified as API, authorization, persistence, integration, configuration, or deployment work. In strict sessions, `evidence-run` directly executes an explicit argument vector and stores only its label, arguments, timestamps, exit code, output digest, and content-sensitive diff fingerprint. `evidence-report` requires at least one successful verification matching the final fingerprint, existing source/config/test references, and either changed documentation or a concrete no-impact reason. This receipt is stronger than the path-only documentation-impact fingerprint, but it still proves execution and attribution—not semantic correctness.

This keeps behavior semantics in the agent adapter while deterministic context loading remains reusable and testable. Strict mode is an enforcement boundary for the host tool calls that reach its local hook; it is not proof that the model read or understood the material, and an agent can still produce a pure-text answer or use hosted tools outside a local hook path. Project hook trust and enablement remain under the host, a missing `repo-knowledge` executable causes a visible hook failure, and hosts may fail open. The native rule still directs a manual preflight, `doctor` detects missing registrations, and the first-update receipt makes activation observable. Binary recovery remains permission-gated and is attempted only when a task needs a CLI operation.

The evidence receipt is an agent/user-invoked completion check in this release, not a universal native stop hook. This keeps one deterministic contract across hosts without pretending that every host exposes the same completion-blocking lifecycle. A future stop integration should be added per adapter only when the host can reliably pass the active conversation identity and honor a blocking response; until then, pure-text completion remains outside the runtime enforcement boundary.

Evidence selection is claim-specific as well as precedence-based. Existing prose and agent instruction files route discovery and preserve intent, but they do not establish current technical state. The skill directs agents to manifests and lockfiles for dependency declarations and resolution, effective configuration for runtime selection, tests and implementation for behavior, schemas and migrations for data, and deployment definitions for declared operations. Objective prose mismatches become `verified_stale`; disagreement between authoritative current sources remains a `conflict` requiring the contract's normal handling.

Semantic completion is quality-gated in the skill rather than the Go runtime. Generated guides must connect implementation mechanisms across triggers, orchestration, authorization/validation, state, boundaries, errors, and tests. The skill rejects unsupported speculative filler and requires concise source-derived examples for recurring change patterns. A bundled clear-writing reference adapts selected ASD-STE100 principles for gradual explanation and consistent terminology; routine writing needs no external lookup and does not claim formal compliance. Where a material relationship spans components, steps, states, or data boundaries, a compact source-backed diagram orients the reader before the detailed prose. Unknowns remain explicit gaps, while the implementation-readiness review checks whether a newcomer can locate and execute a representative change without rediscovering basic architecture from source.

For ordinary changes, the skill applies a smaller depth check to affected guides: explain the trigger, changed mechanism, outcome, and material failure or downstream consequence using inspected source and tests. Review affected diagrams and revise them when the changed relationship benefits from a visual explanation. The explanation can be brief for a bounded change, but a feature label or list of touched files does not satisfy reconciliation. This semantic check remains agent-reviewed; the Go runtime validates evidence and impact mechanics, not prose depth.

Full generation maintains a working coverage ledger and trace dossiers for material capabilities. The final semantic pass compares those dossiers with every guide and loops back into source inspection and revision when coverage fails. This remediation loop applies only to mutating generation, rebuild, improvement, completion, or fix requests; review and assessment requests preserve read-only behavior.

## Change-impact assessment

The experimental `change-context` command matches changed paths against declared capability guides, capability evidence, and semantic coverage references. Agents can also select capability IDs directly for proposals. The Go CLI returns routes, candidate evidence, SHA-256 digests for the inspected files, and unmapped paths. The agent follows the routes, reads the source and tests, and reports affected behavior, likely downstream effects, verification work, and open questions.

```sh
repo-knowledge change-context --base <full-base-object-id> --head <full-head-object-id> --json
repo-knowledge change-context --capability <id> --path <repository-relative-path> --json
```

With a Git range, the command reads configuration, coverage, guides and evidence from the head tree. It includes both path names for renames. Explicit paths and capabilities without a range use the working tree and bind file identity to the returned digest. Changed evidence always appears before contextual suggestions. The CLI limits contextual suggestions per route and reports the omitted count. Missing coverage still permits routing from repository metadata. A missing file, unavailable path, stale fingerprint, or unmapped path calls for source inspection. A current fingerprint identifies the file version while the agent verifies the actual claim. The command is read-only and independent of CI coverage enforcement.

## Agent evaluation boundary

`cmd/repo-knowledge-eval` and `internal/evalharness` are developer-only test surfaces with two evaluation families. Conformance cases retain explicit Repository Knowledge prompts and always install the selected adapter; they answer whether the product contract is followed. Outcome benchmarks use neutral prompts and require an explicit `control`, `treatment`, or `candidate` condition. These runs compare an unassisted agent, the released toolkit, and an optional experimental revision. Conformance outcomes are not treated as causal evidence.

For an outcome pair, both targets copy the fixture pinned by case revision and source commit. Control leaves the target as the fixture with no toolkit or experiment paths. Treatment installs only the selected adapter and its required shared assets. The harness writes each condition's baseline to an adjacent sidecar, outside the agent's target, recording condition, agent host version, model version, reasoning configuration, Repository Knowledge revision, and trial number. Missing or invalid conditions fail before target or sidecar creation, and the blind rubric and expected trace are not printed with the neutral task.

After a trial, the runner checks objective facts such as required artifacts, known source-of-truth claims, evidence anchors, attributed examples, valid links, and preservation of source. Those checks are necessary but not sufficient. Deterministic success remains pending until a reviewer explicitly supplies semantic status, score, and identity. Immutable result recording preserves both failed and successful trials plus a patch or output artifact under `evals/results/`; exclusive creation prevents accidental replacement. The runner does not invoke an agent CLI and is not embedded in or shipped as part of the consumer `repo-knowledge` release binary.

## Safe rebuild and enforcement

`rebuild` always writes a structural-inventory proposal with `semantic_documentation_complete: false`. `rebuild --apply` writes only the configured generated appendix and refuses to replace a file without generated markers. It never claims to generate semantic documentation. Human-readable guides remain agent-authored, evidence-backed, and consumer-owned. The skill treats repository shape as multi-label and combines relevant coverage profiles so backend, frontend, mobile, library, CLI, infrastructure, data/ML, monorepo, embedded, documentation/configuration, and unusual repositories receive appropriate depth without a universal empty taxonomy. Consumer-controlled paths and managed manifest paths are constrained to remain within the target repository.

An explicit semantic rescan writes a consumer-owned `.repo-knowledge/semantic-coverage.json` with short capability statuses, guide routes, evidence, and gaps. The optional full `coverage-check` command checks report mechanics and source-file fingerprints, not the meaning of the cited trace. `coverage-stamp` writes fingerprints only when explicitly invoked after source review. Neither command changes scan or preflight state. The report path is excluded from documentation-impact classification: updating it alone cannot satisfy a required guide change.

Routine local reconciliation uses the installed POSIX sh or PowerShell batch SHA-256 helper after source review. With a supporting binary, `coverage-impact --worktree` checks the final local diff before handoff, including non-ignored untracked files. GitHub and GitLab CI run the same diff-scoped citation check against committed base and head trees. Both compare affected citations with current file contents and report uncited added material files for review. The local check fails stale affected citations or removal of the baseline report. In CI, `ci.coverage_enforcement` selects `off` (default), `advisory`, or `changed`. The `changed` mode requires a report and fails stale affected citations. Agents and reviewers decide whether the affected traces and routes explain the current behavior. The separate opt-in full `coverage-check` remains advisory.

- `advisory`: report missing impact decisions without failing.
- `acknowledgment`: fail when a material diff has neither documentation changes nor a matching acknowledgment.
- `enforced`: additionally apply consumer-configured classification-to-document mappings.

Path classification remains a routing heuristic and is not a semantic source of truth.
