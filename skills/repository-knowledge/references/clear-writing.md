# Clear technical writing

Use this local guide when generating or updating repository documentation. It gives agents enough writing direction for ordinary work without a website lookup. Apply it after verifying the technical claims; clear prose cannot repair a missing behavior trace.

## Write for a reader who will change the system

1. Start with the purpose and a short mental model. For a relationship with several components, steps, states, or data boundaries, put a small evidence-backed diagram before the detailed explanation.
2. Introduce information in the order the reader needs it. Explain the trigger, responsible component, rule or state change, outcome, and important failure or downstream effect.
3. Give each paragraph one topic. Keep sentences focused on one point, and split long chains of conditions or actions. Preserve necessary technical detail when splitting them.
4. Name the actor and action when the evidence identifies them. Prefer “the handler rejects an empty ID” over an unexplained passive statement such as “empty IDs are rejected.”
5. Use one consistent name for each concept. Keep the repository's exact API, code, and domain terms. Define unfamiliar terms when they first appear; do not replace precise terms with vague everyday synonyms.
6. Put conditions close to their outcomes. State what happens when a guard fails, an external call fails, or a state transition is invalid when those cases matter.
7. Write procedures as direct steps in execution order. Keep distinct actions separate when combining them would hide a prerequisite or result.
8. Review the finished guide for ambiguity. A reader should be able to follow the causal path without guessing which component acts or which state changes.

These are writing choices, not mechanical word-count limits. A concise paragraph is sufficient for a bounded change. A multi-hop or high-risk change needs enough detail to explain its verified boundaries and consequences. The [documentation quality guide](documentation-quality.md) sets the evidence and depth requirements and explains when a diagram helps.

## Source and scope

This guide summarizes selected clarity principles described by the ASD Simplified Technical English Maintenance Group in original wording. It does not include the official rule text, examples, or dictionary, and it does not establish ASD-STE100 compliance. The official [ASD-STE100 overview](https://www.asd-ste100.org/about_STE.html) and [FAQ](https://www.asd-ste100.org/STE_faq.html) are attribution and further-reading links, not inputs that agents must fetch during routine repository work. Use the official standard itself if a task requires formal compliance assessment.
