package db

import (
	"encoding/binary"
)

const (
	ID_OFFSET       = 0
	USERNAME_OFFSET = ID_OFFSET + ID_SIZE
	EMAIL_OFFSET    = USERNAME_OFFSET + USERNAME_SIZE
)

type Row struct {
	ID       int
	Username [USERNAME_SIZE]byte
	Email    [EMAIL_SIZE]byte
}

func SerializeRow(source *Row, destination []byte) {
	// ID (uint32 → bytes)
	binary.LittleEndian.PutUint32(
		destination[ID_OFFSET:ID_OFFSET+ID_SIZE],
		uint32(source.ID),
	)
	// Username
	copy(destination[USERNAME_OFFSET:USERNAME_OFFSET+USERNAME_SIZE], source.Username[:])
	// Email
	copy(destination[EMAIL_OFFSET:EMAIL_OFFSET+EMAIL_SIZE], source.Email[:])
}

func DeserializeRow(source []byte, destination *Row) {
	destination.ID = int(binary.LittleEndian.Uint32(source[ID_OFFSET : ID_OFFSET+ID_SIZE]))
	copy(destination.Username[:], source[USERNAME_OFFSET:USERNAME_OFFSET+USERNAME_SIZE])
	copy(destination.Email[:], source[EMAIL_OFFSET:EMAIL_OFFSET+EMAIL_SIZE])
}
