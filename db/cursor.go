package db

import (
	"fmt"
)

type Cursor struct {
	Table      *Table
	PageNum    int
	CellNum    int
	EndOfTable bool
}

func GetCursorValue(cursor *Cursor) ([]byte, error) {
	table := cursor.Table
	pageNum := cursor.PageNum
	cellNum := cursor.CellNum
	if pageNum >= MAX_PAGES_PER_TABLE {
		return nil, fmt.Errorf("Page number out of bounds: %d", pageNum)
	}
	page, err := table.Pager.GetPage(pageNum)
	if err != nil {
		return nil, err
	}
	return LeafNodeValue(page, uint32(cellNum)), nil
}

func StartOfTable(t *Table) *Cursor {
	cursor, err := t.findInsertPosition(0)
	if err != nil {
		return nil
	}
	cursor.EndOfTable = GetLeafNodeNumCells(cursor.Table.Pager.Pages[cursor.PageNum]) == 0
	return cursor
}

func (c *Cursor) Advance() {
	node, err := c.Table.Pager.GetPage(c.PageNum)
	if err != nil {
		return
	}
	c.CellNum++
	if c.CellNum >= int(GetLeafNodeNumCells(node)) {
		nextPageNum := GetLeafNodeNextLeaf(node)
		if nextPageNum == 0 {
			c.EndOfTable = true
		} else {
			c.PageNum = int(nextPageNum)
			c.CellNum = 0
		}
	}
}
