# Fault Injection Report

Version: v0.1
Status: Blank template

## Purpose

This report records evidence that Odyssey can recover from expected production failures.

## Test Environment

- Runtime version:
- Plugin:
- Deployment:
- Storage:
- Date:

## Fault Cases

| Case | Expected Outcome | Result | Evidence |
|------|------------------|--------|----------|
| Kill worker during state hook | Resume from safe checkpoint | TBD | TBD |
| Kill worker after side effect | Reconcile or deduplicate side effect | TBD | TBD |
| DB reconnect | Retry without state corruption | TBD | TBD |
| Redis lease expiration | New worker resumes safely | TBD | TBD |
| Duplicate worker commit | Stale commit rejected | TBD | TBD |
| LLM timeout | Retry with same invocation key | TBD | TBD |
| Corrupt checkpoint | Restore fails closed | TBD | TBD |
| Plugin error | Task routes to retry or DLQ | TBD | TBD |

## Findings

TBD

## Required Fixes

TBD

