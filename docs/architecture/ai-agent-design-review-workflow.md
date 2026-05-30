# AI Agent Design Review Workflow for Long-Horizon Systems

Status: draft

Last updated: 2026-05-28

## Purpose

This document defines a practical AI-agent workflow for finding design defects
earlier in long-horizon systems such as Odyssey, World Engine, and the
novel-generation pipeline.

The core problem is not that AI agents cannot explain failures after they
happen. The core problem is that, without an explicit review workflow, agents
discover many failures only after:

- a real run has already degraded
- a user points out a suspicious direction
- a specific inspection path is triggered manually

That is a passive discovery model.

This workflow aims to move part of that discovery into the design stage.

## Problem Statement

In the Odyssey and World Engine evolution, many issues were discovered late:

- production and test execution paths diverged
- long-horizon chapter quality degraded only after many chapters
- design concepts existed but were not actually enforced in code
- recovery was theoretically present but incomplete in practice
- world-state authority and prompt-state authority drifted apart

These were not purely implementation bugs. They were often failures of design
review, boundary review, or long-horizon verification.

## Core Claim

AI agents can discover more of these problems during design, but only if the
workflow treats them as more than implementation agents.

A single default agent tends to optimize for:

- completing the current task
- making the current plan work
- explaining visible failures
- improving local correctness

It does not naturally optimize for:

- disproving the current design
- surfacing hidden long-horizon failure modes
- checking path divergence between test and production
- checking whether a recovery design is complete across process restart

So the required change is not only better prompts. The required change is a
different agent workflow.

## A Higher Layer Is Still Needed

This design-review workflow is necessary, but not sufficient.

Long-horizon AI systems also need a higher-level workflow architecture that
decides:

- what kind of task is currently being handled
- which workflow should be used for that task
- when the agent must switch from building to diagnosis or review
- when escalation is mandatory
- how discovered failures are written back into future workflow policy

In other words:

- this document defines the **design-review layer**
- a higher layer must define the **workflow-routing and escalation layer**

Without that higher layer, even a strong design-review method is still applied
too inconsistently and too late.

## Workflow Architecture vs Design Review

These two layers should be separated explicitly.

### Workflow Architecture Layer

Responsible for:

- task classification
- workflow routing
- role selection
- escalation policy
- pause-or-continue decisions
- learning and policy write-back

Typical question:

- "Should this task even be in implementation flow right now?"

### Design Review Layer

Responsible for:

- design contract
- pre-mortem
- adversarial review
- failure-first validation planning
- observability mapping

Typical question:

- "Assuming this task belongs in a design or implementation flow, what hidden
  failure modes must be surfaced before we trust it?"

## Why The Higher Layer Matters

Many failures are not only "badly reviewed design" failures.

They are also "wrong workflow selected" failures.

Examples:

- a long-horizon architecture change is treated like a normal implementation
  task
- a recovery-sensitive feature is handled without an operator review
- a path-divergence issue is handled as a local bugfix instead of a routing
  problem
- a repeated late-stage failure is patched again instead of triggering a
  workflow-level diagnosis

So the system must know not only how to review a design, but also when to stop
the default build path and enter a different workflow.

## The Higher-Level Workflow Architecture

The higher-level AI workflow architecture should contain at least four layers.

### L0. Task Typing

The system first decides what kind of work this is.

Typical task types:

- new feature design
- architectural change
- long-horizon generation change
- runtime bugfix
- failure diagnosis
- recovery or resume problem
- quality-evaluation problem
- cross-system integration problem

The main goal is to prevent every task from being treated as "just implement
the requested change."

### L1. Workflow Routing

Once the task type is known, the system chooses the workflow.

Examples:

- design workflow
  `contract -> pre-mortem -> adversarial review -> implement`
- implementation workflow
  `spec -> patch -> test -> verify`
- diagnosis workflow
  `symptom capture -> path inspection -> state inspection -> root cause ->
  patch`
- recovery workflow
  `durability check -> checkpoint check -> restore -> resume -> consistency
  verify`
- long-horizon generation workflow
  `design review -> staged simulation -> long-run validation -> audit`

### L2. Role Orchestration

The system decides which role or review mode is mandatory.

Typical roles:

- builder
- critic
- operator
- long-horizon reviewer
- historian or archivist

The main idea is that not every task should stay in one-agent "builder" mode
from start to finish.

