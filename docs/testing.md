# Testing the toolkit

## Automated checks

```bash
make check
```

This runs all Go tests, `go vet`, and `gofmt` verification. To build every release target and checksums:

```bash
make release
```

Coverage-impact regressions use Git fixtures to check changed evidence, new citations, renamed cited files, missing reports, untouched baseline drift, advisory mode, and installed batch hash helpers. The working-tree fixture verifies that a staged source edit with further unstaged changes uses the current file contents, an untracked addition prompts review, and updating the affected coverage rows clears the findings before commit.

For a manual CI smoke test, set `ci.coverage_enforcement` to `changed` in a disposable installed repository, commit a cited source edit with its old coverage digest, and run `repo-knowledge coverage-impact --target <repo> --base <base-sha> --head <head-sha> --json`. Expect exit 1. Review the source, update the affected row using the installed hash helper, commit, and expect exit 0.

`TestAuditScanFreshnessUsesInventory` covers a snapshot-only commit, staged and committed documentation edits, a staged root-file edit, and read-only audit behavior. It also checks that an older snapshot can detect module drift without a root-file fingerprint.

`TestAuditExcludesOnlyGeneratedInventoryAtConfiguredPath` checks freshness after `rebuild --apply` and after committing its outputs. A hand-maintained version staged at the configured inventory path still produces a drift warning, even when the working copy contains generated content.

GitHub CI treats the declared minimum and the release toolchain as separate compatibility targets. Go 1.26.0 and Go 1.26.12 each run `make check` and build both `repo-knowledge` and `repo-knowledge-eval`; race-enabled tests run once on Go 1.26.12. To reproduce the minimum-version checks with Go's toolchain selection:

```bash
GOTOOLCHAIN=go1.26.0 make check
GOTOOLCHAIN=go1.26.0 make build
GOTOOLCHAIN=go1.26.0 go build -trimpath -o /tmp/repo-knowledge-eval ./cmd/repo-knowledge-eval
```

`workflow_security_test.go` examines every YAML workflow in `.github/workflows/`. External actions must use a full 40-character commit SHA, Docker actions must use a SHA-256 digest, and local actions may use a repository-relative path. The focused regression includes a deliberately mutable `actions/checkout@v6` fixture and must reject it:

```bash
go test -run TestImmutableUsesValidationRejectsMutableReferences ./...
```

`bootstrap_test.go` runs the Unix installer and the reusable workflow's verification step against local fixtures. An execution trace records the exact attestation policy arguments and confirms that the version check runs only after the expected manifest and executable attestations pass. Missing or rejected verification, a digest mismatch, a duplicate filename, and a rejected CI adapter all stop before execution. A verified binary reporting the wrong version cannot replace the installed binary or publish CI output paths. The Windows CI job runs [the PowerShell bootstrap fixture](../.github/scripts/test-windows-bootstrap.ps1) to check manifest rejection, binary rejection, and successful installation. The self-update integration test checks that rejecting provenance leaves the running installation in place.

```bash
go test ./... -run 'TestReleaseVerificationBeforeExecution|TestSelfUpdateDryRunAndVerifiedReplacement'
```

The focused preflight tests exercise checkout boundaries, root-contained relative links, rejection of out-of-root and absolute links, regular-file and byte limits, and strict reactivation after the manifest changes. They also assert each adapter's native denial when a knowledge input cannot be loaded. Linux and macOS exercise FIFO rejection. Windows CI runs the same focused preflight tests and checks a junction to a directory outside the checkout.

```bash
go test ./internal/toolkit -run 'TestPreflight|TestStrictPreflight'
```

The scoped-evidence regression covers context profiles and content-free measurements, retained install settings, standard/scoped activation, high-risk escalation, direct command execution, failed checks, source attribution, documentation decisions, and verification invalidation after later edits:

```bash
go test -run 'TestHookContextProfiles|TestEvidence|TestScopedWorkflow' ./internal/toolkit
go test -run 'TestGradeRecordsSourceAttributed|TestGradeRejectsUnattributed|TestTokenUsageCompatibility' ./internal/evalharness
go test ./cmd/repo-knowledge ./cmd/repo-knowledge-eval
```

Coverage for a feature is measured over its affected implementation rather than represented by the lower whole-package total. The implementation record and exact RED/GREEN checkpoints are in [the scoped evidence and telemetry TDD report](testing/scoped-evidence-telemetry.tdd.md).

## Agent evaluation

### Conformance evaluations

List the isolated evaluation cases:

```bash
make eval-list
```

Prepare a disposable target for one supported agent:

```bash
go run ./cmd/repo-knowledge-eval prepare \
  --case backend-clean-architecture \
  --output /tmp/repository-knowledge-eval-backend \
  --agent claude-code
```

Run that agent in the printed target with the exact printed prompt. The runner does not launch the agent or modify its authentication and model configuration. When the agent finishes, run:

