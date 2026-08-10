package dec

import (
	"math"
	"math/big"

	"github.com/mattwiller/mu"
	"github.com/shopspring/decimal"
)

// decLn10 and decLn2 are the divisors of the derived base-10 and base-2 logarithms, computed to more than Precision
// digits so they are never the limiting error term. A place count is exactly the right argument here: these are O(1)
// constants of known magnitude, not values whose exponent varies with the conversion.
var (
	decLn10, _ = decimal.NewFromInt(10).Ln(Precision + 6)
	decLn2, _  = decimal.NewFromInt(2).Ln(Precision + 6)
)

var (
	decOne = decimal.NewFromInt(1)
	// decNear1 is the half-width of the band around 1 in which ln(d) ~= d-1, so that the result's magnitude follows
	// the difference rather than d itself. It matches the threshold decimal.Ln uses to switch to its power series.
	decNear1 = decimal.New(1, -1)
	// log10e converts a natural logarithm to a decimal exponent.
	log10e = math.Log10(math.E)
)

// dec has two working ranges, and the difference between them is the difference between the two kinds of work this
// package does.
//
// minExp10 is the bottom of the transcendental range: a result whose leading digit sits this far below the point is
// out of range, and belowRange is what reports it. The bound exists because decimal.Decimal has an unbounded exponent,
// so an unguarded estimate would let a pathological input (say -100000 B) ask for a hundred-thousand-place Pow, whose
// operands widen by a term per iteration — the cost climbs superquadratically and the call never returns. 1000 covers
// float64's whole range with room to spare, and the deepest case the suite reaches (100M, 1E-300) needs ~340.
//
// minValueExp10 is the bottom of the value range, which applies to the arithmetic that merely carries a number rather
// than evaluating a function into one. A division at these depths is a single big.Int operation costing well under a
// millisecond, so there is no reason to refuse anything a caller could plausibly mean; the bound is here only to keep
// an absurd input (1E-2000000000 is a representable decimal) from asking for a gigadigit quotient. It matches
// apd.MinExponent, so the two backends agree on which values exist at all.
const (
	minExp10      = -1000
	minValueExp10 = -100000
)

// sigPlaces converts a decimal exponent into the count of decimal places that holds `sig` significant digits of a value
// of that magnitude. The result is negative for values with more than `sig` digits left of the point.
func sigPlaces(exp10 int, sig int32) int32 {
	return sig - int32(exp10) - 1
}

// sigPlacesAt is sigPlaces floored at zero, which is what the decimal library can be handed as a working precision.
//
// The floor is load-bearing rather than cosmetic. A negative count sends ExpTaylor down a divPrecision = 8 branch and
// PowWithPrecision down a similar one, so asking for fewer places than the value has integer digits — the correct
// significant-digit answer for a large value — would silently *lose* precision instead of saving work.
func sigPlacesAt(exp10 int, sig int32) int32 {
	if p := sigPlaces(exp10, sig); p > 0 {
		return p
	}
	return 0
}

// iterPlaces is sigPlacesAt for the iterative helpers — sigPow, sigExp, sigLn — whose cost climbs steeply with the
// count. It adds a cap, and the cap is deliberately set where an in-range value can never reach it: belowRange having
// passed means the exponent is above minExp10, which makes the derived count strictly less than this bound. So the cap
// never rounds a result anyone asked for; it is there so that a caller who forgets the belowRange guard degrades
// instead of hanging.
//
// Deriving the cap rather than fixing it is what keeps "Precision significant digits at any magnitude in range" true.
// A cap fixed at 1000 places would bind from 1E-968 down — an ordinary conversion an errBelowRange short of the bottom
// would quietly return nine digits where 34 were promised, which is the one failure mode this package's whole
// place-count derivation exists to prevent.
func iterPlaces(exp10 int, sig int32) int32 {
	p := sigPlacesAt(exp10, sig)
	if hi := sigPlaces(minExp10, sig); p > hi {
		return hi
	}
	return p
}

