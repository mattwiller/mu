package mu

import (
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// Dimension is a unit's exponent vector over the UCUM base dimensions. The zero value is dimensionless. It is
// comparable with `==` and can be used as a map key.
type Dimension struct{ v [7]int8 }

// BaseDimension represents one of the UCUM base dimensions.
type BaseDimension int

// The seven UCUM base dimensions, in the order [Dimension] indexes them.
const (
	Length BaseDimension = iota
	Time
	Mass
	PlaneAngle
	Temperature
	ElectricCharge
	LuminousIntensity
)

// Exp returns the exponent of base b, or 0 if b is not a base dimension.
func (d Dimension) Exp(b BaseDimension) int {
	if b < 0 || int(b) >= len(d.v) {
		return 0
	}
	return int(d.v[b])
}

// IsDimensionless reports whether d has no exponent on any base.
func (d Dimension) IsDimensionless() bool { return d == Dimension{} }

// dimIndex maps the UCUM dim attribute to a vector index.
func dimIndex(d string) (int, bool) {
	switch d {
	case "L":
		return int(Length), true
	case "T":
		return int(Time), true
	case "M":
		return int(Mass), true
	case "A":
		return int(PlaneAngle), true
	case "C":
		return int(Temperature), true
	case "Q":
		return int(ElectricCharge), true
	case "F":
		return int(LuminousIntensity), true
	}
	return 0, false
}

// arbTerm is one arbitrary-unit factor of a canonical form: the atom's unique id raised to exp.
// Terms are kept sorted by id.
type arbTerm struct {
	id  int32
	exp int8
}

// canonical is the fully reduced form of a unit expression.
type canonical struct {
	// mag and dim are relative to the base units, or represent gamma for a special unit
	mag rat       // magnitude
	dim Dimension // dimension

	arb []arbTerm // arbitrary-unit factors, if applicable

	sp  *specialFunc
	spP *big.Rat // prefix factor (nil means 1)
}

// rat is an immutable rational: no method mutates the underlying big.Rat, and the pointer never escapes the package
// except through an explicit copy. This lets arithmetic with a 1 operand return the other operand's pointer shared,
// rather than allocating a copy.
type rat struct{ rat *big.Rat }

var ratOne = rat{big.NewRat(1, 1)}
var intOne = big.NewInt(1)

// isOne reports whether a == 1, alloc-free since rats are normalized.
func (a rat) isOne() bool {
	return a.rat.IsInt() && a.rat.Num().Cmp(intOne) == 0
}

func (a rat) mul(b rat) rat {
	if a.isOne() {
		return b
	}
	if b.isOne() {
		return a
	}
	return rat{new(big.Rat).Mul(a.rat, b.rat)}
}

func (a rat) quo(b rat) rat {
	if b.isOne() {
		return a
	}
	return rat{new(big.Rat).Quo(a.rat, b.rat)}
}

func (a rat) sub(b rat) rat { return rat{new(big.Rat).Sub(a.rat, b.rat)} }

func (a rat) inv() rat {
	if a.isOne() {
		return a
	}
	return rat{new(big.Rat).Inv(a.rat)}
}

// pow returns a^e for e >= 0.
func (a rat) pow(e int64) rat {
	if e == 1 || a.isOne() {
		return a
	}
	exp := big.NewInt(e)
	return rat{new(big.Rat).SetFrac(
		new(big.Int).Exp(a.rat.Num(), exp, nil),
		new(big.Int).Exp(a.rat.Denom(), exp, nil),
	)}
}

func (a rat) cmp(b rat) int            { return a.rat.Cmp(b.rat) }
func (a rat) float64() (float64, bool) { return a.rat.Float64() }

// bitLen is the magnitude's total bit length, which is bounded by maxMagnitudeBits.
func (a rat) bitLen() int {
	return a.rat.Num().BitLen() + a.rat.Denom().BitLen()
}

// copy returns a fresh *big.Rat the caller owns.
func (a rat) copy() *big.Rat { return new(big.Rat).Set(a.rat) }

func identity() canonical {
	return canonical{mag: ratOne}
}

// toInt8 narrows a computed dimension or arbitrary-unit exponent, reporting overflow rather than silently wrapping.
func toInt8(v int) (int8, error) {
	if v < math.MinInt8 || v > math.MaxInt8 {
		return 0, errDimOverflow
	}
	return int8(v), nil
}

// maxMagnitudeBits bounds the total bit length of a canonical magnitude. The largest magnitude in the UCUM tables is
// Avogadro's number at ~90 bits, so this leaves ample headroom while keeping composed expressions from exploding.
const maxMagnitudeBits = 2048

var oversizeMagMsg = "magnitude exceeded maximum size (" + strconv.Itoa(maxMagnitudeBits) + " bits)"

// mul returns a*b. The receiver and argument are not modified.
func (a canonical) mul(b canonical) (canonical, error) {
	mag := a.mag.mul(b.mag)
	if mag.bitLen() > maxMagnitudeBits {
		return canonical{}, errMagnitudeOverflow
	}
	r := canonical{
		mag: mag,
		sp:  a.sp,
		spP: a.spP,
	}
	for i := range r.dim.v {
		d, err := toInt8(int(a.dim.v[i]) + int(b.dim.v[i]))
		if err != nil {
			return canonical{}, err
		}
		r.dim.v[i] = d
	}
	arb, err := mergeArb(a.arb, b.arb)
	if err != nil {
		return canonical{}, err
	}
	r.arb = arb
	return r, nil
}

// inv returns 1/c. The negation is checked: a dimension or arbitrary-unit exponent of -128 has no representable inverse
// (+128 overflows int8), which is errDimOverflow rather than a silent wrap.
func (c canonical) inv() (canonical, error) {
	r := canonical{
		mag: c.mag.inv(),
		arb: slices.Clone(c.arb),
		sp:  c.sp,
		spP: c.spP,
	}
	for i := range r.dim.v {
		d, err := toInt8(-int(c.dim.v[i]))
		if err != nil {
			return canonical{}, err
		}
		r.dim.v[i] = d
	}
	for i := range r.arb {
		x, err := toInt8(-int(r.arb[i].exp))
		if err != nil {
			return canonical{}, err
		}
		r.arb[i].exp = x
	}
	return r, nil
}

// pow returns c^n for a small integer n. Only valid for ratio canonicals (special units with an exponent are rejected
// by the parser before this).
func (c canonical) pow(n int) (canonical, error) {
	if n == 1 {
		return c, nil
	}
	r := canonical{}
	// Arbitrary terms always carry a non-zero exponent, so n == 0 is the only
	// way they can cancel — and they must, or [AU]0 would stay incommensurable
	// with unity.
	if n != 0 {
		r.arb = slices.Clone(c.arb)
	}
	neg := n < 0
	e := n
	if neg {
		e = -e
	}
	m := c.mag
	if neg {
		m = m.inv()
	}
	r.mag = m.pow(int64(e))
	if r.mag.bitLen() > maxMagnitudeBits {
		return canonical{}, errMagnitudeOverflow
	}
	for i := range r.dim.v {
		d, err := toInt8(int(c.dim.v[i]) * n)
		if err != nil {
			return canonical{}, err
		}
		r.dim.v[i] = d
	}
	for i := range r.arb {
		x, err := toInt8(int(c.arb[i].exp) * n)
		if err != nil {
			return canonical{}, err
		}
		r.arb[i].exp = x
	}
	return r, nil
}

// mergeArb merges two sorted arbitrary-term slices, summing exponents of equal ids and dropping zero-exponent terms.
// The sum is checked: like a dimension exponent, an arbitrary-unit exponent leaving int8 range is errDimOverflow rather
// than a silent wrap.
func mergeArb(a, b []arbTerm) ([]arbTerm, error) {
	if len(a) == 0 {
		return b, nil
	}
	if len(b) == 0 {
		return a, nil
	}
	out := make([]arbTerm, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i].id < b[j].id:
			out = append(out, a[i])
			i++
		case a[i].id > b[j].id:
			out = append(out, b[j])
			j++
		default:
			e, err := toInt8(int(a[i].exp) + int(b[j].exp))
			if err != nil {
				return nil, err
			}
			if e != 0 {
				out = append(out, arbTerm{a[i].id, e})
			}
			i++
			j++
		}
	}
	out = append(out, a[i:]...)
	out = append(out, b[j:]...)
	return out, nil
}

