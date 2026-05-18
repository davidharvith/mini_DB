// Package statement parses and executes SQL-like commands (INSERT, SELECT).
// It converts user input into internal operations on the B-tree table.
package db

import (
	"fmt"
	"strconv"
	"strings"
)

// Statement represents a parsed database command ready for execution.
// Type indicates "INSERT" or "SELECT"; RowToInsert contains data for INSERT operations.
type Statement struct {
	Type        string // "INSERT" or "SELECT"
	RowToInsert Row    // The row data to insert (only populated for INSERT statements)
}

// PrepareStatement parses a user input string into a Statement.
// Supports "INSERT id username email" and "SELECT" commands.
// Validates field lengths and ID positivity.
// Returns an error if input format or constraints are violated.
func PrepareStatement(input string, statement *Statement) error {
	input = strings.TrimSpace(input)
	if input == "" {
		return fmt.Errorf("no input")
	}

	fields := strings.Fields(input)
	if len(fields) == 0 {
		return fmt.Errorf("no input")
	}

	switch strings.ToUpper(fields[0]) {
	case "INSERT":
		if len(fields) != 4 {
			return fmt.Errorf("expected 3 arguments for INSERT, got %d", len(fields)-1)
		}

		id, err := strconv.Atoi(fields[1])
		if err != nil {
			return fmt.Errorf("error parsing ID: %v", err)
		}
		if id < 0 {
			return fmt.Errorf("ID must be positive")
		}

		username := fields[2]
		email := fields[3]
		if len(username) > USERNAME_SIZE {
			return fmt.Errorf("username too long")
		}
		if len(email) > EMAIL_SIZE {
			return fmt.Errorf("email too long")
		}

		statement.Type = "INSERT"
		statement.RowToInsert = Row{ID: id}
		copy(statement.RowToInsert.Username[:], username)
		copy(statement.RowToInsert.Email[:], email)
		return nil

	case "SELECT":
		if len(fields) != 1 {
			return fmt.Errorf("SELECT does not take arguments")
		}
		statement.Type = "SELECT"
		return nil

	default:
		return fmt.Errorf("unrecognized statement: %s", input)
	}
}

// ExecuteStatement executes a prepared statement on the given table.
// Routes to executeInsert() or executeSelect() based on statement type.
func ExecuteStatement(statement *Statement, table *Table) error {
	switch statement.Type {
	case "INSERT":
		if err := executeInsert(statement, table); err != nil {
			return err
		}
		return nil
	case "SELECT":
		err := executeSelect(table)
		if err != nil {
			return err
		}
		return nil
	default:
		return fmt.Errorf("unrecognized statement type: %s", statement.Type)
	}
}

// executeInsert inserts a row into the B-tree table.
// Finds the insertion position, checks for duplicate keys, and calls LeafNodeInsert.
// Returns an error if the key already exists or insertion fails.
func executeInsert(statement *Statement, table *Table) error {
	row := statement.RowToInsert
	cursor, err := table.findInsertPosition(uint32(statement.RowToInsert.ID))
	if err != nil {
		return err
	}

	// Get the LEAF node the cursor points to, not the root
	data, err := table.Pager.GetPage(cursor.PageNum)
	if err != nil {
		return err
	}
	node, err := NewNode(data).AsLeaf()
	if err != nil {
		return err
	}
	numCells := node.NumCells()
	if cursor.CellNum < int(numCells) {
		existingKey, err := node.Key(uint32(cursor.CellNum)) // ← Now uses LEAF
		if err != nil {
			return err
		}
		if existingKey == uint32(statement.RowToInsert.ID) {
			return fmt.Errorf("Duplicate key.")
		}
	}

	err = LeafNodeInsert(cursor, uint32(statement.RowToInsert.ID), &row)
	if err != nil {
		return err
	}
	return nil
}

// executeSelect scans the entire table and prints all rows in key order.
// Uses cursor to iterate through leaf nodes via the leaf chain.
func executeSelect(table *Table) error {
	cursor, err := StartOfTable(table)
	if err != nil {
		return err
	}
	for !cursor.EndOfTable {
		value, err := GetCursorValue(cursor)
		if err != nil {
			return err
		}
		var row Row
		DeserializeRow(value, &row)
		fmt.Printf("(%d, %s, %s)\n", row.ID, BytesToString(row.Username[:]), BytesToString(row.Email[:]))
		cursor.Advance()
	}
	return nil
}
