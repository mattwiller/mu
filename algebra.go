package mu

import (
	"errors"
	"strconv"
	"strings"
)

// term is one factor of a unit's code: a code and the exponent it carries.
type term struct {
	code string
	exp  int
}

// factors returns u's code broken into exponentiable factors. A computed unit carries its own; a parsed one is a single
// factor — its symbol and exponent when the code is one symbol, the whole code opaquely otherwise.
func (u *Unit) factors() []term {
	if u.terms != nil {
		return u.terms
	}
	if u.cs == "1" {
		return nil
	}
	if simpleCode(u.cs) {
		if sym, exp, err := peelExponent(u.cs); err == nil {
			return []term{{sym, exp}}
		}
	}
	return []term{{u.cs, 1}}
}

// simpleCode reports whether code is a single unit symbol: one that composes into a larger expression without
// parentheses and can carry an exponent. A bracketed atom code may contain any character, including the operators
// (B[10.nV]), so brackets are skipped.
func simpleCode(code string) bool {
	if code == "" {
		return false
	}
	for i := 0; i < len(code); i++ {
		switch code[i] {
		case '[':
			j := strings.IndexByte(code[i:], ']')
			if j < 0 {
				return false
			}
			i += j
		case '.', '/', '(', ')', '{', '}', ']':
			return false
		}
	}
	return true
}

// canExponent reports whether code can take a trailing exponent; for example, 4^2 has to be written "4.4", not "42".
func canExponent(code string) bool {
	if !simpleCode(code) {
		return false
	}
	for i := 0; i < len(code); i++ {
		if !isDigit(code[i]) {
			return true
		}
	}
	return false
}

// mergeTerms concatenates two factorizations, summing the exponents of equal codes and dropping those that cancel.
// Order of first appearance is kept, so a result reads in the order it was built. The inputs are not modified.
func mergeTerms(a, b []term) []term {
	out := make([]term, 0, len(a)+len(b))
	add := func(t term) {
		if t.exp == 0 {
			return
		}
		for i := range out {
			if out[i].code == t.code {
				out[i].exp += t.exp
				return
			}
		}
		out = append(out, t)
	}
	for _, t := range a {
		add(t)
	}
	for _, t := range b {
		add(t)
	}
	kept := out[:0]
	for _, t := range out {
		if t.exp != 0 {
			kept = append(kept, t)
		}
	}
	return kept
}

// scaleTerms raises a factorization to the nth power. The input is not modified.
func scaleTerms(ts []term, n int) []term {
	out := make([]term, 0, len(ts))
	if n == 0 {
		return out
	}
	for _, t := range ts {
		out = append(out, term{t.code, t.exp * n})
	}
	return out
}

// renderTerms writes a factorization as a UCUM expression: the positive exponents first, then every negative one with
// its own "/", since UCUM's operators are left-associative.
func renderTerms(ts []term) string {
	if len(ts) == 1 && ts[0].exp == 1 {
		return ts[0].code
	}
	var b strings.Builder
	first := true
	for _, t := range ts {
		if t.exp > 0 {
			writeFactor(&b, t.code, t.exp, &first, false)
		}
	}
	if first {
		// Nothing in the numerator: add explicit "1" for readability
		b.WriteByte('1')
		first = false
	}
	for _, t := range ts {
		if t.exp < 0 {
			writeFactor(&b, t.code, -t.exp, &first, true)
		}
	}
	return b.String()
}

// writeFactor appends code raised to e (e > 0) to b, in the denominator when den is set. An exponent past what the
// parser accepts is split across repeated factors, as is any exponent on a code that cannot carry one.
func writeFactor(b *strings.Builder, code string, e int, first *bool, den bool) {
	chunk := 1
	if canExponent(code) {
		chunk = maxExponent - 1
	}
	for e > 0 {
		k := min(e, chunk)
		if den {
			b.WriteByte('/')
		} else if !*first {
			b.WriteByte('.')
		}
		b.WriteString(wrapCode(code, !den && *first))
		if k > 1 {
			b.WriteString(strconv.Itoa(k))
		}
		*first = false
		e -= k
	}
}

// wrapCode parenthesizes a code that is not a single symbol so it composes as one factor. A leading numerator factor
// needs them only if it opens with "/".
func wrapCode(code string, lead bool) string {
	if simpleCode(code) || (lead && len(code) > 0 && code[0] != '/') {
		return code
	}
	return "(" + code + ")"
}

// checkOperand rejects the operands unit algebra cannot take: the nil or zero Unit, and special units, which UCUM
// forbids from combining with anything.
func checkOperand(u *Unit, side string) error {
	if u == nil || u.can.mag.rat == nil {
		return errors.New("mu: " + side + " operand is not a parsed unit")
	}
	if u.can.sp != nil {
		return &wrapError{"mu: special unit not allowed in this context: " + side + " operand " + strconv.Quote(u.code) + " is a special unit", ErrSpecialContext}
	}
	return nil
}