### L3. Learning Write-Back

After a failure is discovered, the system asks:

- what class of failure was this
- which workflow gate should have found it earlier
- what trigger should route similar future tasks differently
- what checklist or review template should be updated

Without this layer, the system keeps repairing incidents without improving its
own discovery policy.

## Mandatory Workflow Triggers

The higher layer should define automatic signals that force workflow switching.

For this family of systems, strong examples include:

- later-stage quality degradation
- retry count rising sharply over time
- production path and test path producing materially different behavior
- restore claims depending on non-durable state
- repeated need for user intuition to locate the real issue
- unresolved source-of-truth ambiguity

When these appear, the system should not remain in the default implementation
flow. It should route into diagnosis, review, or operator-oriented workflow.

## Relationship Between The Two Layers

The intended hierarchy is:

```text
workflow architecture
  -> decides task type, route, roles, and escalation
  -> invokes design review workflow where needed
  -> records lessons back into routing policy
```

So design review is one important workflow, but not the top-level controller.

That controller is the broader AI workflow architecture.

## Why Passive Discovery Happens

The default path often looks like this:

```text
request
  -> design or implementation
  -> local validation
  -> real execution
  -> user notices degradation
  -> agent investigates
  -> diagnosis and patch
```

This path is strong at repair, but weak at early rejection.

It tends to miss five classes of problems:

1. Execution-path divergence
   Test and production paths differ in hooks, validators, persistence, or
   runtime wiring.

2. Long-horizon drift
   A design works for 1-3 chapters or short runs, but degrades at chapter 12,
   chapter 20, or after many state transitions.

3. Semantic-to-code mismatch
   A design concept exists in docs or types, but code does not enforce it.

4. Recovery-loop incompleteness
   State restoration exists on paper, but one required state source is not
   actually durable.

5. Source-of-truth splits
   Facts are divided across world state, prompt state, memory state, artifacts,
   and code assumptions without an explicit authority model.

## Scope

This workflow is especially useful for systems with one or more of:

- long-running generation or orchestration
- multi-step stateful execution
- retries, restore, resume, or replay
- split authority between runtime, domain engine, and generated text
- evaluation layers that affect generation behavior
- hidden drift that emerges only after many iterations

That makes it directly relevant to:

- Odyssey runtime
- Odyssey novel plugin
- World Engine
- cross-process Go-to-Python bridge workflows

## Workflow Shift

The intended path is:

```text
request
  -> design contract
  -> pre-mortem
  -> adversarial design review
  -> failure-first validation plan
  -> implementation
  -> staged simulation
  -> real execution
  -> diagnosis written back into the workflow
```

This is not meant to eliminate real-run discovery. It is meant to make design
defects cheaper to find before real-run pain accumulates.

## Agent Roles

The minimum useful role split is three agents or three explicit phases played by
one agent:

### 1. Builder

Responsibilities:

- define or implement the design
- preserve momentum
- translate goals into concrete artifacts

Failure mode:

- optimizes too hard for "make it work"

### 2. Critic

Responsibilities:

- search for hidden assumptions
- search for path divergence
- search for semantic mismatch between design and code
- search for token-window, state-window, or authority-window failures

Failure mode:

- without explicit mandate, usually never appears

### 3. Operator

Responsibilities:

- inspect persistence, recovery, observability, and runtime failure handling
- ask whether the system remains operable after interruption
- inspect what an actual operator could verify or repair

Failure mode:

- usually introduced only after the first serious incident

### Optional 4. Long-Horizon Reviewer

Use for generation-heavy systems.

Responsibilities:

- inspect cross-step drift
- inspect later-stage degradation
- inspect multi-chapter or multi-transition context loss
- inspect "works short, fails long" patterns

## Required Design Gates

The workflow should add explicit gates before implementation is considered
complete.

### Gate 1: Design Contract

The agent must write down:

- the intended user-visible path
- the intended production path
- any test-only paths
- the single source of truth for each critical state category
- which state must survive process restart
- which failures are blocking vs advisory

Minimum questions:

- What is the formal execution path?
- What is test-only?
- What state must be durable?
- What is the fact authority?
- What is the retry authority?
- What is the recovery authority?

### Gate 2: Pre-mortem

The agent must answer:

