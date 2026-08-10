package mu

import (
	"math/big"
	"testing"
)

// BenchmarkConvertHot is the primary workload: Convert over a hot (from, to) pair. Acceptance: 0 allocs, < 25 ns/op.
func BenchmarkConvertHot(b *testing.B) {
	var sink float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := Convert(1, "kg", "[lb_av]")
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	_ = sink
}

// BenchmarkConvertChurn rotates through 8 pairs; with a live working set in the tens against 512 slots it should stay
// within ~2x of the hot benchmark.
func BenchmarkConvertChurn(b *testing.B) {
	pairs := [][2]string{
		{"kg", "[lb_av]"}, {"Cel", "[degF]"}, {"m", "cm"}, {"mm[Hg]", "Pa"},
		{"[in_i]", "m"}, {"km/h", "m/s"}, {"J", "N.m"}, {"L", "mL"},
	}
	var sink float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := pairs[i%len(pairs)]
		v, err := Convert(1, p[0], p[1])
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	_ = sink
}

// BenchmarkConvertParallel confirms the lock-free tables do not serialize readers.
func BenchmarkConvertParallel(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := Convert(1, "kg", "[lb_av]"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkConvertAffine is the second hot shape: a temperature conversion.
func BenchmarkConvertAffine(b *testing.B) {
	var sink float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := Convert(37.5, "Cel", "[degF]")
		if err != nil {
			b.Fatal(err)
		}
		sink = v
	}
	_ = sink
}

func BenchmarkConvertRat(b *testing.B) {
	x := big.NewRat(1, 1)
	z := new(big.Rat)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ConvertRat(z, x, "kg", "[lb_av]"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParse(b *testing.B) {
	b.Run("cached/simple", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := Parse("m"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cached/compound", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := Parse("kg.m/s2"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cold/compound", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := caseSensitiveState.parse("kg.m/s2"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cold/complex", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := caseSensitiveState.parse("4.[pi].10*-7.N/A2"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkNewConverterCold(b *testing.B) {
	from, err := caseSensitiveState.parse("kg")
	if err != nil {
		b.Fatal(err)
	}
	to, err := caseSensitiveState.parse("[lb_av]")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := newConverter(from, to); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTableInit(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		freshTables()
	}
}
