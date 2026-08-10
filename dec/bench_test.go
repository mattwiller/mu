package dec

import (
	"testing"

	"github.com/shopspring/decimal"
)

func BenchmarkConvertDecimal(b *testing.B) {
	d := decimal.New(1, 0)
	var sink decimal.Decimal
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := Convert(d, "kg", "[lb_av]")
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	_ = sink
}

// BenchmarkConvertDecimalSpecial covers the transcendental decimal path, which evaluates a logarithm at Precision
// digits and is orders of magnitude dearer than the ratio path.
//
// This case has a prefixed unit and a fractional exponent, so it runs the whole machinery: it is the most sensitive
// case in the package and the one where a change to the place-count derivation shows up largest. Read it together with
// BenchmarkConvertDecimalSpecialPlain — a change that helps only here has helped the outlier, not the path.
func BenchmarkConvertDecimalSpecial(b *testing.B) {
	d := decimal.New(94, 0)
	var sink decimal.Decimal
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := Convert(d, "dB[SPL]", "Pa")
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	_ = sink
}

// BenchmarkConvertDecimalSpecialPlain is the same path at an ordinary magnitude with no prefix: 20 B is a ratio of
// 1E20, and the whole conversion is a single Pow of a small exponent. It is the common case, and it is what keeps the
// benchmark above honest — the two moved in opposite directions when the place counts were first derived.
func BenchmarkConvertDecimalSpecialPlain(b *testing.B) {
	d := decimal.New(20, 0)
	var sink decimal.Decimal
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := Convert(d, "B", "1")
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	_ = sink
}
