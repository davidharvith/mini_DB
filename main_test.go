package main

import (
	"os"
	"testing"
)

// helper
func bytesToString(b []byte) string {
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	return string(b[:n])
}

func setupTestDB(t *testing.T) (*Pager, *Table, string) {
	filename := "test.db"

	file, err := os.OpenFile(filename, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		t.Fatalf("failed to create test db: %v", err)
	}

	pager := &Pager{
		file:       file,
		fileLength: 0,
	}

	table := &Table{
		pager: pager,
	}

	return pager, table, filename
}

func teardownTestDB(p *Pager, filename string) {
	p.close()
	os.Remove(filename)
}

// --------------------
// Field Limit Tests
// --------------------

func TestUsernameTooLong(t *testing.T) {
	var stmt Statement

	longUsername := make([]byte, USERNAME_SIZE+1)
	for i := range longUsername {
		longUsername[i] = 'a'
	}

	input := "INSERT 1 " + string(longUsername) + " email@test.com"

	err := prepareStatement(input, &stmt)
	if err == nil {
		t.Fatalf("expected error for long username")
	}
}

func TestEmailTooLong(t *testing.T) {
	var stmt Statement

	longEmail := make([]byte, EMAIL_SIZE+1)
	for i := range longEmail {
		longEmail[i] = 'a'
	}

	input := "INSERT 1 user " + string(longEmail)

	err := prepareStatement(input, &stmt)
	if err == nil {
		t.Fatalf("expected error for long email")
	}
}

func TestMaxFieldLengths(t *testing.T) {
	var stmt Statement

	username := make([]byte, USERNAME_SIZE)
	email := make([]byte, EMAIL_SIZE)

	for i := range username {
		username[i] = 'u'
	}
	for i := range email {
		email[i] = 'e'
	}

	input := "INSERT 1 " + string(username) + " " + string(email)

	err := prepareStatement(input, &stmt)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --------------------
// Insert + Read (disk-backed)
// --------------------

func TestInsertAndRead(t *testing.T) {
	pager, table, filename := setupTestDB(t)
	defer teardownTestDB(pager, filename)

	stmt := Statement{
		Type:          "INSERT",
		row_to_insert: Row{id: 1},
	}
	copy(stmt.row_to_insert.username[:], "alice")
	copy(stmt.row_to_insert.email[:], "alice@test.com")

	err := excuteInsertCommand(&stmt, table)
	if err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	slot, err := getRowSlot(table, 0)
	if err != nil {
		t.Fatalf("get row failed: %v", err)
	}

	var row Row
	deserializeRow(slot, &row)

	if row.id != 1 {
		t.Errorf("wrong id: %d", row.id)
	}

	if bytesToString(row.username[:]) != "alice" {
		t.Errorf("wrong username")
	}
}

// --------------------
// Persistence Test
// --------------------

func TestPersistence(t *testing.T) {
	filename := "test.db"

	// create + insert
	{
		file, _ := os.OpenFile(filename, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
		pager := &Pager{file: file}
		table := &Table{pager: pager}

		stmt := Statement{
			Type:          "INSERT",
			row_to_insert: Row{id: 42},
		}
		copy(stmt.row_to_insert.username[:], "persist")
		copy(stmt.row_to_insert.email[:], "p@test.com")

		excuteInsertCommand(&stmt, table)
		pager.close()
	}

	// reopen
	{
		file, _ := os.OpenFile(filename, os.O_RDWR, 0644)
		info, _ := file.Stat()

		pager := &Pager{
			file:       file,
			fileLength: info.Size(),
		}
		table := &Table{pager: pager}

		slot, err := getRowSlot(table, 0)
		if err != nil {
			t.Fatalf("failed to read persisted row")
		}

		var row Row
		deserializeRow(slot, &row)

		if row.id != 42 {
			t.Fatalf("persistence failed, got %d", row.id)
		}

		pager.close()
	}

	os.Remove(filename)
}

// --------------------
// Invalid Input
// --------------------

func TestInvalidStatements(t *testing.T) {
	tests := []string{
		"",
		"INSERT",
		"INSERT 1 onlytwo",
		"RANDOM",
	}

	for _, input := range tests {
		var stmt Statement
		err := prepareStatement(input, &stmt)

		if err == nil {
			t.Errorf("expected error for input: %q", input)
		}
	}
}

// --------------------
// Negative ID
// --------------------

func TestNegativeID(t *testing.T) {
	var stmt Statement

	err := prepareStatement("INSERT -1 user email@test.com", &stmt)
	if err == nil {
		t.Fatalf("expected error for negative ID")
	}
}
