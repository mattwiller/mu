package apd

import (
	"testing"

	"github.com/cockroachdb/apd/v3"
)

func BenchmarkConvertDecimal(b *testing.B) {
	d := apd.New(1, 0)
	var sink *apd.Decimal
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
// digits and is orders of magnitude dearer than the ratio path. It is here to make a precision change's cost visible.
func BenchmarkConvertDecimalSpecial(b *testing.B) {
	d := apd.New(94, 0)
	var sink *apd.Decimal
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
