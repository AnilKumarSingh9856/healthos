# ADR: Documented domain-first backend directory scaffold

Status: owner-approved directory scaffold; future implementation details proposed.

Context: existing HealthOS infrastructure source is concentrated in three platform packages. Review of a Go boilerplate highlighted configuration, startup wiring, middleware and testing boundaries. Adopt those useful responsibility separations without copying framework/vendor choices or code.

Decision: reserve the backend layout described in [backend-structure.md](../backend-structure.md), with a README for each directory. Existing code stays at its current paths until refactoring passes behavior parity. Business domains own domain/application/adapters; explicit constructors in bootstrap, technical platform adapters and a minimal shared kernel. Retain native Go, PostgreSQL, Kafka, Docker-first, independent worker and modular monolith. Reserve Python/Rust only; no frontend changes.

Consequences: navigation and developer onboarding improve; planned directories have no Go source and are not runtime components. Exact product module boundaries and order remain governed by private approved requirements. Avoid redundant packages and revise structure by ADR when warranted. Current integration/lock failures still require correction before staging; no product or production gate is bypassed.
