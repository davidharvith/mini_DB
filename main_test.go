package main

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"mini_DB/db"
)

func setupTestDB(t *testing.T) (*db.Table, string) {
	t.Helper()
	filename := "test.db"
	os.Remove(filename)

	table, err := db.OpenDB(filename)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	return table, filename
}

func teardownTestDB(t *testing.T, table *db.Table, filename string) {
	t.Helper()
	if err := table.Close(); err != nil {
		t.Fatalf("failed to close test db: %v", err)
	}
	os.Remove(filename)
}

func insertRow(t *testing.T, table *db.Table, id int, username, email string) {
	t.Helper()
	stmt := db.Statement{}
	input := "INSERT " + strconv.Itoa(id) + " " + username + " " + email
	if err := db.PrepareStatement(input, &stmt); err != nil {
		t.Fatalf("prepare insert failed: %v", err)
	}
	if err := db.ExecuteStatement(&stmt, table); err != nil {
		t.Fatalf("execute insert failed: %v", err)
	}
}

func readLeafKeys(t *testing.T, table *db.Table) []uint32 {
	t.Helper()
	cursor, err := db.StartOfTable(table)
	if err != nil {
		t.Fatalf("start of table failed: %v", err)
	}

	keys := make([]uint32, 0)
	for !cursor.EndOfTable {
		value, err := db.GetCursorValue(cursor)
		if err != nil {
			t.Fatalf("get cursor value failed: %v", err)
		}
		var row db.Row
		db.DeserializeRow(value, &row)
		keys = append(keys, uint32(row.ID))
		cursor.Advance()
	}
	return keys
}

func assertLeafKeys(t *testing.T, table *db.Table, want []uint32) {
	t.Helper()
	got := readLeafKeys(t, table)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected leaf key order: got=%v want=%v", got, want)
	}
}

func TestUsernameTooLong(t *testing.T) {
	var stmt db.Statement

	longUsername := make([]byte, db.USERNAME_SIZE+1)
	for i := range longUsername {
		longUsername[i] = 'a'
	}

	input := "INSERT 1 " + string(longUsername) + " email@test.com"
	if err := db.PrepareStatement(input, &stmt); err == nil {
		t.Fatalf("expected error for long username")
	}
}

func TestEmailTooLong(t *testing.T) {
	var stmt db.Statement

	longEmail := make([]byte, db.EMAIL_SIZE+1)
	for i := range longEmail {
		longEmail[i] = 'a'
	}

	input := "INSERT 1 user " + string(longEmail)
	if err := db.PrepareStatement(input, &stmt); err == nil {
		t.Fatalf("expected error for long email")
	}
}

