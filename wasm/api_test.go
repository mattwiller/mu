package wasm

import (
	"math"
	"math/big"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

func TestConvert(t *testing.T) {
	cases := []struct {
		name            string
		format          Format
		value, from, to string
		want            string
	}{
		{"float64 ratio", Float64, "1", "kg", "[lb_av]", "2.2046226218487757"},
		{"float64 affine", Float64, "100", "Cel", "[degF]", "212"},
		{"float64 special", Float64, "2", "B[W]", "W", "100"},
		{"rat ratio", Rat, "1", "kg", "[lb_av]", "100000000/45359237"},
		{"rat fraction input", Rat, "3/2", "m", "cm", "150"},
		{"rat affine", Rat, "100", "Cel", "[degF]", "212"},
		{"rat special", Rat, "2", "B[W]", "W", "100"},
		{"decimal ratio", Decimal, "1", "m", "cm", "100"},
		{"decimal affine", Decimal, "100", "Cel", "[degF]", "212"},
		{"decimal special", Decimal, "2", "B[W]", "W", "100"},
	}
	for _, c := range cases {
		got, err := Convert(c.format, false, c.value, c.from, c.to)
		if !assert.Check(t, err == nil, "%s: Convert(%q, %q, %q): %v", c.name, c.value, c.from, c.to, err) {
			continue
		}
		assert.Check(t, got == c.want, "%s: Convert(%q, %q, %q) = %q, want %q", c.name, c.value, c.from, c.to, got, c.want)
	}
}

func TestConvertRatExact(t *testing.T) {
	got, err := Convert(Rat, false, "1", "kg", "[lb_av]")
	assert.Check(t, err == nil, "%v", err)
	// The exact fraction round-trips through big.Rat unchanged.
	r, ok := new(big.Rat).SetString(got)
	assert.Check(t, ok, "SetString(%q) failed", got)
	assert.Check(t, r.RatString() == got, "round-trip = %q, want %q", r.RatString(), got)
	want, _ := new(big.Rat).SetString("100000000/45359237")
	assert.Check(t, r.Cmp(want) == 0, "%q != 100000000/45359237", got)
}

func TestConvertCaseInsensitive(t *testing.T) {
	for _, f := range []Format{Float64, Rat, Decimal} {
		got, err := Convert(f, true, "100", "CEL", "[DEGF]")
		if !assert.Check(t, err == nil, "format %d: %v", f, err) {
			continue
		}
		assert.Check(t, got == "212", "format %d: got %q, want %q", f, got, "212")
	}
	// CEL only exists in the case-insensitive alphabet.
	_, err := Convert(Float64, false, "100", "CEL", "[DEGF]")
	assert.Check(t, err != nil, "case-sensitive CEL should fail")
}

func TestConvertErrors(t *testing.T) {
	cases := []struct {
		name            string
		format          Format
		value, from, to string
		contains        string
	}{
		{"float64 malformed value", Float64, "abc", "m", "cm", `"abc"`},
		{"rat malformed value", Rat, "abc", "m", "cm", `"abc"`},
		{"decimal malformed value", Decimal, "abc", "m", "cm", `"abc"`},
		{"unknown source unit", Float64, "1", "nope", "m", `mu: source unit "nope"`},
		{"unknown target unit", Float64, "1", "m", "nope", `mu: target unit "nope"`},
		{"incommensurable", Float64, "1", "m", "s", ""},
	}
	for _, c := range cases {
		_, err := Convert(c.format, false, c.value, c.from, c.to)
		if !assert.Check(t, err != nil, "%s: expected error", c.name) {
			continue
		}
		if c.contains != "" {
			assert.Check(t, strings.Contains(err.Error(), c.contains),
				"%s: error %q should contain %q", c.name, err.Error(), c.contains)
		}
	}
}

func TestConvertUnknownFormat(t *testing.T) {
	_, err := Convert(Format(99), false, "1", "m", "cm")
	assert.Check(t, err != nil, "unknown format should fail")
}

func TestValidate(t *testing.T) {
	assert.Check(t, Validate(false, "kg") == nil)
	assert.Check(t, Validate(false, "m/s2") == nil)
	assert.Check(t, Validate(false, "nope") != nil)
	assert.Check(t, Validate(false, "KG") != nil) // c/s only: KG is invalid
	assert.Check(t, Validate(true, "KG") == nil)  // c/i: kilo-gram
}

func TestCommensurable(t *testing.T) {
	cases := []struct {
		a, b string
		ci   bool
		want bool
	}{
		{"m", "cm", false, true},
		{"B[W]", "W", false, true},
		{"B[W]", "V", false, false},
		{"m", "s", false, false},
		{"CEL", "[DEGF]", true, true},
	}
	for _, c := range cases {
		got, err := Commensurable(c.ci, c.a, c.b)
		if !assert.Check(t, err == nil, "Commensurable(%q, %q): %v", c.a, c.b, err) {
			continue
		}
		assert.Check(t, got == c.want, "Commensurable(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
	}
	_, err := Commensurable(false, "m", "nope")
	assert.Check(t, err != nil, "unknown unit should fail")
}

func TestConvertFloat64(t *testing.T) {
	cases := []struct {
		name     string
		ci       bool
		value    float64
		from, to string
		want     float64
		wantErr  string // empty: no error
	}{
		{"ratio", false, 1, "kg", "[lb_av]", 2.2046226218487757, ""},
		{"affine", false, 100, "Cel", "[degF]", 212, ""},
		{"special", false, 2, "B[W]", "W", 100, ""},
		{"case-insensitive", true, 100, "CEL", "[DEGF]", 212, ""},
		{"case-sensitive CEL fails", false, 100, "CEL", "[DEGF]", 0, "mu:"},
		{"unknown source unit", false, 1, "nope", "m", 0, `mu: source unit "nope"`},
		{"incommensurable", false, 1, "m", "s", 0, "mu:"},
		{"infinite input", false, math.Inf(1), "m", "cm", 0, "input value is not finite"},
		{"NaN input", false, math.NaN(), "m", "cm", 0, "input value is not finite"},
		{"overflowing result", false, 1e308, "kg", "g", 0, "result out of range"},
	}
	for _, c := range cases {
		got, err := ConvertFloat64(c.ci, c.value, c.from, c.to)
		if c.wantErr != "" {
			if assert.Check(t, err != nil, "%s: expected error", c.name) {
				assert.Check(t, strings.Contains(err.Error(), c.wantErr),
					"%s: error %q should contain %q", c.name, err.Error(), c.wantErr)
			}
			continue
		}
		if !assert.Check(t, err == nil, "%s: ConvertFloat64(%v, %q, %q): %v", c.name, c.value, c.from, c.to, err) {
			continue
		}
		assert.Check(t, got == c.want, "%s: ConvertFloat64(%v, %q, %q) = %v, want %v", c.name, c.value, c.from, c.to, got, c.want)
	}
}

// TestConvertFloat64NeverNaN pins the sentinel invariant the wasm ABI relies on: a nil error means a finite result, so
// NaN unambiguously signals failure.
func TestConvertFloat64NeverNaN(t *testing.T) {
	values := []float64{0, -0.0, 1, -1, 1e-300, 1e300, math.MaxFloat64, math.SmallestNonzeroFloat64, 2.5}
	pairs := [][2]string{
		{"kg", "[lb_av]"}, {"Cel", "[degF]"}, {"m", "cm"}, {"B[W]", "W"},
		{"mm[Hg]", "Pa"}, {"km/h", "m/s"}, {"L", "mL"}, {"kg", "g"},
	}
	for _, ci := range []bool{false, true} {
		for _, v := range values {
			for _, p := range pairs {
				got, err := ConvertFloat64(ci, v, p[0], p[1])
				if err == nil {
					assert.Check(t, !math.IsNaN(got),
						"ConvertFloat64(%v, %q, %q): nil error with NaN result", v, p[0], p[1])
				}
			}
		}
	}
}

// BenchmarkConvertFloat64 is the native baseline for the f64 fast path: number in, number out, with neither ParseFloat
// nor FormatFloat. Compare against BenchmarkConvert to see what the string boundary costs.
func BenchmarkConvertFloat64(b *testing.B) {
	cases := []struct {
		name     string
		value    float64
		from, to string
	}{
		{"hot", 1, "kg", "[lb_av]"},
		{"compound", 1, "kg.m/s2", "N"},
		{"affine", 37.5, "Cel", "[degF]"},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := ConvertFloat64(false, c.value, c.from, c.to); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkConvert is the native baseline for the wasm guest: string in, string out, the exact work cmd/muwasm asks of
// this package. It is the number npm/scripts/bench.mjs compares the guest against — mu.Convert's 8.3 ns (bench_test.go)
// takes and returns float64 and so leaves out the ParseFloat/FormatFloat that the string boundary makes mandatory,
// which for the kg->[lb_av] pair is most of the cost.
func BenchmarkConvert(b *testing.B) {
	cases := []struct{ name, value, from, to string }{
		{"hot", "1", "kg", "[lb_av]"},
		{"compound", "1", "kg.m/s2", "N"},
		{"affine", "37.5", "Cel", "[degF]"},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := Convert(Float64, false, c.value, c.from, c.to); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