// decExp10 returns floor(log10(|d|)) for a nonzero d: numDigits counts the coefficient's digits and Exponent is the
// power of ten it is scaled by, so their sum less one is the exponent of the leading digit.
func decExp10(d decimal.Decimal) int {
	return int(int32(numDigits(d)) + d.Exponent() - 1)
}

// belowRange reports whether an estimated result exponent sits past the bottom of dec's transcendental working range,
// so that the result is not representable as far as this package is concerned. estExp10 and clampExp10 both saturate
// at minExp10 and the estimate can never come back lower, so saturation is the test.
//
// Testing it before the count is derived is the whole point. The inputs that are provably out of range are exactly the
// ones that ask for the deepest evaluation, and PowWithPrecision's fractional factor goes through ExpTaylor, whose
// operands widen by a term per iteration, so that cost climbs superquadratically. Callers short-circuit with
// errBelowRange instead, after seconds of work would have produced a zero anyway.
func belowRange(exp10 int) bool {
	return exp10 <= minExp10
}

// belowValueRange is belowRange for the cheap paths, which can carry a number far past where a transcendental function
// can be evaluated into one: only an exponent no real caller could mean is refused.
func belowValueRange(exp10 int) bool {
	return exp10 <= minValueExp10
}

// errBelowRange is what a caller gets instead of the underflowed result. Returning the zero decimal with a nil error
// would be indistinguishable from a genuine zero and would disagree with the apd backend, which carries the value
// (dec.Convert(-1200, "B", "1") against apd's 1E-1200); mu.ErrRange says which of the two happened. It wraps the
// sentinel itself rather than relying on the wrapping in applyTo/applyFrom, so errors.Is(err, mu.ErrRange) holds for
// every caller of the sig* helpers. Every one of them owes this contract: a result out of range is an error, never a
// zero.
var errBelowRange = &wrapError{"result below the working range", mu.ErrRange}

// clampExp10 floors a float64 estimate of a decimal exponent into int range. The bound is the transcendental range,
// past which belowRange short-circuits anyway, so clamping here cannot change the place count that follows.
func clampExp10(x float64) int {
	switch {
	case math.IsNaN(x):
		return 0
	case x > -minExp10:
		return -minExp10
	case x < minExp10:
		return minExp10
	}
	return int(math.Floor(x))
}

// sigDiv divides a by b keeping sig significant digits of the quotient, where DivRound alone would keep sig digits
// after the point. Dividing subtracts exponents, so the quotient's leading digit sits at exp10(a) - exp10(b) or one
// place below; taking the lower of the two makes the estimate over-provide by at most a digit and never starve.
//
// The count is uncapped within the value range, and that matters: a quotient below the transcendental range is not
// necessarily a result below it. dec.Convert(1E-1200, "1", "B") divides by 1 and then takes a logarithm, and the
// answer, -1200, is an ordinary number — the division has to carry the 1238 places the intermediate needs rather than
// round it to a zero the logarithm cannot use. Only past minValueExp10 does the quotient stop being representable, and
// that is an error rather than a flush, for the reason errBelowRange gives.
//
// A zero numerator gives zero at any place count, and a zero divisor panics in DivRound either way.
func sigDiv(a, b decimal.Decimal, sig int32) (decimal.Decimal, error) {
	if a.IsZero() || b.IsZero() {
		return a.DivRound(b, sig), nil
	}
	exp10 := decExp10(a) - decExp10(b) - 1
	if belowValueRange(exp10) {
		return decimal.Decimal{}, errBelowRange
	}
	return a.DivRound(b, sigPlacesAt(exp10, sig)), nil
}

// powClaimedGuard is the part of PowWithPrecision's internal guard that sigPow relies on. The method adds ten places
// of its own before evaluating the fractional factor; claiming half of them keeps the requested count — and Pow's cost,
// which climbs steeply with it — down while leaving five places of margin if that constant ever changes.
const powClaimedGuard int32 = 5

