# Installation

## Runtime requirements

- A released `repo-knowledge` executable for the current OS and architecture.
- Git for diff analysis and efficient tracked-file fingerprints.

Consumers do not need Go or Python to run a prebuilt binary. GitHub bootstrap and self-update require an authenticated GitHub CLI (`gh`) that supports `gh attestation verify` with `--source-ref` and `--signer-workflow`. Manual skill workflows can run without either the toolkit binary or `gh`. Building the toolkit from source requires the Go version declared by `go.mod` or newer.

## Release artifacts

Tagged GitHub workflows stage these files for GitHub Releases. The [release and rollout runbook](release-rollout.md) covers immutability, prerelease verification, and promotion. The GitLab pipeline can publish the same set to the Generic Package Registry:

```text
repo-knowledge-linux-amd64
repo-knowledge-linux-arm64
repo-knowledge-darwin-amd64
repo-knowledge-darwin-arm64
repo-knowledge-windows-amd64.exe
repo-knowledge-github-adapter.sh
LICENSE
SHA256SUMS
```

Download the matching executable, license, and checksum file from the pinned release. Verify the signed checksum manifest, match the exact platform filename to its digest, and verify the binary's provenance before executing it or placing it on `PATH`. Retain the license with redistributed binaries.

For example, verify the macOS ARM64 artifact of `v0.15.0` in a clean download directory:

```bash
set -e
repository=rustedzone/repository-knowledge
version=v0.15.0
artifact=repo-knowledge-darwin-arm64
verify_attestation() {
  gh attestation verify "$1" --repo "$repository" \
    --source-ref "refs/tags/$version" \
    --signer-workflow "$repository/.github/workflows/release.yml"
}
verify_attestation SHA256SUMS
expected=$(awk -v name="$artifact" '$2 == name { print tolower($1) }' SHA256SUMS)
test "${#expected}" -eq 64
test "$(shasum -a 256 "$artifact" | awk '{ print $1 }')" = "$expected"
verify_attestation "$artifact"
```

For managed deployment, verify these same inputs in the distribution pipeline before deploying the verified bytes. A deployment that pins a trusted source commit can also pass `--source-digest` to both verification calls.

## Missing-binary recovery

A cloned repository can contain `.repo-knowledge/` and an installed agent skill while the new machine has no `repo-knowledge` command. The skill handles this state only when the current task needs a deterministic CLI operation:

1. It checks whether `repo-knowledge` resolves by command name.
2. It reads the exact source and semantic release ref from `.repo-knowledge/toolkit.json`. Legacy manifests whose source is `release-binary` resolve to the canonical GitHub repository. It never chooses `latest`.
3. It runs the installed bootstrap helper in dry-run mode to resolve the platform artifact and destination without using the network or writing files.
4. It tells the user the source, version, artifact, destination, verification steps, replacement behavior, and any Windows user-PATH change, then asks for permission.
5. Only after approval, it downloads the binary and `SHA256SUMS` over HTTPS. It verifies the manifest attestation, matches the exact filename to its digest, and verifies the binary attestation before executing it. Both attestations must match the source repository, exact tag, and release workflow. Only then does the helper run the version check and install the executable. Missing or failed verification stops the install before the binary starts.
6. It resolves `repo-knowledge` by name and verifies the version again. A newly persisted Windows user PATH may require an open terminal or agent host to restart; the helper has already verified the exact installed artifact before that point.

On macOS and Linux, `skills/repository-knowledge/scripts/install-binary.sh` chooses `~/.local/bin` or `~/bin` only when that directory is already on the current `PATH`. It does not call `sudo` or edit a shell startup file. If neither directory is on `PATH`, the agent must ask whether to use another user-owned PATH directory or let the user configure PATH.

On Windows, `skills/repository-knowledge/scripts/install-binary.ps1` defaults to `%LOCALAPPDATA%\Programs\repo-knowledge\bin`. Because that directory is not normally on PATH initially, the agent's permission request must explicitly include adding it to the current user's PATH; already-open terminals may need to restart.