// equal reports whether two canonical forms are identical.
func (a canonical) equal(b canonical) bool {
	return a.mag.cmp(b.mag) == 0 &&
		a.dim == b.dim &&
		slices.Equal(a.arb, b.arb) &&
		a.sp == b.sp &&
		ratEq(a.spP, b.spP)
}

func ratEq(a, b *big.Rat) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Cmp(b) == 0
}

// commensurable reports whether values in canonical a can be expressed in canonical b.
func (a canonical) commensurable(b canonical) bool {
	return a.dim == b.dim && slices.Equal(a.arb, b.arb)
}

// baseCodes are the atom codes of the UCUM base units, indexed by the dimension they carry.
var baseCodes = [7]string{"m", "s", "g", "rad", "K", "C", "cd"}

// Canonical is a unit expression reduced to UCUM base units: an exact magnitude, a dimension vector, and any
// arbitrary-unit factors. Two units convert exactly when their canonical forms are commensurable, and the ratio of
// their magnitudes is the conversion factor.
//
// For a special unit (defined by a function rather than a ratio, such as Cel or B[W]) the canonical form is that of the
// function's defining unit, not a linear equivalent: Cel canonicalizes to K with magnitude 1, but 1 Cel is not 1 K.
// [Unit.IsSpecial] reports this.
//
// Canonical is a value type, safe to copy and share across goroutines.
type Canonical struct {
	c canonical
}

