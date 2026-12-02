package mu

import (
	"math/big"
	"strconv"
	"strings"

	"github.com/mattwiller/mu/internal/cache"
)

// modeState is the shared, immutable-behind-the-cache state one mode variant resolves to: which alphabet to parse
// against, plus that variant's caches.
type modeState struct {
	isCaseInsensitive bool
	units             cache.Cache[*Unit]
	converters        cache.Cache[*Converter]
}

var (
	caseSensitiveState   = &modeState{}
	caseInsensitiveState = &modeState{isCaseInsensitive: true}
)

// parse parses code against this variant's alphabet, uncached. It is the miss path of lookup; tests and benchmarks use
// it to exercise the parser directly.
func (s *modeState) parse(code string) (*Unit, error) {
	c, cs, err := parse(code, getTables(), s.isCaseInsensitive)
	if err != nil {
		return nil, err
	}
	return &Unit{code: code, cs: cs, can: c}, nil
}

// lookup returns the parsed unit for code, parsing and caching on a miss.
func (s *modeState) lookup(code string) (*Unit, error) {
	if e, ok := s.units.Load(code, ""); ok {
		return e.V, e.Err
	}
	code = strings.Clone(code) // Borrow boundary: downstream uses copied string
	u, err := s.parse(code)
	s.units.Store(code, "", u, err)
	return u, err
}

// converter returns the converter for the (from, to) pair, building and caching it on a miss.
// Clones at the same borrow boundary as lookup.
func (s *modeState) converter(from, to string) (*Converter, error) {
	if e, ok := s.converters.Load(from, to); ok {
		return e.V, e.Err
	}
	from, to = strings.Clone(from), strings.Clone(to) // Borrow boundary: downstream uses copied string
	conv, err := s.buildConverter(from, to)
	s.converters.Store(from, to, conv, err)
	return conv, err
}

func (s *modeState) buildConverter(from, to string) (*Converter, error) {
	fu, err := s.lookup(from)
	if err != nil {
		return nil, &wrapError{"mu: source unit " + strconv.Quote(from) + ": " + err.Error(), err}
	}
	tu, err := s.lookup(to)
	if err != nil {
		return nil, &wrapError{"mu: target unit " + strconv.Quote(to) + ": " + err.Error(), err}
	}
	if from == to {
		return identityConverter, nil
	}
	return newConverter(fu, tu)
}

// CaseMode selects which alphabet of UCUM codes to parse against — case-sensitive or case-insensitive.
// Units parsed under either mode are interchangeable: a [Unit] from [CaseInsensitive.Parse] can be used with
// [NewConverterFromUnits] alongside one from [Parse]. Codes composed by unit algebra (Mul, Div, Pow, FromCanonical) are
// always written in the case-sensitive alphabet.
type CaseMode bool

func (m CaseMode) state() *modeState {
	if m == CaseInsensitive {
		return caseInsensitiveState
	}
	return caseSensitiveState
}

const (
	// CaseSensitive parses expressions against the case-sensitive UCUM codes
	// only — the variant FHIR's Quantity.code requires. Codes that exist
	// only in the case-insensitive alphabet ("M" for meter, "KPAL" for kPa)
	// are rejected. The zero [CaseMode] behaves identically.
	CaseSensitive = CaseMode(false)

	// CaseInsensitive parses expressions against the case-insensitive UCUM
	// codes, matched in any casing: "KM", "kM" and "Km" all parse as "km".
	// Atoms and prefixes with no case-insensitive code are unreachable here.
	CaseInsensitive = CaseMode(true)
)

// Parse parses a UCUM unit expression in this mode. The result is immutable and concurrency-safe.
func (m CaseMode) Parse(code string) (*Unit, error) {
	return m.state().lookup(code)
}

// Validate reports whether code is a valid UCUM unit expression in this mode.
func (m CaseMode) Validate(code string) error {
	_, err := m.state().lookup(code)
	return err
}

// Commensurable reports whether values in unit a can be converted to unit b: equal dimensions and equal arbitrary-unit
// terms. For a special unit the dimension compared is its defining unit's, so B[W] and W are commensurable while B[W]
// and V are not.
func (m CaseMode) Commensurable(a, b string) (bool, error) {
	s := m.state()
	ua, err := s.lookup(a)
	if err != nil {
		return false, err
	}
	ub, err := s.lookup(b)
	if err != nil {
		return false, err
	}
	return ua.can.commensurable(ub.can), nil
}

// Convert converts x from one unit to another, as a float64. It returns an error wrapping [ErrRange] when x or the
// result is not finite; see [Converter.Float64].
func (m CaseMode) Convert(x float64, from string, to string) (float64, error) {
	c, err := m.state().converter(from, to)
	if err != nil {
		return 0, err
	}
	return c.Float64(x)
}

// ConvertRat converts x from unit from to unit to, writing the result into z and returning it, following the math/big
// destination-argument convention.
func (m CaseMode) ConvertRat(z, x *big.Rat, from string, to string) (*big.Rat, error) {
	c, err := m.state().converter(from, to)
	if err != nil {
		return nil, err
	}
	return c.Rat(z, x)
}

// NewConverter returns the shared, immutable converter for the (from, to) pair in this mode.
func (m CaseMode) NewConverter(from, to string) (*Converter, error) {
	return m.state().converter(from, to)
}
