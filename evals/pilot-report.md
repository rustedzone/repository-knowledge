# Change-context pilot report

Recorded December 9, 2026. [Pilot summary](pilot-summary.md)

## Question and design

The pilot asked whether Repository Knowledge helps an agent produce a better evidence-backed assessment of an existing system, and whether `change-context` improves that workflow over the released toolkit.

Both tasks used the same pinned private Go repository. The replay task followed a checkpoint reset through log ingestion, deduplication, persistence, and regression tests. The quota task traced provider signals through event storage, quota policy, and dashboard reporting. The tasks described proposed changes in prose. Neither supplied a Git diff.

Each trial started a fresh Codex CLI 0.173.0-alpha.4.1 session with `gpt-5.6-sol` at medium reasoning effort. The bare, released, and candidate arms used identical application source, guides, and task prompts. The bare arm omitted the managed toolkit files and activation rules. The released arm installed v0.14.2 with the pinned consumer metadata and semantic coverage. The candidate arm used the experimental build with the same consumer-owned data. The order rotated between sessions in the rescan series.

The measured tasks used read-only source inspection. The final case revision asked for up to eight focused commands and a concise answer with source and test citations. The harness checked that an assessment was produced and protected files were preserved. A completed comparison required an exit-zero session, a provider usage event, passing deterministic checks, and compliance with the source-only protocol.

### Measurement and review

- **Elapsed time** covers the Codex CLI invocation, including startup, tool calls, and answer generation. Review takes place after the timed run.
- **Raw tokens** are provider-reported input plus output. Cached reads are already counted in input, and reasoning tokens are already counted in Codex output. The pilot used CLI usage events to keep the token calculation consistent across arms.
- **Advisory quality** uses five rubric items, each worth zero to two points. A pass requires at least 8/10 and zero critical omissions or unsupported claims. The reviewer model saw anonymized answers and the relevant rubric. The maintainer review was waived for this pilot.
- **Candidate activation** requires a successful command that returns routes from the experimental binary. A help invocation alone does not qualify.

## Trial accounting

| Run group | Attempts | Included in comparisons |
| --- | ---: | --- |
| Initial source-only revision | 12 | Nine attempts hit the provider quota. The three completions formed no matched pair. |
| Final case revision, default shell resolution | 12 | Four bare-versus-released pairs completed. All four candidate answers are excluded from candidate comparisons because the experimental command did not run. |
| Final case revision, pinned shell resolution | 6 | Two complete three-arm comparisons. The experimental command returned routes on both candidate runs. |

Earlier exploratory runs are outside these counts. Two ran a watcher test that discovered host log roots. Those runs and their temporary answer copies were discarded. Later prompts confined the work to repository source inspection.

Inspection of a candidate trace showed that the default login shell could resolve the installed release binary. For the controlled comparison, all arms used non-login shells with their executable paths pinned. The trials below retain that distinction.

## Released toolkit versus bare agent

| Task | Trial | Shell resolution | Bare seconds | Released seconds | Bare raw tokens | Released raw tokens | Bare → released score |
| --- | ---: | --- | ---: | ---: | ---: | ---: | --- |
| Replay | 4 | Default | 74.5 | 85.5 | 338,004 | 323,567 | 8 → 6 |
| Replay | 5 | Default | 79.6 | 79.9 | 394,714 | 334,685 | 7 → 8 |
| Replay | 6 | Default | 75.1 | 81.0 | 378,184 | 346,826 | 7 → 8 |
| Quota | 4 | Default | 78.4 | 69.3 | 334,644 | 380,272 | — |
| Replay | 7 | Pinned | 88.1 | 75.6 | 405,914 | 334,207 | 8 → 9 |
| Quota | 7 | Pinned | 81.9 | 77.0 | 418,104 | 330,982 | 8 → 10 |

The default-shell replay series produced a median paired difference of **31,358 fewer raw tokens** and **5.9 seconds longer** with the released toolkit. The released answers passed advisory review in two of the three pairs, versus one of three for the bare arm. In the pinned-shell group, the released toolkit finished faster and used fewer raw tokens on both tasks. Token use for quota classification varied between the default-shell and pinned-shell trials. Compare timings within each shell configuration.

## Experimental candidate versus released toolkit

| Task | Released seconds | Candidate seconds | Released raw tokens | Candidate raw tokens | Released → candidate score | Candidate evidence entries |
| --- | ---: | ---: | ---: | ---: | --- | ---: |
| Replay | 75.6 | 83.5 | 334,207 | 356,265 | 9 → 9 | 16 |
| Quota | 77.0 | 84.3 | 330,982 | 326,690 | 10 → 9 | 48 |

The candidate added **7.8 seconds and 22,058 raw tokens** on replay. On quota it added **7.2 seconds** and used **4,292 fewer raw tokens**. All six pinned-shell answers passed the advisory threshold, with zero critical issues flagged by the reviewer model.

Each released and candidate session in this group used eight shell commands, the stated budget. The candidate returned a shortlist and still needed source inspection within that budget. A future diff-based comparison should record how many suggested paths the agent opens or cites and whether the shortlist covers material changed behavior.

## Decision and next benchmark

Keep `change-context` experimental. The candidate took longer on both tasks, and neither advisory score improved. With one verified candidate pair per task, these results describe the pilot.

Run `full` versus `compact` using the same released build, fixture, prompts, model, reasoning effort, and shell settings. A local check measured **24,141 bytes** for `full` and **4,616 bytes** for `compact`, with nine routes in both profiles. Record end-to-end elapsed time, provider token counts, and critical findings. Change the default only if the paired results show a benefit while preserving material findings. [Preflight configuration](../docs/configuration.md)

After that comparison, evaluate `change-context` on a concrete PR diff with a known downstream effect. The private fixture, source-specific rubrics, responses, and raw usage logs remain in the private pilot record. [Outcome benchmark workflow](README.md#outcome-benchmarks)
