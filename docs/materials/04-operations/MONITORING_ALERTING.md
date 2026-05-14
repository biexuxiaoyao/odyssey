# Monitoring and Alerting

Version: v0.1
Status: Draft

## Purpose

This document defines the minimum operational visibility required for Odyssey.

## Required Dashboards

Dashboard: Runtime Overview

- Active tasks.
- Queue depth.
- Worker count.
- State transitions per minute.
- Task failures.
- DLQ depth.

Dashboard: Recovery and Consistency

- Checkpoints created.
- Restore attempts.
- Restore failures.
- Invocation dedup hits.
- Knowledge conflicts.
- Illegal transitions.

Dashboard: Worker Health

- Worker heartbeat misses.
- Lease conflicts.
- Task execution duration.
- Worker restarts.

Dashboard: Plugin Health

- Plugin execution duration.
- Validator failures.
- Tool invocation failures.
- Plugin error rate.

## Required Alerts

| Alert | Condition | Severity |
|-------|-----------|----------|
| EventStoreWriteFailure | event append failures > 0 | Critical |
| CheckpointRestoreFailure | restore failures > 0 | Critical |
| IllegalTransitionSpike | illegal transition rate above baseline | Critical |
| DLQBacklogGrowing | DLQ depth increasing for 15m | Warning |
| DLQOldestTooOld | oldest DLQ item above threshold | Warning |
| WorkerHeartbeatMissing | heartbeat missed repeatedly | Warning |
| KnowledgeConflictSpike | conflict rate above threshold | Warning |
| QueueBacklogGrowing | queue depth increasing for 30m | Warning |

## To Do

- Generate Prometheus rules.
- Generate Grafana dashboard JSON.
- Define thresholds after first performance baseline.

