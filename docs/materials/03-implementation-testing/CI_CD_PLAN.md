# CI/CD Plan

Version: v0.1
Status: Template

## Purpose

This document defines required automation for the future repository.

## Required CI Jobs

- Format check.
- Lint.
- Unit tests.
- Integration tests.
- Plugin contract tests.
- Dependency vulnerability scan.
- Container image scan.
- License check.
- Documentation build.

## Required CD Jobs

To be defined after packaging choice.

Expected:

- Build artifacts.
- Build container images.
- Publish release candidate.
- Generate changelog.
- Sign releases when public.

## Long-Running Validation

Required:

- Nightly recovery test.
- Scheduled fault injection suite.
- Soak test environment.
- Stability watchdog.

## Release Gates

No release if:

- State consistency tests fail.
- Checkpoint restore tests fail.
- Plugin contract tests fail.
- Critical vulnerability exists.
- License check fails after public launch.

