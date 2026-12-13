# CI workflows

**Status:** Existing source — verification incomplete

## Responsibility
Automated verification and future approved release automation.

## What belongs here
Current Build 00 workflow; future scoped checks.

## Design pattern
Evidence gates and pinned actions.

## Boundary rules
Do not bypass failures or enable production deployment without approval.

## Completion evidence
Successful runs, lockfiles, security and integration verification.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
