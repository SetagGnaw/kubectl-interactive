.PHONY: build test race lint check

build:
	go build -trimpath -o bin/ ./cmd/...
	ln -sf kubectl-pick bin/kubectl_complete-pick
	ln -sf kubectl-wizard bin/kubectl_complete-wizard

test:
	go test ./...

race:
	go test -race ./...

lint:
	go mod tidy -diff
	@files=$$(gofmt -l cmd internal) || exit 1; \
	  if [ -n "$$files" ]; then printf 'Run gofmt on\n%s\n' "$$files"; exit 1; fi
	go vet ./...

check: lint race build
	./bin/kubectl-wizard --help >/dev/null
	./bin/kubectl-pick --help >/dev/null
	./bin/kubectl_complete-wizard create service n </dev/null | grep -qx nodeport
	./bin/kubectl_complete-pick logs --ta </dev/null | grep -q '^--tail'
	./scripts/collect-licenses