// Magnitude returns the exact magnitude relative to the base units named by String, as a fresh *big.Rat the caller
// owns: a value of 1 in this unit is Magnitude of them.
func (c Canonical) Magnitude() *big.Rat {
	if c.c.mag.rat == nil {
		return nil
	}
	return c.c.mag.copy()
}

// Float64 returns the magnitude as a float64, rounded to nearest. A magnitude too large returns
// ±Inf and one too small returns 0; use Magnitude for the exact value.
func (c Canonical) Float64() float64 {
	if c.c.mag.rat == nil {
		return 0
	}
	f, _ := c.c.mag.float64()
	return f
}

// Dimension returns the exponent vector over the UCUM base dimensions.
func (c Canonical) Dimension() Dimension { return c.c.dim }

// IsSpecial reports whether the unit is defined by a function rather than a ratio; the canonical form then describes
// the function's defining unit, not a linear equivalent.
func (c Canonical) IsSpecial() bool { return c.c.sp != nil }

// IsArbitrary reports whether the canonical form carries arbitrary-unit factors.
func (c Canonical) IsArbitrary() bool { return len(c.c.arb) != 0 }

// ArbitraryUnits returns the codes of the arbitrary units the canonical form carries, in the order String prints them,
// or nil if there are none.
func (c Canonical) ArbitraryUnits() []string {
	if len(c.c.arb) == 0 {
		return nil
	}
	t := getTables()
	out := make([]string, len(c.c.arb))
	for i, a := range c.c.arb {
		out[i] = t.arbCodes[a.id]
	}
	return out
}

// Equal reports whether two canonical forms are identical: same magnitude, dimension, arbitrary terms, etc.
func (c Canonical) Equal(o Canonical) bool {
	if c.c.mag.rat == nil || o.c.mag.rat == nil {
		return c.c.mag.rat == nil && o.c.mag.rat == nil
	}
	return c.c.equal(o.c)
}

// Commensurable reports whether values in one unit can be expressed in the other: equal dimensions and arbitrary-unit
// terms, but possibly different magnitude.
func (c Canonical) Commensurable(o Canonical) bool { return c.c.commensurable(o.c) }

