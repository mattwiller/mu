.PHONY: test test-gen fuzz generate bench wasm allocs wasm-go check npm clean

# Go modules in this repository: the root plus the nested modules that carry the optional decimal backends.
MODULES := . dec apd govalues wasm e2e

test:
	@for m in $(MODULES); do (cd $$m && go test ./... -cover) || exit 1; done

test-gen:
	go test -tags ucumgen ./...

tables_gen.go: generate
generate:
	go generate ./...

bench-wasm: npm/mu.wasm
	node npm/scripts/bench.mjs
bench-go:
	@for m in $(MODULES); do (cd $$m && go test -bench . ./...) || exit 1; done
bench: | bench-go bench-wasm

# Wasm build (requires TinyGo 0.35+)
WASM_FLAGS_BASE := -scheduler=none -opt=z -target=wasip1 -buildmode=c-shared -no-debug
WASM_FLAGS := $(WASM_FLAGS_BASE) -gc=conservative
wasm:
	cd wasm && tinygo build $(WASM_FLAGS) -o mu.wasm ./cmd/muwasm
wasm/mu.wasm: wasm

# Leaking-GC build, used in end-to-end tests to verify allocations
wasm/mu-leaking.wasm:
	cd wasm && tinygo build $(WASM_FLAGS_BASE) -gc=leaking -o mu-leaking.wasm ./cmd/muwasm
allocs: wasm/mu-leaking.wasm
	node npm/scripts/allocs.mjs wasm/mu-leaking.wasm

# Stock Go Wasm build, for local verification of the same directives/ABI
wasm-go:
	cd wasm && GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o mu.wasm ./cmd/muwasm

# npm package (mu-conv): build the artifact and smoke-test it
npm/mu.wasm: wasm/mu.wasm
	cp wasm/mu.wasm LICENSE.md LICENSE-UCUM.md npm/
npm: npm/mu.wasm
	cd npm && npm pack

clean:
	rm -f wasm/*.wasm npm/*.wasm npm/LICENSE*.md npm/*.tgz *.test

check: npm/mu.wasm
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	@! go list -m all | grep -E 'cockroachdb/apd|shopspring/decimal|govalues/decimal' || { echo "root module must not require a decimal backend"; exit 1; }
	cd wasm && GOOS=wasip1 GOARCH=wasm go vet ./cmd/muwasm
	@for m in $(MODULES); do (cd $$m && go test ./... -cover -vet=all -shuffle=on -race) || exit 1; done
	go test -tags ucumgen ./...
	go generate ./...
	git diff --exit-code tables_gen.go
	cd npm && npm test

FUZZ_TARGETS := FuzzParse FuzzAlgebra
FUZZ_TIME := 30s
fuzz:
	@for target in $(FUZZ_TARGETS); do \
		go test -fuzz=$$target -fuzztime=$(FUZZ_TIME) . || exit 1; \
	done
