package mu

import (
	"errors"
	"math/big"
	"strconv"
	"strings"
)

const maxCodeLength = 255
const maxParenDepth = 10

var oversizeCodeMsg = "code exceeded maximum size (" + strconv.FormatInt(maxCodeLength, 10) + ")"

func parse(code string, t *dataSet, ci bool) (canonical, string, error) {
	if code == "" {
		return canonical{}, "", parseErr(code, 0, ErrSyntax, "empty unit expression")
	}
	if len(code) > maxCodeLength {
		return canonical{}, "", parseErr(code, maxCodeLength+1, ErrSyntax, oversizeCodeMsg)
	}
	for i := 0; i < len(code); i++ {
		if code[i] > 127 {
			return canonical{}, "", parseErr(code, i, ErrSyntax, "non-ASCII character")
		}
	}
	p := parser{t: t, s: code, ci: ci}
	c, err := p.parseTerm()
	if err != nil {
		return canonical{}, "", err
	}
	if p.i < len(p.s) {
		return canonical{}, "", parseErr(code, p.i, ErrSyntax, "unbalanced ')'")
	}
	if len(p.edits) == 0 {
		return c, code, nil
	}
	// Edits are recorded left to right and never overlap.
	var b strings.Builder
	b.Grow(len(code))
	last := 0
	for _, e := range p.edits {
		b.WriteString(code[last:e.start])
		b.WriteString(e.cs)
		last = e.end
	}
	b.WriteString(code[last:])
	return c, b.String(), nil
}

func canonicalErr(code string, pos int, err error) *ParseError {
	if errors.Is(err, ErrComplexity) {
		return parseErr(code, pos, ErrComplexity, oversizeMagMsg)
	}
	return parseErr(code, pos, ErrSyntax, dimOverflowMsg)
}

// maxExponent bounds the magnitude of a literal exponent. It is the largest value a Dimension entry can hold, so every
// canonical form the package can produce is expressible as UCUM this parser accepts.
const maxExponent = 128

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// isOpOrEnd reports whether c may follow a component without an operator.
func isOpOrEnd(c byte) bool { return c == '.' || c == '/' || c == ')' }

// parser is a left-to-right UCUM expression parser (UCUM §7):
//
// term := ["/"] component { ("." | "/") component } component := annotatable [annotation] | annotation | factor | "("
// term ")" annotatable := simple-unit [exponent] simple-unit := ATOM | PREFIX ATOM exponent := ["+"|"-"] digits
// annotation := "{" any-but-braces "}" factor := digits
//
// "." and "/" are left-associative: s/4/m means ((s/4)/m).
type parser struct {
	t     *dataSet
	s     string
	i     int
	d     int
	ci    bool      // parse against the case-insensitive codes
	edits []symEdit // CI mode only: case-sensitive spelling of each symbol, in input order
}

// symEdit replaces the symbol at code[start:end] with its case-sensitive spelling.
type symEdit struct {
	start, end int
	cs         string
}

// parseTerm parses components until end of input or a closing paren.
func (p *parser) parseTerm() (canonical, error) {
	acc := identity()
	ncomp := 0
	// inv is set by the operator preceding each component. Every component
	// after the first is preceded by one, so it never carries over; only a
	// leading "/" reaches the first component.
	inv := false
	for p.i < len(p.s) && p.s[p.i] != ')' {
		if c := p.s[p.i]; c == '.' || c == '/' {
			if ncomp == 0 && c == '.' {
				return canonical{}, parseErr(p.s, p.i, ErrSyntax, "expression cannot start with '.'")
			}
			inv = c == '/'
			p.i++
			if p.i >= len(p.s) || p.s[p.i] == ')' {
				return canonical{}, parseErr(p.s, p.i, ErrSyntax, "operator not followed by a term")
			}
		}
		comp, err := p.parseComponent(inv)
		if err != nil {
			return canonical{}, err
		}
		// UCUM §23: a special unit must be the sole component of the whole
		// expression, uninverted. (A prefix or annotation is allowed.)
		if acc.sp != nil || (comp.sp != nil && (ncomp > 0 || inv)) {
			return canonical{}, parseErr(p.s, p.i, ErrSpecialContext,
				"special unit must be the sole component of the expression")
		}
		if comp.sp != nil {
			acc = comp
		} else {
			acc, err = acc.mul(comp)
			if err != nil {
				return canonical{}, canonicalErr(p.s, p.i, err)
			}
		}
		ncomp++
	}
	if ncomp == 0 {
		return canonical{}, parseErr(p.s, p.i, ErrSyntax, "empty term")
	}
	return acc, nil
}

