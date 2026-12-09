# Change-context pilot summary

Recorded December 9, 2026. [Detailed pilot report](pilot-report.md)

## Setup

Two source-inspection tasks used a pinned private Go repository. One traced log replay after a checkpoint reset. The other traced how a provider rate-limit signal becomes a dashboard classification. Each arm used the same source, human-written guides, neutral prompt, and fresh Codex CLI session with GPT-5.6 Sol at medium reasoning effort. The three arms were the bare agent, Repository Knowledge v0.14.2, and the experimental `change-context` build.

The comparison uses completed matched trials with provider-reported raw token counts and passing source-preservation checks. Candidate comparisons also require a successful `change-context` call. Interrupted trials and trials that departed from the source-only protocol are excluded from the comparisons. Answer scores come from a blind advisory model review. The independent maintainer review was waived for this pilot.

## Results

| Comparison | Matched trials | Result |
| --- | ---: | --- |
| Released toolkit vs. bare agent on replay | 3 | Median paired difference was 31,358 fewer raw tokens and 5.9 seconds longer. The median advisory score rose from 7/10 to 8/10. |
| Released toolkit vs. bare agent on rate-limit classification before shell pinning | 1 | Finished 9.1 seconds faster and used 45,628 more raw tokens. |
| Released toolkit vs. bare agent after pinning shell resolution | 2 (one per task) | Both tasks finished faster, by 4.9 and 12.4 seconds, with fewer raw tokens in both trials. |
| Candidate vs. released toolkit after pinning shell resolution | 2 (one per task) | The candidate added 7.2 to 7.8 seconds. Raw token use fell by 4,292 on rate-limit classification and rose by 22,058 on replay. The advisory score tied on replay and fell one point on rate-limit classification. |

During the candidate comparisons, `change-context` returned 16 evidence entries for replay and 48 for rate-limit classification. Each candidate and released trial used eight shell commands under the same source-reading budget. These observations leave open how much a focused shortlist could help when a task supplies an actual diff.

## Decision

Keep `change-context` experimental. Revisit it on a real diff, where changed paths can narrow the evidence list.

The next comparison is the released toolkit with `full` versus `compact` preflight. A local check on the same private snapshot measured 24,141 bytes for `full` and 4,616 bytes for `compact`, with nine routes in both profiles. Measure end-to-end token use, elapsed time, and critical findings before changing the default. [Preflight configuration](../docs/configuration.md)

The private fixture, source-specific rubrics, and trial artifacts are retained separately. This summary reports aggregate findings from a small pilot.
