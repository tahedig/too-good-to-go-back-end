# Versioning Strategy

This project uses Semantic Versioning.

Release tags follow this format:

`vMAJOR.MINOR.PATCH`

- MAJOR: incompatible or breaking changes
- MINOR: backward-compatible features
- PATCH: backward-compatible bug fixes

Optional release candidates use:

`vMAJOR.MINOR.PATCH-rc.NUMBER`

Examples:

- `v0.1.0`
- `v0.2.0`
- `v0.2.1`
- `v1.0.0-rc.1`
- `v1.0.0`

Rules:

- Release tags are created only from tested commits on the repository's protected release branch.
- Tags are annotated.
- Published tags are immutable and must never be moved or reused.
- Frontend and backend versions are managed independently.

Release branches:

- Frontend: `develop`
- Backend: `main`

The initial release-ready version is `v0.1.0`.
