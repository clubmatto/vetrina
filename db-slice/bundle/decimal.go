package bundle

import (
	"fmt"
	"math/big"
	"strings"
)

const (
	decimalRadix = 10
	bitsPerByte  = 8
)

// ParseDecimal converts a decimal string to its unscaled integer at the given
// scale. The string is the source engine's rendering, with no exponent.
//
//nolint:cyclop // The parser keeps every decimal grammar check in one place.
func ParseDecimal(value string, scale int) (*big.Int, error) {
	if scale < 0 {
		return nil, fmt.Errorf("negative decimal scale %d", scale)
	}

	s := strings.TrimSpace(value)
	if s == "" {
		return nil, fmt.Errorf("decimal is empty")
	}

	negative := false
	switch s[0] {
	case '-':
		negative = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return nil, fmt.Errorf("decimal %q has no digits", value)
	}

	integer, fraction, point := strings.Cut(s, ".")
	if !allDigits(integer) || !allDigits(fraction) {
		return nil, fmt.Errorf("decimal %q is not a plain decimal number", value)
	}
	if point && integer == "" && fraction == "" {
		return nil, fmt.Errorf("decimal %q has no digits", value)
	}

	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > scale {
		return nil, fmt.Errorf("decimal %q has more than %d fractional digits", value, scale)
	}

	digits := integer + fraction + strings.Repeat("0", scale-len(fraction))
	if digits == "" {
		digits = "0"
	}

	unscaled, ok := new(big.Int).SetString(digits, decimalRadix)
	if !ok {
		return nil, fmt.Errorf("decimal %q is not a number", value)
	}
	if negative {
		unscaled.Neg(unscaled)
	}

	return unscaled, nil
}

// FormatDecimal renders an unscaled integer at the given scale, without
// trailing fractional zeros.
func FormatDecimal(unscaled *big.Int, scale int) string {
	negative := unscaled.Sign() < 0
	digits := new(big.Int).Abs(unscaled).String()

	if scale > 0 {
		if len(digits) <= scale {
			digits = strings.Repeat("0", scale-len(digits)+1) + digits
		}
		split := len(digits) - scale
		digits = digits[:split] + "." + strings.TrimRight(digits[split:], "0")
		digits = strings.TrimRight(digits, ".")
	}

	if negative && digits != "0" {
		return "-" + digits
	}

	return digits
}

// NormalizeDecimal validates a decimal string at the given scale and returns
// its canonical rendering.
func NormalizeDecimal(value string, scale int) (string, error) {
	unscaled, err := ParseDecimal(value, scale)
	if err != nil {
		return "", err
	}

	return FormatDecimal(unscaled, scale), nil
}

// CheckDecimalPrecision rejects a value that does not fit the declared
// precision.
func CheckDecimalPrecision(unscaled *big.Int, precision int) error {
	digits := len(new(big.Int).Abs(unscaled).String())
	if digits > precision {
		return fmt.Errorf("decimal has %d digits, precision is %d", digits, precision)
	}

	return nil
}

// DecimalBytes encodes an unscaled integer as the minimal big-endian two's
// complement byte string required by Parquet's DECIMAL logical type.
func DecimalBytes(unscaled *big.Int) []byte {
	if unscaled.Sign() == 0 {
		return []byte{0}
	}
	if unscaled.Sign() > 0 {
		bytes := unscaled.Bytes()
		if len(bytes) == 0 {
			return []byte{0}
		}
		if bytes[0]&0x80 != 0 {
			return append([]byte{0}, bytes...)
		}

		return bytes
	}

	bytes := new(big.Int).Abs(unscaled).Bytes()
	for i := range bytes {
		bytes[i] = ^bytes[i]
	}

	carry := 1
	for i := len(bytes) - 1; i >= 0 && carry > 0; i-- {
		sum := int(bytes[i]) + carry
		bytes[i] = byte(sum)
		carry = sum >> bitsPerByte
	}
	if len(bytes) == 0 || bytes[0]&0x80 == 0 {
		bytes = append([]byte{0xFF}, bytes...)
	}

	return bytes
}

// DecimalFromBytes decodes Parquet's big-endian two's complement decimal
// representation.
func DecimalFromBytes(data []byte) (*big.Int, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("decimal has no bytes")
	}

	value := new(big.Int).SetBytes(data)
	if data[0]&0x80 != 0 {
		modulus := new(big.Int).Lsh(big.NewInt(1), uint(len(data)*bitsPerByte))
		value.Sub(value, modulus)
	}

	return value, nil
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}
