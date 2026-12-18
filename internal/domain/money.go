package domain

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

const MicroSharesScale int64 = 1_000_000

// ParseMicroShares parses a decimal share quantity string (US or European formatting)
// into exact scaled int64 micro-shares (1.000000 share = 1_000_000) without floating point.
func ParseMicroShares(raw string) (int64, error) {
	s := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(raw, " ", ""), "\u00a0", ""))
	if s == "" {
		return 0, errors.New("empty share quantity")
	}
	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	lastDot := strings.LastIndexByte(s, '.')
	lastComma := strings.LastIndexByte(s, ',')
	var intPart, fracPart string
	switch {
	case lastDot >= 0 && lastComma >= 0:
		if lastComma > lastDot {
			intPart = strings.ReplaceAll(s[:lastComma], ".", "")
			fracPart = s[lastComma+1:]
		} else {
			intPart = strings.ReplaceAll(s[:lastDot], ",", "")
			fracPart = s[lastDot+1:]
		}
	case lastComma >= 0:
		intPart = s[:lastComma]
		fracPart = s[lastComma+1:]
	case lastDot >= 0:
		intPart = s[:lastDot]
		fracPart = s[lastDot+1:]
	default:
		intPart = s
	}
	if intPart == "" {
		intPart = "0"
	}
	if !isAllDigits(intPart) || !isAllDigits(fracPart) {
		return 0, fmt.Errorf("invalid share quantity %q", raw)
	}
	const dec = 6
	roundUp := false
	if len(fracPart) > dec {
		if fracPart[dec] >= '5' {
			roundUp = true
		}
		fracPart = fracPart[:dec]
	} else {
		fracPart += strings.Repeat("0", dec-len(fracPart))
	}
	whole, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("share quantity overflow %q: %w", raw, err)
	}
	frac, err := strconv.ParseInt(fracPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid fractional share quantity %q: %w", raw, err)
	}
	if whole > math.MaxInt64/MicroSharesScale {
		return 0, fmt.Errorf("share quantity overflow %q", raw)
	}
	total := whole*MicroSharesScale + frac
	if roundUp {
		total++
	}
	if negative {
		total = -total
	}
	return total, nil
}

// MultiplyMicrosByMinor multiplies scaled micro-shares (10^6) by a minor-unit price using exact integer math.
func MultiplyMicrosByMinor(qtyMicros, unitPriceMinor int64) int64 {
	if qtyMicros == 0 || unitPriceMinor == 0 {
		return 0
	}
	prod := new(big.Int).Mul(big.NewInt(qtyMicros), big.NewInt(unitPriceMinor))
	half := big.NewInt(MicroSharesScale / 2)
	if prod.Sign() >= 0 {
		prod.Add(prod, half)
	} else {
		prod.Sub(prod, half)
	}
	q := new(big.Int).Quo(prod, big.NewInt(MicroSharesScale))
	return q.Int64()
}

// Money pairs an exact int64 minor-unit amount with an ISO-4217 currency code.
type Money struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

// NormalizeCurrency validates and normalizes a 3-letter ISO-4217 currency code.
func NormalizeCurrency(code string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(code))
	if len(c) != 3 {
		return "", fmt.Errorf("invalid ISO-4217 currency code %q", code)
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return "", fmt.Errorf("invalid ISO-4217 currency code %q", code)
		}
	}
	return c, nil
}

// CurrencyDecimals returns the minor unit exponent for an ISO-4217 currency.
func CurrencyDecimals(currency string) int {
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "JPY", "KRW", "VND", "CLP", "ISK", "HUF":
		return 0
	case "BHD", "JOD", "KWD", "OMR", "TND":
		return 3
	default:
		return 2
	}
}

