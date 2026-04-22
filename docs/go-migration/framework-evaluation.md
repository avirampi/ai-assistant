# Go Framework Evaluation (ADK-equivalent)

## Decision
Use a minimal Go stack for phases 1-2:
- Go standard library (`net/http`, `context`, `encoding/json`)
- SQLite driver (`modernc.org/sqlite`)
- Explicit transport contracts in `internal/contracts`

## Why this wins now
- Lowest complexity for a 1-2 month delivery window.
- Fastest path to parity with existing Python tool interfaces.
- Minimal lock-in and easiest rollback behavior.
- Better debugging in early migration than introducing orchestration frameworks.

## Evaluated categories

### 1) Minimal service stack (selected)
- Pros: simple, transparent, fast to implement.
- Cons: some boilerplate for routing/error handling.

### 2) Agent/workflow framework (not selected now)
- Examples: workflow orchestration or agent graph layers.
- Pros: richer state/retry semantics at scale.
- Cons: significant complexity before proving baseline value.
- Revisit when multi-step, long-running workflows become core.

### 3) LLM-specific SDK framework (not selected now)
- Pros: high-level abstractions for model interactions.
- Cons: lock-in and reduced control; not needed for current tool-seam migration.

## Re-evaluation triggers
- More than 5 Go services with duplicated orchestration logic.
- Need durable workflow state and resumability across failures.
- Cross-service retries become complex enough to justify framework overhead.