// sigPow raises base to exp keeping sig significant digits of the result.
//
// PowWithPrecision splits the exponent and treats the halves differently, so the count has to satisfy both. The
// integer factor is built by repeated multiplication and is exact, except for a negative exponent, which ends in a
// division at the requested places — hence the estimate over the whole result. The fractional factor is evaluated as
// exp(ln(base)*frac), and that is the term a large result would starve: the significant-digit count for 10^60.5 is
// zero places, which would leave the fractional factor with ten digits however exact the integer factor is. So the
// count is also floored at what the fractional factor's own magnitude asks for.
//
// The exponent is stripped of trailing zeros first, and that is a correctness-adjacent requirement rather than a
// tidiness one: PowWithPrecision inflates its own working precision by the exponent's digit count whenever that count
// exceeds the requested places, so a zero-padded exponent — which is exactly what ratToDecimal hands back for a
// constant like 1/10 — turns a modest place count into a several-fold slowdown.
//
// One count for both halves is also what makes a deep result expensive. When the whole part dominates, the fractional
// factor is evaluated far deeper than its own magnitude asks for — sigPow(10, -60.5) produces 110 significant digits
// where 40 were wanted, and near the bottom of the range that is the difference between microseconds and seconds.
// Splitting the exponent here and multiplying the two factors would avoid it, at the cost of owning the rounding
// PowWithPrecision currently does; it is worth doing on its own, with its own accuracy tests.
func sigPow(base, exp decimal.Decimal, sig int32) (decimal.Decimal, error) {
	exp = trimZeros(exp)
	// Past trimZeros a non-negative scale is exactly what makes the exponent an integer, so the common case reaches
	// its zero fractional part without the division that would find it.
	var frac decimal.Decimal
	if exp.Exponent() < 0 {
		_, frac = exp.QuoRem(decOne, 0)
	}
	res := estExp10(base, exp)
	// A negative base is left to PowWithPrecision's own domain check unless the exponent is an integer, since only
	// then is the underflow the reason the result is unavailable.
	if belowRange(res) && (base.Sign() > 0 || frac.IsZero()) {
		return decimal.Decimal{}, errBelowRange
	}
	p := iterPlaces(estExp10(base, frac), sig-powClaimedGuard)
	if whole := iterPlaces(res, sig); whole > p {
		p = whole
	}
	return base.PowWithPrecision(exp, p)
}

// sigExp returns e^v keeping sig significant digits: log10(e^v) is v*log10(e). A v negative enough to put the result
// past the bottom of the working range short-circuits with errBelowRange, for the reason belowRange gives.
func sigExp(v decimal.Decimal, sig int32) (decimal.Decimal, error) {
	res := clampExp10(decFloat(v) * log10e)
	if belowRange(res) {
		return decimal.Decimal{}, errBelowRange
	}
	return v.ExpTaylor(iterPlaces(res, sig))
}

// sigLn returns ln(d) keeping sig significant digits.
//
// Away from 1 the fixed count is already generous — |ln(d)| grows like the digit count of d, so a value of any
// magnitude has a logarithm of magnitude 1 to 3 — and that is the common path, left exactly as it was. Near 1 it is
// not: there ln(d) ~= d-1, so the result can sit arbitrarily far below the point while d itself sits at 1, and the
// place count has to follow the difference instead. That is also the only way a logarithm falls out of range, and it
// is why the near-1 branch carries the belowRange guard: ln(1 + 1E-1005) is 1E-1005, which dec cannot carry and must
// not return as a zero.
func sigLn(d decimal.Decimal, sig int32) (decimal.Decimal, error) {
	diff := d.Sub(decOne)
	if !diff.IsZero() && diff.Abs().LessThanOrEqual(decNear1) {
		exp10 := decExp10(diff)
		if belowRange(exp10) {
			return decimal.Decimal{}, errBelowRange
		}
		return d.Ln(iterPlaces(exp10, sig))
	}
	return d.Ln(sig)
}

// estExp10 estimates floor(log10(|base^exp|)) = floor(exp*log10(|base|)) in float64. It is within one of the true
// exponent, which the guard digits every caller carries past Precision absorb.
func estExp10(base, exp decimal.Decimal) int {
	if base.IsZero() || exp.IsZero() {
		return 0
	}
	// log10 of the mantissa where base survives the trip through float64, and of the leading digit's position where it
	// does not
	lg := math.Log10(math.Abs(decFloat(base)))
	if math.IsInf(lg, 0) || math.IsNaN(lg) {
		lg = float64(decExp10(base))
	}
	return clampExp10(decFloat(exp) * lg)
}