// ParseDecimalToMinor parses a decimal money string (US or European formatting)
// into exact int64 minor units without ever using floating-point arithmetic.
// Examples:
//   "12.34"      -> 1234
//   "-1.234,56"  -> -123456
//   "+1,234.56"  -> 123456
//   "42 €"       -> 4200
func ParseDecimalToMinor(raw string, currency string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("empty amount string")
	}

	// Strip common currency symbols and spaces.
	replacer := strings.NewReplacer(
		"EUR", "", "USD", "", "GBP", "", "CHF", "",
		"€", "", "$", "", "£", "", " ", "", "\u00a0", "",
	)
	s = strings.TrimSpace(replacer.Replace(strings.ToUpper(s)))
	if s == "" {
		return 0, errors.New("amount string has no numeric value")
	}

	negative := false
	switch {
	case strings.HasPrefix(s, "-"):
		negative = true
		s = strings.TrimSpace(s[1:])
	case strings.HasPrefix(s, "+"):
		s = strings.TrimSpace(s[1:])
	case strings.HasSuffix(s, "-"):
		negative = true
		s = strings.TrimSpace(s[:len(s)-1])
	}

	if s == "" {
		return 0, errors.New("amount string missing digits")
	}

	// Determine decimal separator vs thousands separator.
	lastDot := strings.LastIndexByte(s, '.')
	lastComma := strings.LastIndexByte(s, ',')

	var intPart, fracPart string
	switch {
	case lastDot >= 0 && lastComma >= 0:
		if lastComma > lastDot {
			// European: 1.234,56
			intPart = strings.ReplaceAll(s[:lastComma], ".", "")
			fracPart = s[lastComma+1:]
		} else {
			// US: 1,234.56
			intPart = strings.ReplaceAll(s[:lastDot], ",", "")
			fracPart = s[lastDot+1:]
		}
	case lastComma >= 0:
		// Only comma(s) present.
		if strings.Count(s, ",") > 1 {
			// Multiple commas -> thousands separators (e.g. 1,234,567)
			intPart = strings.ReplaceAll(s, ",", "")
		} else {
			after := s[lastComma+1:]
			// Treat as decimal if 1..3 digits and not a 3-digit grouping with no decimals when decimals==2?
			// Standard European CSV uses comma as decimal separator (e.g. "12,50" or "12,5").
			// If exactly 3 digits and prefix is <=3 digits with leading nonzero (e.g. "1,000"), could be thousands.
			// For unambiguous European finance exports, 1 or 2 digits after comma is always decimal;
			// 3 digits when currency has 3 decimals is decimal; otherwise thousands.
			dec := CurrencyDecimals(currency)
			if len(after) <= dec || (dec == 2 && len(after) <= 2) {
				intPart = s[:lastComma]
				fracPart = after
			} else if len(after) == 3 {
				intPart = strings.ReplaceAll(s, ",", "")
			} else {
				intPart = s[:lastComma]
				fracPart = after
			}
		}
	case lastDot >= 0:
		if strings.Count(s, ".") > 1 {
			// Multiple dots -> European thousands separators (e.g. 1.234.567)
			intPart = strings.ReplaceAll(s, ".", "")
		} else {
			intPart = s[:lastDot]
			fracPart = s[lastDot+1:]
		}
	default:
		intPart = s
	}

	if intPart == "" {
		intPart = "0"
	}
	if !isAllDigits(intPart) || !isAllDigits(fracPart) {
		return 0, fmt.Errorf("invalid numeric amount %q", raw)
	}

	decimals := CurrencyDecimals(currency)
	roundUp := false
	if len(fracPart) > decimals {
		// Round half up based on the first truncated digit using pure integer logic.
		if fracPart[decimals] >= '5' {
			roundUp = true
		}
		fracPart = fracPart[:decimals]
	} else {
		fracPart += strings.Repeat("0", decimals-len(fracPart))
	}

	major, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount overflow in %q: %w", raw, err)
	}

	scale := int64(1)
	for i := 0; i < decimals; i++ {
		scale *= 10
	}

	if major > (math.MaxInt64 / scale) {
		return 0, fmt.Errorf("amount overflow in %q", raw)
	}
	minorTotal := major * scale

	if fracPart != "" {
		fracVal, err := strconv.ParseInt(fracPart, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid fractional amount in %q: %w", raw, err)
		}
		if minorTotal > math.MaxInt64-fracVal {
			return 0, fmt.Errorf("amount overflow in %q", raw)
		}
		minorTotal += fracVal
	}

	if roundUp {
		if minorTotal == math.MaxInt64 {
			return 0, fmt.Errorf("amount overflow in %q", raw)
		}
		minorTotal++
	}

	if negative {
		minorTotal = -minorTotal
	}
	return minorTotal, nil
}

// FormatMinor formats an exact int64 minor unit amount with its currency code.
func FormatMinor(amountMinor int64, currency string) string {
	dec := CurrencyDecimals(currency)
	sign := ""
	val := amountMinor
	if val < 0 {
		sign = "-"
		if val == math.MinInt64 {
			return fmt.Sprintf("%d %s", amountMinor, currency)
		}
		val = -val
	}

	if dec == 0 {
		return fmt.Sprintf("%s%d %s", sign, val, strings.ToUpper(currency))
	}

	scale := int64(1)
	for i := 0; i < dec; i++ {
		scale *= 10
	}
	major := val / scale
	minor := val % scale
	return fmt.Sprintf("%s%d.%0*d %s", sign, major, dec, minor, strings.ToUpper(currency))
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
