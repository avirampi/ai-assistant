# Go Best Practices Checklist

## Architecture
- Keep domain logic in `internal/<domain>`.
- Keep transport code in `internal/platform/httpapi`.
- Keep storage code in `internal/platform/sqlite`.
- Avoid premature multi-module splits.

## API and Contracts
- Use strict request decoding (`DisallowUnknownFields`).
- Return stable error envelopes: `code`, `message`, `retryable`.
- Keep response shape consistent with Python tool expectations.

## Reliability
- Pass `context.Context` through all external calls.
- Set timeouts on all outbound requests.
- Retry only idempotent operations and only where required.

## Testing
- Add table-driven unit tests for domain logic.
- Add parity tests for Python-vs-Go response shape.
- Run race checks where concurrency is introduced.

## Observability
- Structured logs with service name and request correlation fields.
- Health endpoints (`/healthz`) for each service.
- Track latency and error rates per migrated tool.
- Emit and propagate `X-Request-ID` for every request.
- Include request duration in logs for each endpoint call.

## CI Gates
- Python: `make check && make test`
- Go: `go test ./... && go vet ./...`