// decFloat is d as a float64, saturating to ±Inf and to zero exactly as float64 arithmetic does — which is what the
// estimators that call it already test for.
//
// decimal.Float64 would answer the same question, but it routes through Rat, which builds a big.Rat and a big.Int
// power of ten for the scale on every call. That is the single largest cost in an ordinary special conversion, and it
// buys nothing here: an estimate good to a digit does not need the coefficient's other thirty. Reading the coefficient
// as an int64 needs no allocation at all, and a digit count of 18 or less proves it fits — decimal.NumDigits is only
// ever one *low*, and only for coefficients below 2^53, which fit regardless.
func decFloat(d decimal.Decimal) float64 {
	if d.NumDigits() > 18 {
		f, _ := d.Float64()
		return f
	}
	return float64(d.CoefficientInt64()) * math.Pow10(int(d.Exponent()))
}

// trimZeros strips trailing zeros from d's coefficient, leaving the value unchanged.
func trimZeros(d decimal.Decimal) decimal.Decimal {
	c := d.Coefficient()
	if c.Sign() == 0 {
		return d
	}
	exp := d.Exponent()
	q, m := new(big.Int), new(big.Int)
	for {
		// 10^k divides the coefficient only if 2^k does, so the trailing binary zeros bound the trailing decimal
		// ones — and an odd coefficient, which is the common case, is answered without dividing at all.
		hi := int(c.TrailingZeroBits())
		if hi >= len(pow10) {
			hi = len(pow10) - 1
		}
		// Divisibility by a power of ten is monotone in the exponent, so the largest one that divides is a binary
		// search: a handful of divisions rather than one per digit stripped.
		lo := 0
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if q.QuoRem(c, pow10[mid], m); m.Sign() == 0 {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		if lo == 0 {
			break
		}
		c.Quo(c, pow10[lo])
		exp += int32(lo)
	}
	if exp == d.Exponent() {
		return d
	}
	return decimal.NewFromBigInt(c, exp)
}

// ratExp10 returns floor(log10(|r|)) for a nonzero r.
func ratExp10(r *big.Rat) int {
	// The difference in digit counts is within one of the true exponent and
	// errs high, so log10(|r|) lies in (e-1, e+1); the floor is e or e-1
	e := len(new(big.Int).Abs(r.Num()).String()) - len(r.Denom().String())
	if cmpPow10(r, e) < 0 {
		e--
	}
	return e
}

// cmpPow10 compares |r| with 10^e exactly.
func cmpPow10(r *big.Rat, e int) int {
	pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(e))), nil)
	p := new(big.Rat)
	if e >= 0 {
		p.SetInt(pow)
	} else {
		p.SetFrac(big.NewInt(1), pow)
	}
	return new(big.Rat).Abs(r).Cmp(p)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// roundSig rounds d to sig significant digits, half away from zero.
func roundSig(d decimal.Decimal, sig int32) decimal.Decimal {
	if d.IsZero() {
		return d
	}
	return d.Round(sigPlaces(decExp10(d), sig))
}

// pow10 holds 10^i for use as digit-count boundaries. The range should cover any realistic conversion coefficient.
var pow10 = func() []*big.Int {
	ten := big.NewInt(10)
	table := make([]*big.Int, 128)
	for i := range table {
		table[i] = new(big.Int).Exp(ten, big.NewInt(int64(i)), nil)
	}
	return table
}()

// numDigits counts the decimal digits of d's coefficient. Above the pow10 table's range it falls back to
// decimal.NumDigits(), which is off by one for a few coefficients near 10^15.
func numDigits(d decimal.Decimal) int {
	c := d.Coefficient()
	if c.Sign() == 0 {
		return 1
	}
	// Bits per decimal digit is log2(10); the quotient is the true `count` or `count - 1`
	e := int(float64(c.BitLen()) / 3.321928094887362)
	if e >= len(pow10) {
		return d.NumDigits()
	}
	if c.CmpAbs(pow10[e]) >= 0 {
		return e + 1
	}
	return e
}
