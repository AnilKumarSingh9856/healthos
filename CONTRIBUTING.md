# Branch and release workflow

Owner-approved branch model:

- `backend-dev`: backend engineering work and commits.
- `staging`: integration and QA; promote via pull request from `backend-dev` only. Merge only after applicable verification and review.
- `main`: release-only; promote via PR from `staging` only, with explicit owner release approval and applicable security, operational and clinical gates.

Never commit directly to staging/main, force-push, or merge unchecked changes. Use merge commits to preserve shared branch ancestry. Keep backend-dev synchronized with staging without rewriting history. Future feature branches may target backend-dev. No production deploy is enabled yet.

Configure GitHub rulesets to require pull requests, checks and block force pushes/deletions for staging/main; restrict production release authorization. Written policy is not a server-side protection. Do not publish confidential project material or real patient data.

## Dependency and cost review
Follow ADR 0009. In PRs introducing dependencies or external calls, identify why the approved stack is insufficient, license and security implications, hosting/subscription/usage cost, billing owner, operational burden and replacement path. New services, datastores or billable integrations require prior owner-approved ADR. Do not bypass release gates to reduce cost.
