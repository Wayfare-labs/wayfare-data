.PHONY: build test lint verify fixtures drift analysis-test analysis-lint

build:
	go build ./...

test:
	go test ./...

lint:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

# Check any directory of chain files: make verify DIR=path
DIR ?= testdata/core-window-synthetic

verify:
	go build -o bin/wfdata ./cmd/wfdata
	./bin/wfdata verify $(DIR)

# Rewrites the synthetic fixtures. Never run by CI.
fixtures:
	go test -count=1 -run TestUpdateFixtures ./internal/corecheck/ -update

# Test against another core version without moving the pin: make drift REF=main
drift:
	scripts/drift.sh $(REF)

# The Python package. Needs: python -m pip install -r analysis/requirements-dev.txt
analysis-test:
	cd analysis && python -m pytest -q

analysis-lint:
	cd analysis && python -m ruff check . && python -m ruff format --check .
