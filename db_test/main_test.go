package db_test

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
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

func insertSequentialRows(t *testing.T, table *db.Table, count int) {
	t.Helper()
	for i := 1; i <= count; i++ {
		insertRow(t, table, i, fmt.Sprintf("user%d", i), fmt.Sprintf("user%d@test.com", i))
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

func assertBulkScan(t *testing.T, table *db.Table, wantCount int) {
	t.Helper()
	cursor, err := db.StartOfTable(table)
	if err != nil {
		t.Fatalf("start of table failed: %v", err)
	}

	seen := 0
	for !cursor.EndOfTable {
		value, err := db.GetCursorValue(cursor)
		if err != nil {
			t.Fatalf("get cursor value failed: %v", err)
		}

		var row db.Row
		db.DeserializeRow(value, &row)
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

	if seen != wantCount {
		t.Fatalf("scan count mismatch: got=%d want=%d", seen, wantCount)
	}
}

func validateLeafChain(table *db.Table) error {
	cursor, err := db.StartOfTable(table)
	if err != nil {
		return err
	}
	if cursor.EndOfTable {
		return nil
	}

	visited := make(map[int]bool)
	var prevLastKey uint32
	firstLeaf := true

	page := cursor.PageNum
	for page != 0 {
		if visited[page] {
			return fmt.Errorf("cycle detected at page %d", page)
		}
		visited[page] = true

		pageData, err := table.Pager.GetPage(page)
		if err != nil {
			return err
		}
		node, err := db.NewNode(pageData).AsLeaf()
		if err != nil {
			return fmt.Errorf("non-leaf page %d in leaf chain: %w", page, err)
		}
		num := node.NumCells()
		if num > 0 {
			firstKey, _ := node.Key(0)
			lastKey, _ := node.Key(num - 1)
			if !firstLeaf && firstKey <= prevLastKey {
				return fmt.Errorf("keys not increasing: page %d firstKey %d <= prevLastKey %d", page, firstKey, prevLastKey)
			}
			prevLastKey = lastKey
			firstLeaf = false
		}

		next := int(node.NextLeaf())
		if next == 0 {
			break
		}
		page = next
	}
	return nil
}

func assertInternalRoot(t *testing.T, table *db.Table) {
	t.Helper()
	rootPage, err := table.Pager.GetPage(table.RootpageNum)
	if err != nil {
		t.Fatalf("failed to read root page: %v", err)
	}
	if db.GetNodeType(rootPage) != db.NodeInternal {
		t.Fatal("expected internal root")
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
		t.Fatal("expected error for long username")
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
		t.Fatal("expected error for long email")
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
		t.Fatal("expected one row in table")
	}

	value, err := db.GetCursorValue(cursor)
	if err != nil {
		t.Fatalf("get cursor value failed: %v", err)
	}
	var row db.Row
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
		t.Fatal("expected error for negative ID")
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

func TestLeafRootSplit(t *testing.T) {
	table, filename := setupTestDB(t)
	defer teardownTestDB(t, table, filename)

	maxCells := int(db.LEAF_NODE_MAX_CELLS)
	insertSequentialRows(t, table, maxCells+1)

	assertInternalRoot(t, table)
	assertLeafKeys(t, table, sequentialKeys(maxCells+1))
}

func TestPersistenceAfterLeafRootSplit(t *testing.T) {
	filename := "test.db"
	os.Remove(filename)

	maxCells := int(db.LEAF_NODE_MAX_CELLS)
	{
		table, err := db.OpenDB(filename)
		if err != nil {
			t.Fatalf("open failed: %v", err)
		}
		insertSequentialRows(t, table, maxCells+1)
		if err := table.Close(); err != nil {
			t.Fatalf("close failed: %v", err)
		}
	}

	{
		table, err := db.OpenDB(filename)
		if err != nil {
			t.Fatalf("reopen failed: %v", err)
		}
		defer teardownTestDB(t, table, filename)
		assertInternalRoot(t, table)
		assertLeafKeys(t, table, sequentialKeys(maxCells+1))
	}
}

func TestBulkInsertSizes(t *testing.T) {
	sizes := []int{
		int(db.LEAF_NODE_MAX_CELLS) + 1, // first leaf split
		100,
		1000,
		5000,
	}
	for _, size := range sizes {
		t.Run(fmt.Sprintf("n=%d", size), func(t *testing.T) {
			table, filename := setupTestDB(t)
			defer teardownTestDB(t, table, filename)

			insertSequentialRows(t, table, size)
			assertBulkScan(t, table, size)
			if err := validateLeafChain(table); err != nil {
				t.Fatalf("leaf chain invalid: %v", err)
			}
		})
	}
}

func TestPersistenceAfterBulkInsert(t *testing.T) {
	const n = 1000
	filename := "test.db"
	os.Remove(filename)

	{
		table, err := db.OpenDB(filename)
		if err != nil {
			t.Fatalf("open failed: %v", err)
		}
		insertSequentialRows(t, table, n)
		if err := table.Close(); err != nil {
			t.Fatalf("close failed: %v", err)
		}
	}

	{
		table, err := db.OpenDB(filename)
		if err != nil {
			t.Fatalf("reopen failed: %v", err)
		}
		defer teardownTestDB(t, table, filename)
		assertBulkScan(t, table, n)
		if err := validateLeafChain(table); err != nil {
			t.Fatalf("leaf chain invalid after reopen: %v", err)
		}
	}
}

func TestOutOfOrderInsertPreservesScanOrder(t *testing.T) {
	table, filename := setupTestDB(t)
	defer teardownTestDB(t, table, filename)

	for _, id := range []int{50, 10, 30, 20, 40} {
		insertRow(t, table, id, fmt.Sprintf("u%d", id), fmt.Sprintf("u%d@test.com", id))
	}

	assertLeafKeys(t, table, []uint32{10, 20, 30, 40, 50})
}

func sequentialKeys(n int) []uint32 {
	keys := make([]uint32, n)
	for i := 0; i < n; i++ {
		keys[i] = uint32(i + 1)
	}
	return keys
}
