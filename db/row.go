// This file defines the Row data structure and its serialization/deserialization functions.
// Rows are stored as fixed-size binary data in leaf nodes of the B-tree.
package db

import (
	"encoding/binary"
)

// Byte offsets within a serialized row (used by SerializeRow and DeserializeRow)
const (
	ID_OFFSET       = 0                               // ID starts at byte 0
	USERNAME_OFFSET = ID_OFFSET + ID_SIZE            // Username starts after ID
	EMAIL_OFFSET    = USERNAME_OFFSET + USERNAME_SIZE // Email starts after username
)

// Row represents a single record in the database.
// All fields are fixed-size to enable efficient binary serialization.
type Row struct {
	ID       int                    // Unique identifier (search key in B-tree)
	Username [USERNAME_SIZE]byte    // Fixed-size username buffer (max 32 bytes)
	Email    [EMAIL_SIZE]byte       // Fixed-size email buffer (max 255 bytes)
}

// SerializeRow converts a Row struct into its binary representation.
// Uses little-endian encoding for all integer fields.
// The resulting byte slice can be stored directly in a leaf node.
func SerializeRow(source *Row, destination []byte) {
	// ID (int → uint32 → bytes)
	binary.LittleEndian.PutUint32(
		destination[ID_OFFSET:ID_OFFSET+ID_SIZE],
		uint32(source.ID),
	)
	// Username (copy fixed array to destination)
	copy(destination[USERNAME_OFFSET:USERNAME_OFFSET+USERNAME_SIZE], source.Username[:])
	// Email (copy fixed array to destination)
	copy(destination[EMAIL_OFFSET:EMAIL_OFFSET+EMAIL_SIZE], source.Email[:])
}

// DeserializeRow converts a binary representation back into a Row struct.
// Reverses the transformation done by SerializeRow.
func DeserializeRow(source []byte, destination *Row) {
	destination.ID = int(binary.LittleEndian.Uint32(source[ID_OFFSET : ID_OFFSET+ID_SIZE]))
	copy(destination.Username[:], source[USERNAME_OFFSET:USERNAME_OFFSET+USERNAME_SIZE])
	copy(destination.Email[:], source[EMAIL_OFFSET:EMAIL_OFFSET+EMAIL_SIZE])
}