If the manifest is absent, its ref is invalid, or its source is noncanonical, the skill asks for an exact release from an independently trusted source. Use a trusted copy of the installer. An explicitly selected downstream GitHub distributor must attest its artifacts at the pinned tag using its own `.github/workflows/release.yml`. When installation is unavailable, source inspection and semantic documentation can continue. CLI-dependent operations must report the missing dependency.

## Install into a repository

Codex is the default adapter:

```bash
repo-knowledge install \
  --target /path/to/service-repository \
  --agent codex \
  --source https://github.com/rustedzone/repository-knowledge \
  --ref v0.15.0
```

Select Claude Code, Antigravity IDE, or Cursor with their canonical names:

```bash
repo-knowledge install --target /path/to/service-repository --agent claude-code
repo-knowledge install --target /path/to/service-repository --agent antigravity-ide
repo-knowledge install --target /path/to/service-repository --agent cursor
```

To support several agents in one repository, repeat the option:

```bash
repo-knowledge install \
  --target /path/to/service-repository \
  --agent codex \
  --agent claude-code \
  --agent antigravity-ide \
  --agent cursor
```

To install every supported adapter, use the single preference flag:

```bash
repo-knowledge install \
  --target /path/to/service-repository \
  --all-agents
```

`--all-agents` and `--agent` are mutually exclusive. The all-agents selection is recorded as the canonical adapter list in `.repo-knowledge/toolkit.json`.

The aliases `claude` and `antigravity` are accepted and recorded in `.repo-knowledge/toolkit.json` as `claude-code` and `antigravity-ide`.

Installation also registers a native repository preflight hook for each selected adapter:

| Agent | Shared hook container | Event |
| --- | --- | --- |
| Codex | `.codex/hooks.json` | `SessionStart` (and `PreToolUse` in strict mode) |
| Claude Code | `.claude/settings.json` | `SessionStart` (and `PreToolUse` in strict mode) |
| Antigravity IDE | `.agents/hooks.json` | `PreInvocation` (and `PreToolUse` in strict mode) |
| Cursor | `.cursor/hooks.json` | `sessionStart` (and `preToolUse` in strict mode) |

The installer merges only its exact `repo-knowledge hook-context` entry. Existing setting values and consumer hooks are preserved, and switching adapters removes only the obsolete toolkit entry. Invalid existing JSON stops installation rather than overwriting the file.

The default `full` hook profile maximizes self-contained context. Use `--preflight-context compact` to inject a smaller routing payload and bounded documentation index; the agent must still read the selected contract and routes from disk. Updates retain the selected profile. Compare actual payload sizes and generation time without exposing content:

```bash
repo-knowledge hook-context --target . --agent codex --metrics
```

Native preflight expects regular files inside the installed repository root and allows up to 1 MiB per input. Relative symlinks within that root are supported. If the hook reports an invalid manifest or knowledge file, correct the path or replace the input with a regular in-root file. A nested Git checkout requires its own installation. After upgrading, start a new session and reactivate strict preflight so it can record the manifest digest.

Every adapter uses observational preflight by default. Enable tool-level repository preflight enforcement explicitly for each selected agent:

```bash
repo-knowledge install \
  --target /path/to/service-repository \
  --agent codex \
  --agent claude-code \
  --agent antigravity-ide \
  --agent cursor \
  --agent-preflight codex=strict \
  --agent-preflight claude-code=strict \
  --agent-preflight antigravity-ide=strict \
  --agent-preflight cursor=strict
```

Strict mode adds each host's managed tool gate alongside its lifecycle hook. The first hook invocation injects an opaque activation token. Before activation, the gate permits only Repository Knowledge and routed-documentation reads, supported external research tools, and the exact activation command; it denies repository discovery, commands, writes, and subagents. The agent activates after selecting documentation routes, for example:

```bash
repo-knowledge preflight-activate \
  --token <injected-token> \
  --route docs/index.md \
  --route docs/architecture.md \
  --workflow standard
```

