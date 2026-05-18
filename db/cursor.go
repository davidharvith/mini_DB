// Package cursor provides navigation and value retrieval from B-tree leaf nodes.
// Cursors track the current position during table scans and are used to
// traverse results in sorted order (from leaf node chains).
package db

import (
	"fmt"
)

// Cursor represents a position within the B-tree table.
// It points to a specific cell in a leaf node and tracks iteration state.
type Cursor struct {
	Table      *Table // The table this cursor operates on
	PageNum    int    // Page number of the current leaf node
	CellNum    int    // Cell index within that leaf node
	EndOfTable bool   // True when iteration has passed the last row
}

// GetCursorValue returns the row value at the cursor's current position.
// Returns an error if the page number is out of bounds or if page retrieval fails.
func GetCursorValue(cursor *Cursor) ([]byte, error) {
	table := cursor.Table
	pageNum := cursor.PageNum
	cellNum := cursor.CellNum
	if pageNum >= MAX_PAGES_PER_TABLE {
		return nil, fmt.Errorf("page number out of bounds: %d while using cursor", pageNum)
	}
	page, err := table.Pager.GetPage(pageNum)
	if err != nil {
		return nil, err
	}
	node, err := NewNode(page).AsLeaf()
	if err != nil {
		return nil, err
	}
	return node.Value(uint32(cellNum))
}

// StartOfTable returns a cursor pointing to the first row in the table (by key order).
// Finds the leftmost leaf node and positions the cursor at cell 0.
// Returns nil if table initialization fails.
func StartOfTable(t *Table) (*Cursor, error) {
	cursor, err := t.findInsertPosition(0)
	if err != nil {
		return nil, err
	}
	node, err := NewNode(t.Pager.Pages[cursor.PageNum]).AsLeaf()
	if err != nil {
		return nil, err
	}
	cursor.EndOfTable = node.NumCells() == 0
	return cursor, nil
}

// Advance moves the cursor to the next row in the table.
// Moves to the next cell in the current leaf, or follows the leaf chain to the next leaf.
// Sets EndOfTable to true when there are no more rows to iterate.
func (c *Cursor) Advance() {
	data, err := c.Table.Pager.GetPage(c.PageNum)
	if err != nil {
		c.EndOfTable = true
		return
	}
	node, err := NewNode(data).AsLeaf()
	if err != nil {
		return
	}
	c.CellNum++
	if c.CellNum >= int(node.NumCells()) {
		nextPageNum := node.NextLeaf()
		if nextPageNum == 0 {
			c.EndOfTable = true
		} else {
			c.PageNum = int(nextPageNum)
			c.CellNum = 0
		}
	}
}
