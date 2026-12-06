.PHONY: build test lint verify

build:
	go build ./...

test:
	go test ./...

lint:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

# There is no archive and no verifier yet. This fails rather than report success
# for a check that did not happen.
verify:
	@echo "verify: not implemented, nothing was checked" >&2
	@exit 2
