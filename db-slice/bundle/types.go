package bundle

// Canonical type names used by the portable format. They describe values, not
// engine-specific storage. A column also records its source type for same-engine
// replay and for decisions that need source-specific width.
const (
	CanonicalBool        = "bool"
	CanonicalInt         = "int"
	CanonicalFloat       = "float"
	CanonicalDecimal     = "decimal"
	CanonicalText        = "text"
	CanonicalBytes       = "bytes"
	CanonicalDate        = "date"
	CanonicalTime        = "time"
	CanonicalTimestamp   = "timestamp"
	CanonicalTimestampTZ = "timestamptz"
	CanonicalUUID        = "uuid"
)

var canonicalTypes = map[string]bool{
	CanonicalBool:        true,
	CanonicalInt:         true,
	CanonicalFloat:       true,
	CanonicalDecimal:     true,
	CanonicalText:        true,
	CanonicalBytes:       true,
	CanonicalDate:        true,
	CanonicalTime:        true,
	CanonicalTimestamp:   true,
	CanonicalTimestampTZ: true,
	CanonicalUUID:        true,
}

// ValidCanonical reports whether name is a canonical type in this format.
func ValidCanonical(name string) bool {
	return canonicalTypes[name]
}

var constraintKinds = map[string]bool{
	"primary": true,
	"unique":  true,
	"check":   true,
	"foreign": true,
	"exclude": true,
}

// ValidConstraintKind reports whether kind is a constraint kind in this format.
func ValidConstraintKind(kind string) bool {
	return constraintKinds[kind]
}

// Table-digest preamble constants.
const (
	digestMagic   = "db-slice-bundle"
	digestVersion = 2
)