`standard` is the default. Use `--workflow scoped` only for a bounded low-risk fix with known validation. A scoped completion report automatically rejects an actual diff classified as API, authorization, persistence, integration, configuration, or deployment work; reactivate the same token with `--workflow standard` when that happens.

For a strict session, bind validation and completion claims to the current content rather than a changed-path estimate:

```bash
repo-knowledge evidence-run --token <injected-token> --label unit-tests -- go test ./...
repo-knowledge evidence-report --token <injected-token> \
  --evidence internal/example.go#Symbol \
  --documentation-impact not-required \
  --reason "Internal refactor; documented behavior is unchanged."
```

`evidence-run` executes the argument vector after `--` directly and hashes its combined output without persisting that output in session state. Any later content change changes the worktree fingerprint and makes the verification stale. Use `--documentation-impact required --documentation-file docs/example.md` when the current diff includes reconciled documentation.

`update` keeps existing per-agent modes when the flag is omitted. Use `--agent-preflight cursor=observe`, for example, to remove only that toolkit-managed gate and return that adapter to injection-only behavior. `--antigravity-preflight` remains a compatibility alias for Antigravity only.

The hook command requires `repo-knowledge` to resolve on the host process's `PATH`. Review and trust the new project hook when the agent asks; do not bypass the host's trust boundary. Start a new session after installation. Cursor normally reloads a saved hook file, but restarting the host is the reliable fallback. If a hook cannot run, the native project rule still requires a manual preflight and the agent should not silently install a missing binary. Permission-gated binary recovery applies only when the current task actually needs a CLI operation.

Then:

```bash
repo-knowledge doctor --target /path/to/service-repository
repo-knowledge scan --target /path/to/service-repository
repo-knowledge rebuild --target /path/to/service-repository
```

`doctor` checks the rule, skill, managed-file digests, lifecycle hook, and strict gate registration for every selected adapter. `repo-knowledge doctor --live-hooks` additionally performs an in-process pending → activation → active gate self-test for every strict adapter; it verifies toolkit behavior but cannot prove that an external host trusted or invoked its configured hook. In a new repository task, the agent's first progress update should include `Repository knowledge preflight: loaded` and the selected documentation routes. That receipt is the user-visible confirmation that activation happened; native hooks remain a guardrail rather than proof of model understanding.

`scan` and `rebuild` produce structural discovery artifacts, not human-readable repository documentation. To generate documentation, ask the installed agent to classify every repository shape, inspect evidence across all material surfaces, write detailed profile-specific guides, populate `docs/index.md`, and record verified capability routes. For example:

```text
Use repository-knowledge to generate comprehensive, human-readable documentation for this entire repository. Cover every applicable repository profile and material domain, feature, interface, data model, integration, and operational surface. Do not stop after scan, rebuild, or a shallow overview.
```

