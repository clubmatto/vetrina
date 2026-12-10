package cli

import (
	"fmt"
	"strconv"
	"strings"
)

// groupSize is how many digits go between thousands separators.
const groupSize = 3

// humanCount groups thousands, so a row count stays readable.
func humanCount(n int64) string {
	digits := strconv.FormatInt(n, 10)
	if len(digits) <= groupSize {
		return digits
	}

	var b strings.Builder

	first := len(digits) % groupSize
	if first == 0 {
		first = groupSize
	}
	b.WriteString(digits[:first])

	for i := first; i < len(digits); i += groupSize {
		b.WriteByte(',')
		b.WriteString(digits[i : i+groupSize])
	}

	return b.String()
}

// humanBytes renders a size for a progress line.
func humanBytes(n int64) string {
	const unit = 1024

	if n < unit {
		return fmt.Sprintf("%d B", n)
	}

	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 5; m /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