// parseComponent parses one component: a parenthesized term, an annotation, an integer factor, or a (possibly prefixed)
// unit symbol with an optional exponent and annotation. inv is set when the component follows a "/": each kind applies
// the inversion itself, a unit symbol by negating its exponent before exponentiating — so "/m128" computes m^-128
// directly instead of overflowing int8 on the intermediate m^+128 (unit.go's pow runs before any post-hoc inversion
// could).
func (p *parser) parseComponent(inv bool) (canonical, error) {
	c := p.s[p.i]
	switch {
	case c == '{':
		pos := p.i
		if err := p.annotation(); err != nil {
			return canonical{}, err
		}
		// Standalone annotation is dimensionless and must be followed by an operator, closing paren, or end of expression
		if p.i < len(p.s) && !isOpOrEnd(p.s[p.i]) {
			return canonical{}, parseErr(p.s, pos, ErrSyntax,
				"annotation cannot start a symbol; an operator is required")
		}
		return identity(), nil
	case c == '(':
		p.d++
		if p.d > maxParenDepth {
			return canonical{}, parseErr(p.s, p.i, ErrSyntax, "exceeded maximum paren depth")
		}
		p.i++
		inner, err := p.parseTerm()
		if err != nil {
			return canonical{}, err
		}
		if p.i >= len(p.s) {
			return canonical{}, parseErr(p.s, p.i, ErrSyntax, "unbalanced '('")
		}
		p.i++ // consume ')'
		p.d--
		if p.i < len(p.s) && !isOpOrEnd(p.s[p.i]) {
			return canonical{}, parseErr(p.s, p.i, ErrSyntax,
				"')' must be followed by an operator")
		}
		if inv {
			inner, err = inner.inv()
			if err != nil {
				return canonical{}, canonicalErr(p.s, p.i, err)
			}
		}
		return inner, nil
	case isDigit(c) && !p.isTenPower():
		return p.factor(inv)
	case c == ']':
		return canonical{}, parseErr(p.s, p.i, ErrSyntax, "unbalanced ']'")
	default:
		return p.symbol(inv)
	}
}

// isTenPower reports whether the input at the current position starts with the 10* or 10^ atom, in which case the
// leading digits belong to the atom and not an integer factor.
func (p *parser) isTenPower() bool {
	return strings.HasPrefix(p.s[p.i:], "10*") || strings.HasPrefix(p.s[p.i:], "10^")
}

// factor parses an integer factor (e.g. the 4 in 4.[pi]) with an optional trailing annotation. inv inverts the factor
// for a denominator position.
func (p *parser) factor(inv bool) (canonical, error) {
	start := p.i
	for p.i < len(p.s) && isDigit(p.s[p.i]) {
		p.i++
	}
	r, ok := new(big.Rat).SetString(p.s[start:p.i])
	if !ok {
		return canonical{}, parseErr(p.s, start, ErrSyntax, "bad factor")
	}
	if r.Sign() == 0 {
		return canonical{}, parseErr(p.s, start, ErrSyntax, "zero factor")
	}
	if err := p.finishComponent("factor"); err != nil {
		return canonical{}, err
	}
	c := canonical{mag: rat{r}}
	if inv {
		// A factor is dimensionless, so only the magnitude inverts.
		c.mag = c.mag.inv()
	}
	return c, nil
}

// finishComponent consumes a component's optional trailing annotation and enforces that the component is followed by an
// operator, a closing paren, or the end of the expression. what names the component in the error message.
func (p *parser) finishComponent(what string) error {
	if p.i < len(p.s) && p.s[p.i] == '{' {
		if err := p.annotation(); err != nil {
			return err
		}
	}
	if p.i < len(p.s) && !isOpOrEnd(p.s[p.i]) {
		return parseErr(p.s, p.i, ErrSyntax, what+" must be followed by an operator")
	}
	return nil
}

