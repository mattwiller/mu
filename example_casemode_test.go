package mu_test

import (
	"fmt"

	"github.com/mattwiller/mu"
)

// CaseMode selects between UCUM's two code alphabets. The package-level functions (e.g. [Parse], [Convert]) are
// shorthand for [CaseSensitive]; [CaseInsensitive] matches codes in any casing, using its own code set.
func ExampleCaseMode() {
	_, err := mu.Parse("Kg") // wrong case: rejected case-sensitively
	fmt.Println(err)

	u, err := mu.CaseInsensitive.Parse("KG")
	fmt.Println(u, err)

	f, err := mu.CaseInsensitive.Convert(100, "CEL", "[DEGF]")
	fmt.Println(f, err)
	// Output:
	// mu: "Kg": position 0: unknown unit "Kg"
	// KG <nil>
	// 212 <nil>
}