// String renders the canonical form as a UCUM expression in base units, e.g. "g/m4/s" for mm[Hg].min/L, without magnitude
// (see [Canonical.Magnitude]), and "1" for a dimensionless unit.
func (c Canonical) String() string {
	var b strings.Builder
	num, den := 0, 0
	// An exponent of -128 can't go in the denominator, since "s128" would parse as
	// +128 first and overflow int8.  Write as a signed numerator factor instead
	emit := func(code string, e int8) {
		if e <= 0 && e != math.MinInt8 {
			if e < 0 {
				den++
			}
			return
		}
		if num > 0 {
			b.WriteByte('.')
		}
		num++
		b.WriteString(code)
		if e > 1 || e == math.MinInt8 {
			b.WriteString(strconv.Itoa(int(e)))
		}
	}
	for i, e := range c.c.dim.v {
		emit(baseCodes[i], e)
	}
	arbCodes := c.ArbitraryUnits()
	for i, a := range c.c.arb {
		emit(arbCodes[i], a.exp)
	}
	if num == 0 {
		b.WriteByte('1')
	}
	if den == 0 {
		return b.String()
	}
	emitDen := func(code string, e int8) {
		if e >= 0 || e == math.MinInt8 {
			return
		}
		b.WriteByte('/')
		b.WriteString(code)
		if e < -1 {
			// Widen before negating: -int8(-128) overflows
			b.WriteString(strconv.Itoa(-int(e)))
		}
	}
	for i, e := range c.c.dim.v {
		emitDen(baseCodes[i], e)
	}
	for i, a := range c.c.arb {
		emitDen(arbCodes[i], a.exp)
	}
	return b.String()
}

// Unit is the parsed form of a UCUM unit expression, immutable and safe for concurrent use.
// Copies handed out by [Parse] are shared from a cache.
type Unit struct {
	code string
	cs   string // code in the case-sensitive alphabet; equal to code unless parsed case-insensitively
	can  canonical

	// terms is the factorization of a unit built by Mul, Div or Pow, spelled in the case-sensitive alphabet and kept so
	// that further composition can cancel out. Built on demand in the algebra methods.
	terms []term
}

// String returns the unit's UCUM code: the code it was parsed from, or, for a unit built by Mul, Div, Pow or
// FromCanonical, a code composed from the operands' case-sensitive spellings, which [Parse] (case-sensitive) reads back
// to the same canonical form whichever mode the operands were parsed in.
func (u *Unit) String() string { return u.code }

// Expanded returns u reduced to the UCUM base units, as an expression that carries its magnitude: "1000.g" for kg,
// "7999320000.g/m4/s" for mm[Hg].min/L. Unlike [Canonical.String], it includes the factor, and the result parses back
// to a unit that converts 1:1 with u as long as it fits the parser's 255-byte length limit; a magnitude with more
// digits than that yields a longer code that Parse rejects with ErrSyntax.
//
// A special unit's canonical form describes its defining unit, not u, so Expanded returns u's own code, in the
// case-sensitive alphabet, instead ([Unit.IsSpecial] tells the two apart). It is "1" for a dimensionless unit.
func (u *Unit) Expanded() string {
	if u.can.mag.rat == nil {
		return ""
	}
	if u.can.sp != nil {
		return u.cs
	}
	return canonicalCode(u.Canonical())
}

// Canonical returns u reduced to UCUM base units.
func (u *Unit) Canonical() Canonical { return Canonical{c: u.can} }

// Dimension returns the exponent vector over the UCUM base dimensions. For a special unit it is the dimension of the
// function's defining unit.
func (u *Unit) Dimension() Dimension { return u.can.dim }

// IsSpecial reports whether u is a special unit — one defined by a function rather than a ratio, such as Cel, [pH] or
// B[W].
func (u *Unit) IsSpecial() bool { return u.can.sp != nil }

// IsArbitrary reports whether u involves an arbitrary unit, such as [IU] or [arb'U], which are commensurable
// only with themselves.
func (u *Unit) IsArbitrary() bool { return len(u.can.arb) != 0 }

const dimOverflowMsg = "dimension exponent overflow"

var errDimOverflow = &wrapError{"mu: invalid unit expression: " + dimOverflowMsg, ErrSyntax}
var errMagnitudeOverflow = &wrapError{"mu: expression too complex: " + oversizeMagMsg, ErrComplexity}
