package govalues

import (
	"strings"

	"github.com/govalues/decimal"
	"github.com/mattwiller/mu"
	"github.com/mattwiller/mu/internal/cache"
)

// CaseMode selects which alphabet of UCUM codes to parse against — case-sensitive or case-insensitive, never a mixture.
// It mirrors mu.CaseMode: opaque and copy-safe, with zero value [CaseSensitive].
type CaseMode struct {
	s *modeState
}

// modeState pairs the root mode this one parses through with this mode's own cache of decimal converters. The decimal
// cache is bounded independently, so it cannot grow without bound as the root cache evicts entries.
type modeState struct {
	m          mu.CaseMode
	converters cache.Cache[*Converter]
}

var (
	caseSensitiveState   = &modeState{}
	caseInsensitiveState = &modeState{m: mu.CaseInsensitive}
)

var (
	// CaseSensitive parses expressions against the case-sensitive UCUM codes only. The zero [CaseMode] value behaves
	// identically.
	CaseSensitive = CaseMode{}

	// CaseInsensitive parses expressions against the case-insensitive UCUM codes, matched in any casing: "KM", "kM"
	// and "Km" all parse as "km".
	CaseInsensitive = CaseMode{s: caseInsensitiveState}
)

// state resolves the receiver to its underlying state, mapping the zero value to the case-sensitive singleton.
func (m CaseMode) state() *modeState {
	if m.s == nil {
		return caseSensitiveState
	}
	return m.s
}

// Convert converts d from one unit to another in this mode.
func (m CaseMode) Convert(d decimal.Decimal, from, to string) (decimal.Decimal, error) {
	c, err := m.state().converter(from, to)
	if err != nil {
		return decimal.Decimal{}, err
	}
	return c.Convert(d)
}

// NewConverter returns the shared, immutable decimal converter for the (from, to) pair in this mode.
func (m CaseMode) NewConverter(from, to string) (*Converter, error) {
	return m.state().converter(from, to)
}

// converter returns the decimal converter for the (from, to) pair, building and caching it on a miss. Cache keys are
// cloned because callers may pass strings that alias a reused buffer.
func (s *modeState) converter(from, to string) (*Converter, error) {
	if e, ok := s.converters.Load(from, to); ok {
		return e.V, e.Err
	}
	from, to = strings.Clone(from), strings.Clone(to)
	conv, err := s.buildConverter(from, to)
	s.converters.Store(from, to, conv, err)
	return conv, err
}

// buildConverter goes through the root mode's own cached converter and wraps it, so parsing and the exact-rational core
// are built once per (from, to) across both packages.
func (s *modeState) buildConverter(from, to string) (*Converter, error) {
	c, err := s.m.NewConverter(from, to)
	if err != nil {
		return nil, err
	}
	return wrapConverter(c), nil
}