// composed builds the Unit for a computed canonical form, capping the composed code at the parser's length limit so
// that every algebra result re-parses.
func composed(c canonical, ts []term) (*Unit, error) {
	code := renderTerms(ts)
	if len(code) > maxCodeLength {
		return nil, &wrapError{"mu: expression too complex: composed " + oversizeCodeMsg, ErrComplexity}
	}
	return &Unit{code: code, cs: code, can: c, terms: ts}, nil
}

// Mul returns the product of u and v: the unit of a quantity in u times one in v. It returns [ErrSpecialContext] if
// either is a special unit, [ErrSyntax] if a dimension exponent goes out of range, or [ErrComplexity] if the magnitude
// or composed code exceeds its budget.
func (u *Unit) Mul(v *Unit) (*Unit, error) {
	if err := checkOperand(u, "left"); err != nil {
		return nil, err
	}
	if err := checkOperand(v, "right"); err != nil {
		return nil, err
	}
	c, err := u.can.mul(v.can)
	if err != nil {
		return nil, err
	}
	return composed(c, mergeTerms(u.factors(), v.factors()))
}

// Div returns the quotient of u by v, the unit of a quantity in u divided by one in v. Errors are the same as
// [Unit.Mul].
func (u *Unit) Div(v *Unit) (*Unit, error) {
	if err := checkOperand(u, "left"); err != nil {
		return nil, err
	}
	if err := checkOperand(v, "right"); err != nil {
		return nil, err
	}
	inv, err := v.can.inv()
	if err != nil {
		return nil, err
	}
	c, err := u.can.mul(inv)
	if err != nil {
		return nil, err
	}
	return composed(c, mergeTerms(u.factors(), scaleTerms(v.factors(), -1)))
}

// Pow returns u raised to the nth power. n is limited to ±128, the largest exponent a UCUM expression can carry;
// outside that range it returns [ErrSyntax]. A special operand always returns [ErrSpecialContext], since UCUM forbids
// exponents on special units. A magnitude or composed code past its budget returns [ErrComplexity].
func (u *Unit) Pow(n int) (*Unit, error) {
	if err := checkOperand(u, "unit"); err != nil {
		return nil, err
	}
	if n < -maxExponent || n > maxExponent {
		return nil, &wrapError{"mu: invalid unit expression: exponent " + strconv.Itoa(n) + " out of range", ErrSyntax}
	}
	c, err := u.can.pow(n)
	if err != nil {
		return nil, err
	}
	return composed(c, scaleTerms(u.factors(), n))
}

// FromCanonical builds a [Unit] from a canonical form, so one computed or stored elsewhere can be fed back into a
// [Converter]. The unit's code is the canonical expression with its exact magnitude in front, e.g. "1000.g" for the
// canonical form of kg.
//
// It returns [ErrSpecialContext] for a special unit's canonical form, since that describes the function's defining
// unit, not the unit itself; keep the original Unit for those. It returns [ErrComplexity] when that code would exceed
// the parser's 255-byte length limit, so every unit it returns re-parses.
func FromCanonical(c Canonical) (*Unit, error) {
	if c.c.mag.rat == nil {
		return nil, errors.New("mu: invalid canonical form")
	}
	if c.c.sp != nil {
		return nil, &wrapError{"mu: special unit not allowed in this context: canonical form of a special unit", ErrSpecialContext}
	}
	if c.c.mag.rat.Sign() <= 0 {
		return nil, &wrapError{"mu: invalid unit expression: canonical magnitude is not positive", ErrSyntax}
	}
	code := canonicalCode(c)
	if len(code) > maxCodeLength {
		return nil, &wrapError{"mu: expression too complex: canonical " + oversizeCodeMsg, ErrComplexity}
	}
	return &Unit{code: code, cs: code, can: c.c}, nil
}

// canonicalCode renders a canonical form as a UCUM expression that carries its magnitude: the numerator as a leading
// integer factor and the denominator as a division by one, both of which UCUM's grammar allows anywhere a component
// does.
func canonicalCode(c Canonical) string {
	base := c.String()
	if c.c.mag.isOne() {
		return base
	}
	var b strings.Builder
	b.WriteString(c.c.mag.rat.Num().String())
	if d := c.c.mag.rat.Denom(); d.Cmp(intOne) != 0 {
		b.WriteByte('/')
		b.WriteString(d.String())
	}
	if base != "1" {
		b.WriteByte('.')
		b.WriteString(base)
	}
	return b.String()
}
