# Performance Test Plan

Version: v0.1
Status: Template

## Purpose

Performance tests ensure Odyssey meets practical throughput and latency requirements without compromising state safety.

## Initial Benchmarks

Measure:

- Task creation throughput.
- Scheduler dispatch latency.
- FSM transition latency.
- Event append latency.
- Checkpoint creation latency.
- Checkpoint restore latency.
- Worker lease acquire latency.
- DLQ enqueue latency.

## Initial Targets

These are provisional:

- FSM transition p99 < 100ms excluding plugin work.
- Event append p99 < 50ms in local baseline.
- Checkpoint metadata write p99 < 100ms excluding large payload upload.
- Worker lease acquire p99 < 100ms.

## Workload Profiles

- Small tasks, many transitions.
- Long tasks, fewer transitions.
- High retry workload.
- High checkpoint workload.
- Multi-plugin mixed workload.

## Report Template

| Test | Target | Result | Pass |
|------|--------|--------|------|
| TBD | TBD | TBD | TBD |

