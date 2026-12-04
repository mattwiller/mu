module github.com/mattwiller/mu/wasm

go 1.21

require (
	github.com/cockroachdb/apd/v3 v3.2.3
	github.com/mattwiller/mu v0.2.0
	github.com/mattwiller/mu/apd v0.2.0
	gotest.tools/v3 v3.5.2
)

require github.com/google/go-cmp v0.5.9 // indirect

// Develop against the modules in this repository. Ignored by consumers, who resolve them by the versions above.
replace (
	github.com/mattwiller/mu => ../
	github.com/mattwiller/mu/apd => ../apd
)
