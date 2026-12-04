module github.com/mattwiller/mu/dec

go 1.21

require (
	github.com/mattwiller/mu v0.2.0
	github.com/shopspring/decimal v1.4.0
	gotest.tools/v3 v3.5.2
)

require github.com/google/go-cmp v0.5.9 // indirect

// Develop against the root module in this repository. Ignored by consumers, who resolve mu by the version above.
replace github.com/mattwiller/mu => ../
