# Go Migration Branching Strategy

## Branch Model
- Long-lived branch for migration work: `feat/go-hybrid-migration`.
- Short-lived branches per milestone:
  - `feat/go-hybrid-migration-phase0-contracts`
  - `feat/go-hybrid-migration-phase1-searchsvc`
  - `feat/go-hybrid-migration-phase2-memorysvc`
- Merge milestone branches into `feat/go-hybrid-migration` after checks pass.
- Merge `feat/go-hybrid-migration` into `master` only after go/no-go criteria are met.

## PR Policy
- No direct commits to `master` for migration code.
- Required checks per PR:
  - Python: `make check`, `make test`
  - Go (when relevant): `go test ./...`, `go vet ./...`
- Required reviewer labels:
  - `go-migration`
  - `risk:low|medium|high`
  - `phase:0|1|2|3`

## Rollback Policy
- Every Python->Go adapter change must keep Python fallback path.
- Feature flags must default to disabled:
  - `GO_SERVICES_ENABLED=false`
  - `GO_WEB_SEARCH_ENABLED=false`
  - `GO_MEMORY_ENABLED=false`
