SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c

.PHONY: integration

# Start OpenBao, run the integration tests, scan their output for leaks, and stop OpenBao.
# The leak scan also runs when tests fail. OpenBao stops and the log is removed in all cases.
integration:
	log=$$(mktemp); trap 'docker compose down; rm -f "$$log"' EXIT; \
	docker compose up -d --wait; \
	status=0; go test -tags integration -race -count=1 -v ./... 2>&1 | tee "$$log" || status=$$?; \
	go run ./internal/integration/leakcheck "$$log"; \
	exit $$status
