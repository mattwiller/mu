module github.com/mattwiller/mu/e2e

go 1.21

require (
	github.com/cockroachdb/apd/v3 v3.2.3
	github.com/govalues/decimal v0.1.29
	github.com/mattwiller/mu v0.2.0
	github.com/mattwiller/mu/apd v0.2.0
	github.com/mattwiller/mu/dec v0.2.0
	github.com/mattwiller/mu/govalues v0.2.0
	github.com/shopspring/decimal v1.4.0
	gotest.tools/v3 v3.5.2
)

require github.com/google/go-cmp v0.5.9 // indirect

// Develop against the modules in this repository. Ignored by consumers, who resolve them by the versions above.
replace (
	github.com/mattwiller/mu => ../
	github.com/mattwiller/mu/apd => ../apd
	github.com/mattwiller/mu/dec => ../dec
	github.com/mattwiller/mu/govalues => ../govalues
)
