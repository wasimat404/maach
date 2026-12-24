package inventory

// Span is a range a store gives for something it cannot state exactly: from
// Min to Max, both included. The two may be equal.
type Span struct {
	Min int16 `json:"min"`
	Max int16 `json:"max"`
}

// Limits on what a store may say of a cut.
const (
	// A cut leaves between 1% and 100% of the weight paid for.
	MaxAfterCutPercent = 100
	// MaxPiecesPerKg is far above any real count; kucho chingri runs to a few
	// hundred to the kilogram.
	MaxPiecesPerKg = 500
)

// spanFrom reads a range out of its two columns. Both are set or neither is;
// the table sees to that.
func spanFrom(low, high *int16) *Span {
	if low == nil || high == nil {
		return nil
	}
	return &Span{Min: *low, Max: *high}
}

// SpanFrom is spanFrom for the other packages that read a cut's columns.
func SpanFrom(low, high *int16) *Span { return spanFrom(low, high) }

// ends returns a range as its two columns, nil for a range not given.
func (s *Span) ends() (low, high *int16) {
	if s == nil {
		return nil, nil
	}
	return &s.Min, &s.Max
}

// Ends returns a range as its two columns, nil for a range not given.
func (s *Span) Ends() (low, high *int16) { return s.ends() }

// within reports whether the range runs upwards and lies between 1 and most.
func (s *Span) within(most int16) bool {
	return s == nil || (s.Min >= 1 && s.Min <= s.Max && s.Max <= most)
}
