.PHONY: build e2e

# Builds orbit and orbitd into bin/.
build:
	go build -o bin/ ./cmd/...


# Builds, then runs the e2e tests; needs Docker running. One test: make e2e run=TestWorkersPair
e2e: build
	go test -tags e2e -count=1 -v -run '$(run)' ./e2e
