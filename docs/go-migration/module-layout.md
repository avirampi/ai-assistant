# Go Module and Package Layout

## Implemented Layout

`go-services/`
- `go.mod`
- `cmd/searchsvc/main.go`
- `cmd/memorysvc/main.go`
- `internal/contracts/contracts.go`
- `internal/search/search.go`
- `internal/memory/memory.go`
- `internal/platform/httpapi/httpapi.go`
- `internal/platform/sqlite/sqlite.go`

## Mapping to Python seams

### Web search
- Python source: `tools/search_tool.py`
- Go service: `cmd/searchsvc` + `internal/search`
- Python adapter: `tools/go_bridge.py` and `agent/tool_registry.py`

### Memory CRUD
- Python source: `tools/memory_tool.py`
- Go service: `cmd/memorysvc` + `internal/memory` + `internal/platform/sqlite`
- Python adapter: `tools/go_bridge.py` and `agent/tool_registry.py`

## Naming conventions
- Service binaries: `searchsvc`, `memorysvc`
- Endpoint prefix: `/v1/<domain>/<action>`
- Error codes: snake_case domain-oriented identifiers
