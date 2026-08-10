package mu_test

import (
	"fmt"

	"github.com/mattwiller/mu"
)

// LookupUnit and LookupPrefix read the embedded UCUM tables directly, without parsing a full unit expression.
func ExampleLookupUnit() {
	info, ok := mu.LookupUnit("N")
	fmt.Println(ok, info.Names, info.Property, info.Class, info.IsMetric)
	fmt.Println(info.Definition.Value, info.Definition.Unit)

	// LookupUnit takes a bare atom code: prefixes aren't stripped, and lookup is case-sensitive by default.
	_, ok = mu.LookupUnit("kg")
	fmt.Println(ok)
	_, ok = mu.LookupUnit("CEL")
	fmt.Println(ok)
	_, ok = mu.CaseInsensitive.LookupUnit("CEL")
	fmt.Println(ok)
	// Output:
	// true [newton] force si true
	// 1 kg.m/s2
	// false
	// false
	// true
}

// LookupPrefix reads a metric prefix's table entry: its codes, names and exact value.
func ExampleLookupPrefix() {
	info, ok := mu.LookupPrefix("k")
	fmt.Println(ok, info.Names, info.Value.RatString())
	// Output:
	// true [kilo] 1000
}

// Units and Prefixes return every atom and prefix in the embedded UCUM tables, for building an index or a UI picker.
func ExampleUnits() {
	units := mu.Units()
	fmt.Printf("%d units\n", len(units)) // all atoms, base units first

	prefixes := mu.Prefixes()
	fmt.Printf("%d prefixes\n", len(prefixes)) // all prefixes, descending magnitude: yotta to yocto
	fmt.Printf("%s -> %s\n", prefixes[0].Code, prefixes[len(prefixes)-1].Code)
	// Output:
	// 312 units
	// 24 prefixes
	// Y -> y
}
