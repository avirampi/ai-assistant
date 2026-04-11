# AI Assistant — developer commands
# Requires: make (via Git Bash, WSL, or choco install make on Windows)
# All commands assume the .venv is activated. Run `make install` first.

.PHONY: install install-dev run test lint format clean

install:
	pip install -r requirements.txt

install-dev:
	pip install -r requirements-dev.txt

run:
	python main.py

test:
	pytest

test-verbose:
	pytest -v

lint:
	ruff check .

lint-fix:
	ruff check --fix .

format:
	ruff format .

format-check:
	ruff format --check .

# Run lint + format check (use in CI)
check: lint format-check

clean:
	find . -type d -name __pycache__ -exec rm -rf {} + 2>/dev/null || true
	find . -name "*.pyc" -delete 2>/dev/null || true
	find . -name ".ruff_cache" -exec rm -rf {} + 2>/dev/null || true
	find . -name ".pytest_cache" -exec rm -rf {} + 2>/dev/null || true