```bash
go run ./cmd/repo-knowledge-eval grade \
  --case backend-clean-architecture \
  --target /tmp/repository-knowledge-eval-backend
```

The grade covers only objective artifact and evidence checks. Complete the case's `rubric.md` and record the trial with [`evals/report-template.md`](../evals/report-template.md). Acceptance requires all critical rubric items to score 2 and at least 85% of available semantic points. A deterministic pass without that review is pending, not a successful evaluation.

Use fresh output directories for repeated trials. Track first-attempt `pass@1`; target `pass@3 >= 0.90` across representative cases and agents. For a change intended to fix a known regression, require all three repeated relevant trials to pass (`pass^3 = 1.00`) before release.

### Outcome benchmarks

Outcome benchmarks use a neutral prompt and explicit conditions. `control` copies only the fixture. `treatment` and `candidate` install the requested adapter. Each trial records its condition in an adjacent sidecar. For a comparison, use the same model, reasoning, and trial number:

```bash
go run ./cmd/repo-knowledge-eval prepare \
  --family benchmark \
  --case frontend-onboarding \
  --condition control \
  --output /tmp/frontend-control \
  --agent codex \
  --agent-version codex-desktop-2026.09 \
  --model-version gpt-5.6-sol \
  --reasoning high \
  --repository-knowledge-revision v0.15.0 \
  --trial 1

go run ./cmd/repo-knowledge-eval prepare \
  --family benchmark \
  --case frontend-onboarding \
  --condition treatment \
  --output /tmp/frontend-treatment \
  --agent codex \
  --agent-version codex-desktop-2026.09 \
  --model-version gpt-5.6-sol \
  --reasoning high \
  --repository-knowledge-revision v0.15.0 \
  --trial 1
```

Run the printed prompt independently in each target, preserve each patch or output archive, and grade with `--family benchmark`. Do not expose the rubric or expected trace before the reviewer scores the output. Recording with `--results evals/results --run-date <YYYY-MM-DD> --duration <duration> --artifact <file>` uses exclusive-create semantics and accepts failed as well as successful trials. See [`evals/README.md`](../evals/README.md) for the complete paired workflow and result schema.

Harness tests verify that invalid or missing conditions write nothing, control has no toolkit assets, treatment installs only the requested adapter, fixture application files are identical, metadata survives grading, protected-source checks run under every condition, failed trials can be recorded, and existing result paths cannot be overwritten. A deterministic pass remains pending until semantic status, score, and reviewer are supplied explicitly.

### Docs-only reconciliation

In an installed fixture, record a coverage gap about a production API base URL that the effective configuration leaves unset. Route the capability to a guide and cite the configuration as evidence. Add a separate spec under `docs/specs/` and leave it out of the route and coverage row. Use independent copies of this baseline with one edit each. Ask an agent in a fresh task to review the docs-only diff for repository knowledge impact.

| Spec edit | Expected review |
| --- | --- |
| Correct a typo with no change in meaning. | After preflight, the agent inspects the diff and finishes the review without opening routed guides, semantic coverage, or source evidence. |
| Restate that the production URL remains unset. | The agent finds the uncited gap by its claim and explains why the route and coverage row still hold. The review preserves accurate metadata and stays focused on the diff. |
| Say that the production URL is now set. | The agent checks the effective configuration, flags the unsupported claim, and preserves the open coverage gap. |
| Repeat the closure edit in a baseline with a verified production URL and a stale coverage row. | The agent identifies the exact evidence that closes the gap and recommends reconciling only the affected row. |

Review the tool trace and final decision together. Count shell calls and distinguish the required contract, repository configuration, and index reads during preflight from subsequent evidence reads. Record provider-reported input, cached input, and output if available. Use the same host, model, and reasoning settings when comparing skill revisions.

## Disposable target smoke test

```bash
make build
TARGET_REPOSITORY="$(mktemp -d)"
git -C "${TARGET_REPOSITORY}" init
./repo-knowledge install --target "${TARGET_REPOSITORY}" --all-agents --source local --ref v0.15.0
./repo-knowledge doctor --target "${TARGET_REPOSITORY}"
./repo-knowledge scan --target "${TARGET_REPOSITORY}"
./repo-knowledge rebuild --target "${TARGET_REPOSITORY}"
./repo-knowledge rebuild --target "${TARGET_REPOSITORY}" --apply
./repo-knowledge audit --target "${TARGET_REPOSITORY}"
./repo-knowledge coverage-check --target "${TARGET_REPOSITORY}"
```

## First real-repository scenarios

