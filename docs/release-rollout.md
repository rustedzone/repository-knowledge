# Release and rollout

Use this runbook for the v0.15.1 security patch and subsequent GitHub releases. The release candidate is the reviewed version in VERSION, built from main and held as a GitHub prerelease during the pilot. Teams can continue manual skill use while binary execution paths are on hold.

## Stage and publish the candidate

1. **Release owner.** Verify CI on the reviewed main commit and confirm VERSION and the change notes match the candidate. Confirm that [GitHub release immutability](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/establish-provenance-and-integrity/prevent-release-changes) is enabled and that only authorized maintainers can create release tags. The built-in workflow token has no administrative access to check that setting. The owner can check it in repository settings or with an admin-authorized GitHub CLI:
   ```bash
   gh api repos/rustedzone/repository-knowledge/immutable-releases --jq '.enabled'
   ```
2. Tag the exact approved commit on main. The Release workflow checks the tag and ancestry, tests and builds once, and transfers the artifacts to the publishing job. That job checks the transferred checksums, attests the files, creates a draft marked as a prerelease, and compares the names and SHA-256 digests reported by GitHub with the attested build.
3. After the staging job passes, recheck immutability and publish the same draft as a prerelease. Set `tag` to the tag approved in step 2. Keep it outside stable discovery:
   ```bash
   gh release edit "$tag" --repo rustedzone/repository-knowledge \
     --draft=false --prerelease --latest=false
   ```

If staging fails after the draft is created, keep the draft unpublished. Resolve the mismatch against the original build and rerun the verification before publishing. A published candidate that fails immutable or provenance checks stays out of the pilot. Correct the issue and stage a fresh tag.

## Verify the published bytes

Use a current, authenticated GitHub CLI with `release verify-asset` and `attestation verify`. Set `tag` and `reviewed_commit` to the approved tag and full commit SHA from the release record. Run from the trusted toolkit checkout:

```bash
asset_dir=$(mktemp -d)
gh release download "$tag" --repo rustedzone/repository-knowledge \
  --dir "$asset_dir" \
  --pattern 'repo-knowledge-*' --pattern LICENSE --pattern SHA256SUMS
sh .github/scripts/verify-release-candidate.sh "$tag" "$reviewed_commit" "$asset_dir"
```

The verifier requires a published immutable prerelease and confirms that the stable latest endpoint still points elsewhere. It verifies the signed checksum manifest against both the immutable release and the expected build provenance, then verifies the named digests and build provenance for the five binaries, the GitHub adapter, and the license. The verifier reads the assets without executing them. Record the tag, reviewed commit, digest manifest, verifier output, and staging run together. Use the verified copies for smoke testing. If copies are transferred to another host, compare their digests with the verified manifest before execution.

## Pilot and first upgrade

| Path | Pilot acceptance |
| --- | --- |
| Manual skill | In a representative clone, use the reviewed skill with neither `repo-knowledge` nor `gh__ on `PATH__ and project hooks disabled or unavailable. Complete a documentation task through manual preflight, source verification, and reconciliation. The task should complete without an installation prompt. An explicitly CLI-only task should report the missing command and follow the permission-gated recovery procedure. |
| Binary and hooks | On macOS, Linux, and Windows, run `--version` on the verified platform asset and confirm it matches the tag. Install into a disposable repository, compare `full` and `compact` context, and run `doctor`. For the pilot's strict adapter, start a new session, activate, run a verification, and confirm a change to a preflight input invalidates the session. Record the OS, architecture, artifact digest, and outcome. |
| Existing installation | Replace the old executable with the already verified copy, using approved workstation distribution where available. Start the verified executable from its intended path, then run repository `update` with the candidate tag to refresh the bundled helpers, manifest, and rules. This first upgrade uses the verified copy because older self-updaters and vendored helpers check provenance after their first execution of the download. Preserve consumer documents and local rules, and start a fresh strict session after the update. |
| GitHub Actions | In the pilot repository, change the reusable workflow `uses` pin to the reviewed full commit SHA and `toolkit-version` to its matching tag in one change. Run a normal PR check with the standard read-only permissions and confirm the expected documentation and coverage artifacts. Developers using only the skill need no workstation binary for this check. |
| GitLab | The existing package-registry adapter checks a digest from the same registry. Include GitLab in a rollout only after its exact platform artifact is verified against a separately controlled expected digest or delivered through approved verified distribution. Record that channel's pilot separately. |

The consumer maintainer records the representative repository and results. The release owner checks version mismatches, provenance failures, hook denials, and CI failures during the pilot. A failed acceptance check holds promotion. If the pilot needs to be paused, suspend the affected toolkit hook or CI path within the repository's operating policy and continue with manual skill use. For a replacement, verify and pilot a new patch before expanding adoption.

## Promote the same release

After all in-scope pilot checks pass, re-run the published-byte verification against the saved candidate and confirm the pilot record still matches the tag, commit, and digests. Promote that same tag and asset set:

```bash
gh release edit "$tag" --repo rustedzone/repository-knowledge --prerelease=false --latest
gh api repos/rustedzone/repository-knowledge/releases/latest \
  --jq '{tag: .tag_name, immutable, prerelease, draft}'
```

Confirm that stable latest is the approved immutable tag. Refresh the stable examples and release notes for that tag, then roll out the verified binary and matching CI pins in batches. For managed environments, deliver the same verified bytes through the workstation distribution channel. Monitor the first CI run and native hook startup after each batch before expanding.