func TestMaxFieldLengths(t *testing.T) {
	var stmt db.Statement

	username := make([]byte, db.USERNAME_SIZE)
	email := make([]byte, db.EMAIL_SIZE)
	for i := range username {
		username[i] = 'u'
	}
	for i := range email {
		email[i] = 'e'
	}

	input := "INSERT 1 " + string(username) + " " + string(email)
	if err := db.PrepareStatement(input, &stmt); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInsertAndRead(t *testing.T) {
	table, filename := setupTestDB(t)
	defer teardownTestDB(t, table, filename)

	insertRow(t, table, 1, "alice", "alice@test.com")

	cursor, err := db.StartOfTable(table)
	if err != nil {
		t.Fatalf("start of table failed: %v", err)
	}

	if cursor.EndOfTable {
		t.Fatalf("expected one row in table")
	}

	var row db.Row
	value, err := db.GetCursorValue(cursor)
	if err != nil {
		t.Fatalf("get cursor value failed: %v", err)
	}
	db.DeserializeRow(value, &row)
	if row.ID != 1 {
		t.Fatalf("wrong row id: got %d", row.ID)
	}
	if db.BytesToString(row.Username[:]) != "alice" {
		t.Fatalf("wrong username: got %q", db.BytesToString(row.Username[:]))
	}
	if db.BytesToString(row.Email[:]) != "alice@test.com" {
		t.Fatalf("wrong email: got %q", db.BytesToString(row.Email[:]))
	}
}

func TestPersistence(t *testing.T) {
	filename := "test.db"
	os.Remove(filename)

	{
		table, err := db.OpenDB(filename)
		if err != nil {
			t.Fatalf("open failed: %v", err)
		}
		insertRow(t, table, 42, "persist", "p@test.com")
		if err := table.Close(); err != nil {
			t.Fatalf("close failed: %v", err)
		}
	}

	{
		table, err := db.OpenDB(filename)
		if err != nil {
			t.Fatalf("reopen failed: %v", err)
		}
		assertLeafKeys(t, table, []uint32{42})
		cursor, err := db.StartOfTable(table)
		if err != nil {
			t.Fatalf("start of table failed: %v", err)
		}
		var row db.Row
		value, err := db.GetCursorValue(cursor)
		if err != nil {
			t.Fatalf("get cursor value failed: %v", err)
		}
		db.DeserializeRow(value, &row)
		if row.ID != 42 {
			t.Fatalf("persistence failed, got row id %d", row.ID)
		}

		if err := table.Close(); err != nil {
			t.Fatalf("close failed: %v", err)
		}
	}

	os.Remove(filename)
}

func TestInvalidStatements(t *testing.T) {
	tests := []string{
		"",
		"INSERT",
		"INSERT 1 onlytwo",
		"RANDOM",
	}

	for _, input := range tests {
		var stmt db.Statement
		if err := db.PrepareStatement(input, &stmt); err == nil {
			t.Errorf("expected error for input: %q", input)
		}
	}
}

func TestNegativeID(t *testing.T) {
	var stmt db.Statement
	if err := db.PrepareStatement("INSERT -1 user email@test.com", &stmt); err == nil {
		t.Fatalf("expected error for negative ID")
	}
}

func TestLeafStoresKeysInSortedOrder(t *testing.T) {
	table, filename := setupTestDB(t)
	defer teardownTestDB(t, table, filename)

	insertRow(t, table, 3, "u3", "u3@test.com")
	insertRow(t, table, 1, "u1", "u1@test.com")
	insertRow(t, table, 2, "u2", "u2@test.com")

	assertLeafKeys(t, table, []uint32{1, 2, 3})
}

func TestSplitRootAndPrintBTree(t *testing.T) {
	table, filename := setupTestDB(t)
	defer teardownTestDB(t, table, filename)

	maxCells := int(db.LEAF_NODE_MAX_CELLS)
	for i := 1; i <= maxCells+1; i++ {

		insertRow(t, table, i, fmt.Sprintf("u%d", i), fmt.Sprintf("u%d@test.com", i))
	}

	var out bytes.Buffer
	if err := db.PrintBTreeTo(&out, table); err != nil {
		t.Fatalf("print btree failed: %v", err)
	}

	tree := out.String()
	t.Logf("btree after split:\n%s", tree)

	if !strings.Contains(tree, "internal") {
		t.Fatalf("expected internal root after split, got:\n%s", tree)
	}
	if strings.Count(tree, "leaf (size") < 2 {
		t.Fatalf("expected at least two leaf nodes after split, got:\n%s", tree)
	}
}

func TestBulkInsertAndFullScan(t *testing.T) {
	table, filename := setupTestDB(t)
	defer teardownTestDB(t, table, filename)

	// Keep this below the next non-root split threshold until internal-node split is implemented.
	for i := 1; i <= 500; i++ {
		fmt.Printf("inserting id %d\n", i)
		insertRow(t, table, i, fmt.Sprintf("user%d", i), fmt.Sprintf("user%d@test.com", i))
	}

	cursor, err := db.StartOfTable(table)
	if err != nil {
		t.Fatalf("start of table failed: %v", err)
	}
	if cursor == nil {
		t.Fatalf("expected non-nil cursor")
	}

	seen := 0
	for !cursor.EndOfTable {
		value, err := db.GetCursorValue(cursor)
		if err != nil {
			t.Fatalf("get cursor value failed: %v", err)
		}

		var row db.Row
		db.DeserializeRow(value, &row)
		db.PrintBTree(cursor.Table)
		expectedID := seen + 1
		if row.ID != expectedID {
			t.Fatalf("unexpected row id at position %d: got=%d want=%d", seen, row.ID, expectedID)
		}

		wantUsername := fmt.Sprintf("user%d", expectedID)
		if got := db.BytesToString(row.Username[:]); got != wantUsername {
			t.Fatalf("unexpected username for id %d: got=%q want=%q", expectedID, got, wantUsername)
		}

		wantEmail := fmt.Sprintf("user%d@test.com", expectedID)
		if got := db.BytesToString(row.Email[:]); got != wantEmail {
			t.Fatalf("unexpected email for id %d: got=%q want=%q", expectedID, got, wantEmail)
		}

		seen++
		cursor.Advance()
	}

	if seen != 500 {
		t.Fatalf("scan count mismatch: got=%d want=%d", seen, 500)
	}
}