After a material change, use the [agent prompt for deciding rescan scope](../skills/repository-knowledge/references/semantic-coverage.md#copy-paste-prompts-for-an-installed-agent). The same reference has a prompt for explicitly requesting a full semantic baseline. A bounded change needs only affected guide and coverage updates; an absent coverage report during routine work does not itself require a full rescan.

Review `.repo-knowledge/rebuild-proposal.md`. If the optional structural appendix is useful, apply it with:

```bash
repo-knowledge rebuild --target /path/to/service-repository --apply
```

Edit `.repo-knowledge/repository.json` to declare verified capabilities and route them to existing documentation. Replace the placeholder section in `docs/index.md` with capability-driven routes.

## Existing documentation

Installation preserves all existing docs and consumer-owned agent instructions. If `docs/index.md` already exists, it is untouched. If it does not exist, the toolkit adds a routing index alongside existing files. The Codex adapter replaces only its marked block in `AGENTS.md`; unrelated content remains intact. Claude Code, Antigravity IDE, and Cursor use dedicated toolkit-managed rule files, leaving other files in `.claude/rules/`, `.agents/rules/`, and `.cursor/rules/` untouched. Native hook JSON files are shared containers; only the toolkit's nested registration is managed. Existing documentation does not need to be relocated into a prescribed taxonomy.

## Updating

On macOS and Linux, a binary that includes `self-update` can replace itself from an exact release tag:

```bash
repo-knowledge self-update --ref vX.Y.Z --dry-run
repo-knowledge self-update --ref vX.Y.Z --yes
repo-knowledge --version
```

To use GitHub's latest published full release, explicitly select `--latest` instead of `--ref`:

```bash
repo-knowledge self-update --latest --dry-run
repo-knowledge self-update --latest --yes
```

`--latest` requests release metadata from the canonical GitHub repository, checks that the returned tag is a stable semantic release, and passes that exact tag to the same verified installer. GitHub excludes drafts and prereleases from this endpoint. If the release matches the running version, the command reports that it is current; if GitHub's latest release is older, the command refuses to downgrade. The `--latest` dry run makes a metadata request but does not download a binary or write files. The pinned `--ref` dry run makes no network request or write.

The dry run shows the release, platform artifact, and destination when replacement is needed. The command requires the running `repo-knowledge` executable to be the same regular file resolved on `PATH`. It uses the embedded installer to authenticate `SHA256SUMS` and the binary before the version check. If verification fails, the existing executable stays in place. The installer stages a verified replacement beside the destination and replaces it atomically. Repository assets and CI pins are updated separately.

For the first upgrade from a release that checked provenance after executing the download, verify the replacement with the release-artifact procedure above or obtain the verified binary through managed distribution. The installed binary carries its original updater, so specifying a newer tag alone still runs the earlier install procedure.

Use the [first-upgrade steps](release-rollout.md#pilot-and-first-upgrade) for the security patch. The rollout uses an approved tag and coordinates the binary replacement, managed-file refresh, and CI pins.

On Windows, use the verified `install-binary.ps1` helper described above after the running executable has exited. The CLI currently rejects `self-update` on Windows because the running executable cannot be reliably replaced in place.

If the installed binary predates `self-update`, download and verify the new release binary as described under [Release artifacts](#release-artifacts). With the verified binary and `approved_tag` set to the approved release, refresh each target repository separately:

```bash
repo-knowledge update \
  --target /path/to/service-repository \
  --source https://github.com/rustedzone/repository-knowledge \
  --ref "$approved_tag"
```

When `--agent` and `--all-agents` are omitted, `update` keeps the adapter selection recorded by the existing installation. Supply one or more `--agent` options to select a subset, or `--all-agents` to switch the installation to every currently supported adapter. Unmodified obsolete toolkit-managed adapter files are removed, modified obsolete files are preserved and reported, and consumer-owned instructions remain untouched.

The new binary contains its own templates, policy, schemas, and skills, so no central source checkout is required. Run `doctor`, `scan`, and `audit` after updating. Change any GitHub reusable-workflow tag, `toolkit-version`, GitLab include ref, and GitLab package version in the same merge request.

Installation also adds `.repo-knowledge/tools/coverage-hashes.sh` and `.repo-knowledge/tools/coverage-hashes.ps1`. During ordinary code changes an agent can inspect affected files, run the appropriate helper with explicit repository-relative paths, and edit affected coverage rows without a local `repo-knowledge` binary. Existing observational hooks may attempt `hook-context` when the binary is missing; the installed rule and skill still provide manual routing. Strict preflight and CLI operations still need the binary on that host.

## GitHub Actions CI

Copy [the consumer example](../examples/github/repository-knowledge.yml) to `.github/workflows/repository-knowledge.yml` in the consuming repository:

```yaml
name: Repository knowledge

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read
  attestations: read

jobs:
  documentation-impact:
    uses: rustedzone/repository-knowledge/.github/workflows/documentation-check.yml@v0.15.0
    with:
      toolkit-version: v0.15.0
      enforcement: advisory
      # semantic-coverage: true  # optional advisory JSON artifact
```

Update `uses` and `toolkit-version` together. The workflow ref selects the CI orchestration; `toolkit-version` selects the checksummed and attested binary plus `repo-knowledge-github-adapter.sh` from GitHub Releases. The example uses the convenient release tag. Organizations requiring immutable workflow references should replace `@v0.15.0` with the full commit SHA for that release while retaining `toolkit-version: v0.15.0`.

The reusable workflow:

- checks out the caller with `fetch-depth: 0` and without persisted credentials;
- uses the pull-request base/head SHAs or push before/current SHAs, with empty-tree handling for an initial push;
- supports Linux `amd64` and `arm64` runners internally;
- verifies the release attestations for `SHA256SUMS`, the binary, and the adapter against the expected repository, tag, and workflow. It matches both filenames to their signed digests and checks the binary version only after verification;
- pins its GitHub-owned checkout and artifact-upload dependencies to full commit SHAs;
- uploads `repository-knowledge-impact.json` for 14 days, including when acknowledgment or enforced validation blocks the job; and
- uploads a separate `repository-knowledge-coverage-impact.json` from the same base/head range; and
- never commits, opens a pull request, or writes documentation.

The caller grants only `contents: read` and `attestations: read`. Reusable workflows cannot elevate permissions granted by their caller, so both are declared explicitly. No secrets are required. Use the ordinary `pull_request` event; do not change the example to `pull_request_target`, which has a more privileged security model and is unnecessary for this read-only validator.

For unusual events, optional `base-sha` and `head-sha` inputs accept explicit 40- or 64-character Git object IDs. Those objects must already exist in the full checkout: the workflow deliberately does not persist credentials or fetch arbitrary caller-supplied objects. `retention-days` changes report retention. Start with `advisory`, then move to `acknowledgment` or `enforced` using the same rollout criteria as GitLab.

Set `semantic-coverage: true` to publish a separate advisory `repository-knowledge-coverage` artifact. This opt-in check does not change documentation-impact enforcement or fail the job. A missing coverage report is recorded as `not_assessed`.

Set `ci.coverage_enforcement` in the consuming repository's `.repo-knowledge/repository.json` to `off` (default), `advisory`, or `changed`. The CI binary reads this committed setting. `advisory` reports affected stale citations without blocking; `changed` blocks affected stale citations and requires a report. The `semantic-coverage` workflow input controls the separate full-report advisory check and does not override this setting. Roll out `changed` only after a reviewed coverage baseline exists. Keep the workflow ref and binary version together when enabling it.

## GitLab CI

Add this to the consuming `.gitlab-ci.yml`:

```yaml
include:
  - project: engineering/repository-knowledge
    ref: v0.15.0
    file: /adapters/gitlab/documentation-check.yml

variables:
  REPO_KNOWLEDGE_TOOLKIT_PROJECT_ID: "12345"
  REPO_KNOWLEDGE_TOOLKIT_VERSION: v0.15.0
  REPO_KNOWLEDGE_ENFORCEMENT: advisory
  # REPO_KNOWLEDGE_SEMANTIC_COVERAGE: "true"  # optional advisory artifact
```

`REPO_KNOWLEDGE_TOOLKIT_PROJECT_ID` is the numeric GitLab project ID of the central toolkit. The consuming project must be allowed to download its Generic Package Registry artifacts with `CI_JOB_TOKEN`; configure the toolkit project's job-token allowlist when cross-project access is restricted.

The job detects Linux `amd64` or `arm64`, downloads the pinned binary and `SHA256SUMS`, verifies the artifact, analyzes the merge-request or push diff, uploads a JSON report, and never commits changes. It uses full Git history for reliable diff-base access. Repositories with custom stages that omit `test` must override the included job's stage.

Set `REPO_KNOWLEDGE_SEMANTIC_COVERAGE: "true"` to include `repository-knowledge-coverage.json` as a separate advisory artifact. It does not affect the job exit status.

The job also publishes `repository-knowledge-coverage-impact.json`. It reads `ci.coverage_enforcement` from the committed repository configuration and blocks only for `changed` findings that require reconciliation; the GitLab variable above still controls the separate full-report advisory check.