- If this fails after 10 or 20 steps, why will it fail?
- If quality degrades later, what is the most likely mechanism?
- If restore succeeds only partially, which missing store or artifact caused it?
- If test and production diverge, where is the most likely boundary?

This gate converts the agent from planner into incident forecaster.

### Gate 3: Adversarial Review

The agent must produce a structured attack against the current design.

At minimum:

- what assumptions are not enforced
- what state exists only in memory
- what design concept exists only in docs or types
- what path bypasses runtime hooks or validators
- what later-stage behavior is untested

### Gate 4: Failure-First Validation Plan

Before implementation is accepted, the agent must define the cheapest tests that
could disprove the design.

Examples:

- short run vs long run
- segmented generation vs single-pass generation
- restart at chapter N
- restore after process kill
- advisory vs blocking validator behavior
- test path vs production path output equivalence

### Gate 5: Observable Mapping

Every design decision should map to a concrete signal.

For each important design claim, define:

- what evidence would prove it works
- what evidence would prove it fails
- where that evidence is stored or exposed

Without observability mapping, an agent can only speculate.

## Review Templates for Odyssey and World Engine

The following four reviews should become recurring templates.

### 1. Execution Path Review

Questions:

- Is the formal path distinct from test-only paths?
- Does test code bypass hooks, validators, persistence, or audit?
- Does the CLI use the same runtime primitives as the expected operator path?

Catches:

- test/prod divergence
- direct plugin calls bypassing runtime
- missing hooks in production-like validation

### 2. Long-Horizon State Review

Questions:

- What state is carried across chapters, segments, or transitions?
- What state is summarized vs fully preserved?
- What state is lost after N steps?
- What state is too compressed to support payoff after long delay?

Catches:

- prompt memory windows that are too short
- late-stage quality collapse
- segment-bridge failures
- payoff without planted-context visibility

### 3. Recovery Completeness Review

Questions:

- What state is required to resume correctly?
- Which of that state is durable?
- Which of that state is reconstructable?
- Which of that state exists only in process memory?

Catches:

- restore that resumes task state but not content state
- artifacts that exist conceptually but are not durably stored
- incomplete operator recovery paths

### 4. Semantic Consistency Review

Questions:

- Which design concepts exist in docs or types?
- Where is each concept enforced in runtime behavior?
- Which concepts are advisory only?
- Which concepts are silently ignored?

Catches:

- severity models defined but not used
- "never reveal" constraints declared but weakly enforced
- source-of-truth rules declared but bypassed in prompts or repair flows

## Typical Failure Signals in This Family

For Odyssey, World Engine, and novel generation, these are strong warning
signals that should trigger design review immediately:

- later chapters degrade more than early chapters
- retries increase sharply over time
- a test path produces materially different outputs from the formal path
- recovery claims depend on state that is not durably stored
- a validator category exists but its severity semantics are ignored
- the agent keeps needing user intuition to discover the next real problem

When these appear, the right response is not only "patch the bug." The right
response is "run a design-gate review on the workflow that allowed the bug to
hide."

## What AI Can and Cannot Front-Load

AI can front-load many structural discoveries:

- path divergence
- missing persistence
- source-of-truth ambiguity
- later-stage state compression risk
- retry/gate semantic mismatch

AI cannot fully front-load all aesthetic or domain effects:

- whether a chapter truly hurts the reader
- whether prose carries lasting aftertaste
- whether a threshold calibrated on one work generalizes to another

These require a mixed model:

- design-stage structural review
- staged simulation
- real-run observation
- revision-layer diagnosis

## Practical Rule

The target is not "predict every failure before implementation."

The target is:

- make hidden failures easier to imagine
- make design defects cheaper to falsify
- reduce dependence on user intuition as the primary trigger for discovery

## Recommended Adoption Order

For the current Odyssey and World Engine family:

1. Add a mandatory design-contract section to non-trivial changes
2. Add a pre-mortem section before implementation for long-horizon changes
3. Add a critic pass before code changes are accepted as complete
4. Add a recovery-completeness checklist for any feature that claims resume or
   restore support
5. Add a long-horizon validation plan for any feature affecting multi-step
   generation
6. Write discovered failure classes back into recurring review templates

## One-Line Rule

If AI is only asked to build, it will discover too late.

If AI is required to build, attack, simulate, and operate the design, it can
shift a meaningful share of discovery from passive to active.
