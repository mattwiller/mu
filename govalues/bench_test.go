package govalues

import (
	"testing"

	"github.com/govalues/decimal"
)

func benchConvert(b *testing.B, d decimal.Decimal, from, to string) {
	var sink decimal.Decimal
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := Convert(d, from, to)
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	_ = sink
}

// BenchmarkConvertDecimal is the linear baseline: a single multiplication by a cached coefficient.
func BenchmarkConvertDecimal(b *testing.B) {
	benchConvert(b, decimal.One, "kg", "[lb_av]")
}

// BenchmarkConvertDecimalSpecial covers the float64-function path with a prefixed end: the value between the ends is
// an exact rational, and the result is rounded to decimal once.
func BenchmarkConvertDecimalSpecial(b *testing.B) {
	benchConvert(b, decimal.MustNew(94, 0), "dB[SPL]", "Pa")
}

// BenchmarkConvertDecimalSpecialPlain is the same path with no prefix and a magnitude ratio of 1, so it isolates the
// float64 round trip and the final rounding. 18 B is 1E18, near the top of decimal's range.
func BenchmarkConvertDecimalSpecialPlain(b *testing.B) {
	benchConvert(b, decimal.MustNew(18, 0), "B", "1")
}

// BenchmarkConvertDecimalSpecialInverse runs the path the other way, through the inverse function and its check that
// a zero result did not come from a rounded argument.
func BenchmarkConvertDecimalSpecialInverse(b *testing.B) {
	benchConvert(b, decimal.One, "Pa", "dB[SPL]")
}