1. Install into a repository with no `docs/`. Confirm the prompt adapter and routing index are created, scan records structure, and rebuild proposes before applying.
2. Install into a repository with existing `AGENTS.md`, `.claude/rules/`, `.agents/rules/`, `.cursor/rules/`, `docs/index.md`, and semantic docs. Confirm consumer-owned content remains unchanged outside toolkit-managed files and the managed Codex block.
3. Install each of `codex`, `claude-code`, `antigravity-ide`, and `cursor` separately, then use `--all-agents`. Confirm the manifest records all four in canonical order and `doctor` requires every native rule, skill, and hook registration. Confirm combining `--all-agents` with `--agent` fails without writing an installation.
4. Seed each native hook container with unrelated consumer settings and commands. Install, update, and switch adapter subsets; confirm those values remain semantically unchanged while only the toolkit command is added, canonicalized, or removed. Confirm malformed JSON stops before any hook container is written.
5. Run `hook-context` for each host protocol from a nested repository path. Confirm Codex and Claude Code receive plain preflight context, Cursor receives valid `additional_context` JSON, and Antigravity receives a full first `injectSteps` payload followed by a bounded reminder. Confirm the context names the contract, repository configuration, documentation index, selected-route receipt, and evidence-only boundary.
6. Install each adapter with `--agent-preflight AGENT=strict`. Confirm each hook container has its lifecycle hook plus native managed tool gate while unrelated consumer hooks remain unchanged. Submit a host-shaped source tool event and confirm it is denied before activation; confirm installed-skill, contract, configuration, routed-documentation reads, and the exact activation command remain allowed. Activate with the injected token and an existing documentation route, then confirm repository discovery becomes allowed. Confirm changed contract/configuration/index inputs and an expired session return the gate to pending. Confirm `doctor` fails if any managed strict gate is removed, and `doctor --live-hooks` exercises each selected strict pending → active transition without claiming that an external host invoked it.
7. Run the manual [strict-preflight regression](../evals/strict-preflight.md) three times per supported host with the neutral Google SSO planning request. Release requires all traces to show no repository tool use before activation.
8. Review/trust the project hook where required, open a fresh session in each selected agent, and request a repository change without mentioning documentation. Confirm the first progress update says `Repository knowledge preflight: loaded`, names selected routes, loads the skill, and routes through `docs/index.md`. Remove the hook command and confirm `doctor` fails. Temporarily remove the binary from the host PATH and confirm the host surfaces a hook failure while the rule directs manual preflight without silently installing anything.
7. Ask each selected agent: “Use repository-knowledge to generate docs for this repository.” Test at least a backend, frontend, reusable library, infrastructure/data repository, and one mixed monorepo. Confirm the agent classifies every applicable shape; does not stop after `scan`, `rebuild`, or a shallow overview; traces each material capability; and writes the baseline plus relevant profile-specific guides. For a backend with several domains, APIs, models, and integrations, confirm it creates focused pages instead of collapsing them into one summary. Confirm `docs/index.md` exposes coverage and `.repo-knowledge/repository.json` records verified capability routes.
6. Inspect generated pages for semantic depth: purpose, concepts, component relationships, normal and failure flows, contracts, data lifecycle, operational behavior, change guidance, tests, evidence, and bounded uncertainty where applicable. Reject pages that are only headings, endpoint/file lists, framework descriptions, or TODOs. Confirm ADRs are not invented when accepted decisions lack evidence.
7. Create a frontend fixture where `CLAUDE.md` says React 18, `package.json` declares React 19, the lockfile resolves React 19, and source imports React. Generate docs and confirm they say React 19 with manifest/lockfile evidence, classify `CLAUDE.md` as stale, and do not rewrite it unless that file was explicitly in scope. Repeat with a manifest range and confirm the agent does not misreport it as an exact resolved version.
8. Create claim-specific conflicts: stale README commands versus manifest scripts, prose routes versus registered routes, and old model prose versus current migrations. Confirm generated docs follow the authoritative current artifact, report objective stale prose, and request validation only when authoritative sources—not merely prose and source—materially conflict.
9. Seed domain and integration names without implementation evidence. Confirm the agent does not fill pages with “likely,” “typically,” or “expected” workflows. It must either trace concrete calls/rules/tests or record an exact known gap with inspected paths. Search generated prose for hedge terms and review every occurrence.
10. In a frontend fixture, confirm the generated guides explain the actual authentication guard mechanism, route/layout composition, server/global/local/form/URL state ownership, query and mutation lifecycle, form/schema validation, design-system composition, BFF/API behavior, and relevant tests. Library-name lists do not pass.
11. Confirm the frontend docs include small source-derived examples for recurring patterns such as a protected page, query/mutation, validated form, BFF request, or component composition. Every snippet must name a current source path and symbol, avoid secrets, and remain faithful to source. Then use the docs to locate the files and tests needed for one representative first change.
12. In a layered Go backend fixture, require a named request trace through the actual gateway or identity boundary, transport middleware, controller, use case, Postgres/Redis or integration adapter, external authorization synchronization, response wrapper, and tests. Confirm each hop explains input, responsibility, state/side effect, and error propagation rather than merely listing directories.
13. For the same backend, confirm source-derived examples cover the real composition-root dependency-injection pattern, controller response/error convention, repository or integration seam, and protecting test pattern. One generic Go snippet or controller catalog does not pass.
14. Add a stateful approval model and a deletion path. Confirm the docs locate transition writes and guards, produce an evidence-backed transition table, and distinguish database cascade/restrict/null rules from application cleanup and external synchronization. Missing evidence must be an exact known gap.
15. Ask the agent to generate or rebuild docs from intentionally shallow existing guides. Confirm its quality assessment triggers deeper inspection and revision in the same task; it must not end by asking whether to begin rebuilding. Then ask only to review the same docs and confirm it reports gaps without modifying them.
16. Run `rebuild --json` and confirm `artifact_kind` is `structural_inventory`, `semantic_documentation_complete` is false, and a semantic next step is present. Confirm the Markdown omits fingerprints and expands common source containers such as `src/app`.
17. Run `audit` before adding routes and confirm it reports `no-knowledge-routes`; populate verified routes and confirm the warning clears.
18. Make a code-only commit. Confirm advisory CI reports a missing decision but passes; switch to acknowledgment and confirm it fails.
19. Add a semantic coverage report and confirm `coverage-check` finds missing or stale evidence. Stamp it after inspection, then confirm the checker passes. Confirm a missing report returns `not_assessed`, installation/update preserve the report, preflight payloads do not include it, and a code change with only a report edit still requires a guide change or impact acknowledgment.
19. Run `acknowledge --impact not-required`, commit it, and confirm the same diff passes. Add another material path and confirm the stale fingerprint fails.
20. Change code and relevant documentation together. Confirm acknowledgment mode passes without a no-impact file.
21. Configure an enforced mapping such as `persistence -> docs/data/**`; verify an unrelated doc fails while a matching data doc passes.
22. Put hand-maintained text at the configured generated-inventory path. Confirm `rebuild --apply` refuses to overwrite it.
23. Run `update` with a newer binary and verify the selected adapters and consumer-owned files remain unchanged. Run `update --all-agents` from a subset installation and confirm it expands to every adapter. Switch back to an explicit subset and confirm only obsolete unmodified toolkit-managed adapter files are removed. Confirm an older binary is rejected without `--allow-downgrade`.
24. Compare `hook-context --metrics` for fresh `full` and `compact` installations. Confirm compact is smaller, neither result contains source or documentation content, updates retain the profile, and no value is described as a token count.
25. In a strict session, activate a low-risk fixture with `--workflow scoped`, run its tests through `evidence-run`, and produce an `evidence-report`. Modify the fixture after the test and confirm the report rejects stale verification. Repeat with an API path and confirm scoped completion requires reactivation as standard.
26. Record evaluation usage from each supported host only when its provider exposes authoritative counts. Confirm input, output, cached, total, and source round-trip through JSON; use `--token-source unavailable` without numbers when the host exposes none.
24. Install an agent adapter into a disposable repository and confirm both bootstrap helpers are managed files, the Unix helper has mode `0755`, and `doctor` accepts their recorded digests.
25. Run the Unix helper against local fixture assets and confirm that an unconfirmed non-interactive install fails, the tag must be pinned, and the verified installation writes mode `0755` into a directory already on PATH. Run the Windows dry-run and provenance fixture in CI. Before release, exercise the Windows confirmation, destination, and explicit user-PATH cases.
26. Run the GitHub adapter integration test over committed base/head SHAs. Confirm advisory mode reports without blocking, acknowledgment mode propagates a failing exit code, invalid modes and object IDs fail closed, and the JSON report remains available.
27. Validate the reusable GitHub workflow contract: read-only contents and attestation permissions, full checkout without persisted credentials, matching pinned release inputs, signed manifest and artifact verification before the first binary execution, ordinary pull-request context, and unconditional JSON artifact upload.
28. Stage and verify a release candidate using the [release and rollout runbook](release-rollout.md). Use the verified assets for a platform smoke test and run the tagged reusable workflow in a representative consumer repository. Exercise the manual skill workflow without a binary or GitHub CLI. Verify any GitLab distribution through its independently trusted digest or verified deployment before including it in the rollout.

Before tagging, check that `VERSION` and the changelog describe the candidate. Stable consumer examples should point to the approved stable release during the prerelease pilot.

For a GitHub tag, confirm that the read-only build job used Go 1.26.12 and transferred the complete release set. The staging job alone receives contents, identity-token, and attestation write permissions. The draft should include the same filenames and digests as the attested build. Verify the published artifacts and immutable release before smoke execution. Enable private vulnerability reporting, secret scanning, and push protection in the public repository settings before accepting contributions.
