package sum

import (
	"crypto/sha512"
	"encoding/hex"
)

// DB represents the checksum database for configuration files.
type DB struct {
	checksums map[string]string
}

// New creates a new empty checksum database.
func New() *DB {
	return &DB{checksums: make(map[string]string)}
}

// computeChecksum calculates SHA512 checksum of the given data.
func computeChecksum(data []byte) string {
	hash := sha512.Sum512(data)
	return hex.EncodeToString(hash[:])
}