// symbol lexes a unit symbol, consuming any [...] group wholesale (atom codes may contain brackets with arbitrary inner
// characters, e.g. B[10.nV]), peels a trailing exponent, and resolves the symbol atom-first, prefix-second. inv marks a
// denominator component: its exponent is negated before the power is computed, so "/ar64" evaluates ar^-64
// (representable) rather than overflowing int8 on the forward ar^+64 only to be inverted afterwards. (ar⁶⁴)⁻¹ and
// ar^-64 are the same unit; only the intermediate differs.
func (p *parser) symbol(inv bool) (canonical, error) {
	start := p.i
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == '[' {
			j := strings.IndexByte(p.s[p.i+1:], ']')
			if j < 0 {
				return canonical{}, parseErr(p.s, p.i, ErrSyntax, "unbalanced '['")
			}
			if strings.IndexByte(p.s[p.i+1:p.i+1+j], '[') >= 0 {
				return canonical{}, parseErr(p.s, p.i, ErrSyntax, "nested '['")
			}
			p.i += j + 2
			continue
		}
		if c == '.' || c == '/' || c == '(' || c == ')' || c == '{' || c == '}' {
			break
		}
		p.i++
	}
	raw := p.s[start:p.i]
	if raw == "" {
		return canonical{}, parseErr(p.s, start, ErrSyntax, "expected a unit symbol")
	}
	sym, exp, err := peelExponent(raw)
	if err != nil {
		return canonical{}, parseErr(p.s, start, ErrSyntax, err.Error())
	}
	a, pr := p.t.lookupSymbol(sym, p.ci)
	if a == nil {
		return canonical{}, parseErr(p.s, start, ErrUnknownUnit, "unknown unit "+strconv.Quote(sym))
	}
	if p.ci {
		cs := a.code
		if pr != nil {
			cs = pr.code + a.code
		}
		p.edits = append(p.edits, symEdit{start, start + len(sym), cs})
	}
	comp := p.t.lookupAtom(a)
	if pr != nil {
		if a.sp != nil {
			comp.spP = pr.value // prefix factor applies to the special value
		} else {
			comp.mag = comp.mag.mul(rat{pr.value})
		}
	}
	if exp != 1 || inv {
		if a.sp != nil {
			if exp != 1 {
				return canonical{}, parseErr(p.s, start, ErrSpecialContext,
					"special unit cannot carry an exponent")
			}
			// A special unit under "/" is rejected by parseTerm; leave comp
			// uninverted so that check sees it.
		} else {
			if inv {
				exp = -exp
			}
			comp, err = comp.pow(exp)
			if err != nil {
				return canonical{}, canonicalErr(p.s, start, err)
			}
		}
	}
	if err := p.finishComponent("unit"); err != nil {
		return canonical{}, err
	}
	return comp, nil
}

// peelExponent splits a trailing ["+"|"-"]digits exponent off a lexed symbol. No atom code ends in a bare digit outside
// brackets, so this is unambiguous.
func peelExponent(raw string) (sym string, exp int, err error) {
	i := len(raw)
	for i > 0 && isDigit(raw[i-1]) {
		i--
	}
	if i == len(raw) {
		return raw, 1, nil
	}
	j := i
	if j > 0 && (raw[j-1] == '+' || raw[j-1] == '-') {
		j--
	}
	if j == 0 {
		// The whole token is sign+digits, not a symbol with an exponent: leave it alone for symbol lookup to reject
		return raw, 1, nil
	}
	n, aerr := strconv.Atoi(raw[j:])
	if aerr != nil {
		return "", 0, errors.New("exponent out of range")
	}
	// Cap the exponent: an unbounded one is a possible DoS vector in
	// big.Int.Exp. UCUM exponents are tiny in practice (the tables and the
	// conformance suite never exceed 23), but the cap has to reach the whole
	// int8 range a Dimension exponent can hold, or Canonical.String could emit
	// an expression this parser rejects.
	if n > maxExponent || n < -maxExponent {
		return "", 0, errors.New("exponent out of range")
	}
	return raw[:j], n, nil
}

// annotation consumes a semantically-meaningless {...} group. Nested or unterminated annotations are errors.
func (p *parser) annotation() error {
	start := p.i
	// consume '{' then iterate
	for p.i++; p.i < len(p.s); p.i++ {
		c := p.s[p.i]
		if c == '}' {
			p.i++
			return nil
		} else if c == '{' {
			return parseErr(p.s, p.i, ErrSyntax, "nested annotation")
		} else if !isValidAnnotation(c) {
			return parseErr(p.s, p.i, ErrSyntax, "invalid annotation character")
		}
	}
	return parseErr(p.s, start, ErrSyntax, "unterminated annotation")
}

func isValidAnnotation(c byte) bool {
	return c > 32 && c < 127
}
