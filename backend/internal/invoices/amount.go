package invoices

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	AtomsPerBNT    int64 = 100_000_000
	MaxSupplyAtoms int64 = 2_100_000_000_000_000 // 21M BNT
)

var ErrAmount = errors.New("invalid BNT amount")

// ParseAmountBNT converts a decimal BNT string (<= 8 decimal places, > 0, <= 21M BNT)
// into exact atomic units using pure integer arithmetic (zero float drift).
func ParseAmountBNT(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("%w: empty amount", ErrAmount)
	}
	if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%w: amount_bnt must be > 0", ErrAmount)
	}

	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("%w: amount_bnt not a number: %q", ErrAmount, raw)
	}
	wholeStr := parts[0]
	fracStr := ""
	if len(parts) == 2 {
		fracStr = parts[1]
	}
	if wholeStr == "" && fracStr == "" {
		return 0, fmt.Errorf("%w: amount_bnt not a number: %q", ErrAmount, raw)
	}
	if wholeStr == "" {
		wholeStr = "0"
	}

	// Trim trailing zeros in fractional part so "1.500000000" is still checked strictly?
	// Match Python Decimal behavior: 1.500000000 * 1e8 IS an integer in Python Decimal!
	// Trim trailing zeros beyond 8 dp, then reject if > 8 significant decimal places.
	fracTrimmed := strings.TrimRight(fracStr, "0")
	if len(fracTrimmed) > 8 {
		return 0, fmt.Errorf("%w: amount_bnt has more than 8 decimal places", ErrAmount)
	}
	for _, r := range wholeStr {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%w: amount_bnt not a number: %q", ErrAmount, raw)
		}
	}
	for _, r := range fracStr {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%w: amount_bnt not a number: %q", ErrAmount, raw)
		}
	}

	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: amount_bnt out of range: %q", ErrAmount, raw)
	}
	if whole > math.MaxInt64/AtomsPerBNT {
		return 0, fmt.Errorf("%w: amount_bnt out of range", ErrAmount)
	}

	fracPadded := fracTrimmed + strings.Repeat("0", 8-len(fracTrimmed))
	frac, err := strconv.ParseInt(fracPadded, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid fractional part", ErrAmount)
	}

	atoms := whole*AtomsPerBNT + frac
	if atoms <= 0 {
		return 0, fmt.Errorf("%w: amount_bnt must be > 0", ErrAmount)
	}
	if atoms > MaxSupplyAtoms {
		return 0, fmt.Errorf("%w: amount_bnt exceeds max supply", ErrAmount)
	}
	return atoms, nil
}

// FormatBNT formats atomic units as a plain decimal string with no trailing zeros
// and no scientific notation (matching Python's format_bnt).
func FormatBNT(atoms int64) string {
	if atoms == 0 {
		return "0"
	}
	neg := atoms < 0
	if neg {
		atoms = -atoms
	}
	whole := atoms / AtomsPerBNT
	frac := atoms % AtomsPerBNT
	var out string
	if frac == 0 {
		out = strconv.FormatInt(whole, 10)
	} else {
		fracStr := fmt.Sprintf("%08d", frac)
		fracStr = strings.TrimRight(fracStr, "0")
		out = fmt.Sprintf("%d.%s", whole, fracStr)
	}
	if neg {
		return "-" + out
	}
	return out
}

// FormatBNTPadded formats atomic units with fixed 8 decimal places.
func FormatBNTPadded(atoms int64) string {
	neg := atoms < 0
	if neg {
		atoms = -atoms
	}
	whole := atoms / AtomsPerBNT
	frac := atoms % AtomsPerBNT
	out := fmt.Sprintf("%d.%08d", whole, frac)
	if neg {
		return "-" + out
	}
	return out
}
