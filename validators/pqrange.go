package validators

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const pqFullRange = "full"

// PQRange is an inclusive range of leaf indices of a leanXMSS key, or of slots of a
// VRF key.
//
// The key of the full range, all 2^32 indices, is the one of the specification. A key
// pruned to a smaller range is built in a time proportional to the range and is
// another key than the full one and than the key of any other range: its public key
// or root differs. The ranges are parameters of the network, like the chain ID.
type PQRange struct {
	First uint32
	Last  uint32
}

// PQFullRange is the range of all 2^32 indices: the key of the specification.
var PQFullRange = PQRange{First: 0, Last: math.MaxUint32}

// ParsePQRange parses "first:last", both included, or "full".
func ParsePQRange(s string) (PQRange, error) {
	if strings.EqualFold(strings.TrimSpace(s), pqFullRange) {
		return PQFullRange, nil
	}

	first, last, ok := strings.Cut(s, ":")
	if !ok {
		return PQRange{}, fmt.Errorf("bad range %q: want first:last or %s", s, pqFullRange)
	}

	lo, err := strconv.ParseUint(strings.TrimSpace(first), 10, 32)
	if err != nil {
		return PQRange{}, fmt.Errorf("bad range %q: the first index is not a number below 2^32", s)
	}

	hi, err := strconv.ParseUint(strings.TrimSpace(last), 10, 32)
	if err != nil {
		return PQRange{}, fmt.Errorf("bad range %q: the last index is not a number below 2^32", s)
	}

	if hi < lo {
		return PQRange{}, fmt.Errorf("bad range %q: the last index is before the first", s)
	}

	return PQRange{First: uint32(lo), Last: uint32(hi)}, nil
}

// Full reports whether the range is PQFullRange.
func (r PQRange) Full() bool {
	return r == PQFullRange
}

// String is the form ParsePQRange reads.
func (r PQRange) String() string {
	if r.Full() {
		return pqFullRange
	}

	return fmt.Sprintf("%d:%d", r.First, r.Last)
}
