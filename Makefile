# AI Assistant — developer commands
# Requires: make (via Git Bash, WSL, or choco install make on Windows)

.PHONY: build run stop logs test test-go vet check-go lint lint-fix format format-check check clean install

# ── Go services ───────────────────────────────────────────────────────────────

build:
	go build -o bin/memorysvc$(EXE) ./cmd/memorysvc
	go build -o bin/searchsvc$(EXE) ./cmd/searchsvc
	go build -o bin/agentsvc$(EXE)  ./cmd/agentsvc

# Detect Windows to set the .exe extension
ifeq ($(OS),Windows_NT)
  EXE := .exe
else
  EXE :=
endif

run: build
	bash scripts/start-go.sh

stop:
	bash scripts/stop-go.sh

logs:
	tail -f logs/agentsvc.log logs/toolsvc.log

# ── Testing ───────────────────────────────────────────────────────────────────

test-go:
	go test ./...

vet:
	go vet ./...

check-go: test-go vet

# ── Python toolsvc ────────────────────────────────────────────────────────────

install:
	pip install -r python/requirements.txt

lint:
	cd python && python -m ruff check toolsvc.py tools/ auth/ scripts/trial_signup.py

lint-fix:
	cd python && python -m ruff check --fix toolsvc.py tools/ auth/ scripts/trial_signup.py

format:
	cd python && python -m ruff format toolsvc.py tools/ auth/ scripts/trial_signup.py

format-check:
	cd python && python -m ruff format --check toolsvc.py tools/ auth/ scripts/trial_signup.py

# Full CI gate: Go build + tests + vet + Python lint
check: check-go lint format-check

# ── Utilities ─────────────────────────────────────────────────────────────────

clean:
	rm -rf bin/
	find . -type d -name __pycache__ -exec rm -rf {} + 2>/dev/null || true
	find . -name "*.pyc" -delete 2>/dev/null || true
	find . -name ".ruff_cache" -exec rm -rf {} + 2>/dev/null || true
	find . -name ".pytest_cache" -exec rm -rf {} + 2>/dev/null || true
