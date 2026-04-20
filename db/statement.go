package db

import (
	"fmt"
	"strconv"
	"strings"
)

type Statement struct {
	Type        string
	RowToInsert Row
}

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

func executeInsert(statement *Statement, table *Table) error {
	node, err := table.Pager.GetPage(table.RootpageNum)
	if err != nil {
		return err
	}
	numCells := GetLeafNodeNumCells(node)
	row := statement.RowToInsert
	cursor, err := table.findInsertPosition(uint32(statement.RowToInsert.ID))
	if err != nil {
		return err
	}
	if cursor.CellNum < int(numCells) {
		existingKey := GetLeafNodeKey(node, uint32(cursor.CellNum))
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

func executeSelect(table *Table) error {
	cursor := StartOfTable(table)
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
