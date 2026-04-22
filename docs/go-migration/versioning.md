# Versioning Guide

## Scheme: Semantic Versioning (SemVer)

All three Go services (`memorysvc`, `searchsvc`, `agentsvc`) share a single version tag.
Format: `vMAJOR.MINOR.PATCH`

| Change type | When to bump |
|-------------|-------------|
| **PATCH** `v1.0.x` | Bug fixes, log changes, dependency updates — no behaviour change |
| **MINOR** `v1.x.0` | New tool added, new command, new env var, backwards-compatible API change |
| **MAJOR** `v2.0.0` | Breaking change: DB schema migration required, contract change in a tool response, env var renamed/removed |

Current version: **v1.0.0** (first Go-only release, 2026-04-22)

---

## Tagging a release

```bash
# Confirm all gates pass first
make check

# Tag
git tag -a v1.0.1 -m "fix: <describe the fix>"
git push origin v1.0.1
```

Always tag from `master` after the PR merges.

---

## HTTP API versioning (`memorysvc`, `searchsvc`, `toolsvc`)

All endpoints are prefixed `/v1/`. When a breaking change is needed:
- Add `/v2/` endpoints alongside the existing ones
- Keep `/v1/` alive until `agentsvc` is updated and deployed
- Remove `/v1/` in the next MAJOR release

Current stable endpoints:

| Service | Endpoint | Version |
|---------|----------|---------|
| memorysvc | `POST /v1/memory/save` | v1 |
| memorysvc | `POST /v1/memory/recall` | v1 |
| memorysvc | `POST /v1/memory/list` | v1 |
| memorysvc | `POST /v1/memory/delete` | v1 |
| searchsvc | `POST /v1/web-search` | v1 |
| toolsvc | `POST /v1/calendar/*` | v1 |
| toolsvc | `POST /v1/gmail/*` | v1 |
| toolsvc | `POST /v1/tasks/*` | v1 |
| toolsvc | `POST /v1/embyil/run` | v1 |
| toolsvc | `GET  /v1/embyil/counter` | v1 |

---

## Database schema versioning

Schema is created by `internal/platform/sqlite/sqlite.go` on first run.
Any column addition or table change requires a MAJOR version bump and a migration note in this file.

Current schema version: **1** (users, conversations, memories tables — unchanged from Python era).

---

## Changelog convention

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add /embyil command to Go agentsvc
fix: guard against nil tool_use blocks in dispatcher
chore: update anthropic-sdk-go to v1.38.0
docs: add versioning guide
```

Prefix → SemVer impact:
- `feat:` → MINOR
- `fix:` → PATCH
- `feat!:` or `BREAKING CHANGE:` → MAJOR
- `chore:`, `docs:`, `test:` → PATCH (no user-facing change)
