// Package table provides high-level database table operations.
// Tables manage the B-tree structure, page allocation, and coordinate
// between the pager (disk I/O) and tree operations (insertion, searching).
package db

import (
	"fmt"
	"os"
)

// Table represents a complete B-tree table.
// It maintains the root page number and delegates I/O to the pager.
type Table struct {
	RootpageNum int    // Page number of the root node (always 1)
	Pager       *Pager // Manages page cache and disk I/O
}

// CreateNewRoot promotes the current root to an internal node and creates a new root.
// Used when the root node is full and needs to be split.
// The old root becomes the left child, rightPageNum becomes the right child,
// and a new internal root node is created as their parent.
func (t *Table) CreateNewRoot(rightPageNum int) error {
	rootPage, err := t.Pager.GetPage(t.RootpageNum)
	if err != nil {
		return err
	}
	rightPage, err := t.Pager.GetPage(rightPageNum)
	if err != nil {
		return err
	}
	leftPageNum, err := t.Pager.GetUnusedPageNum()
	if err != nil {
		return err
	}
	leftPage, err := t.Pager.GetPage(leftPageNum)
	if err != nil {
		return err
	}

	if GetNodeType(rootPage) == NodeInternal {
		InitializeInternalNode(leftPage)
		InitializeInternalNode(rightPage)
	}
	copy(leftPage, rootPage)
	SetIsRoot(leftPage, false)

	var child []byte
	if GetNodeType(leftPage) == NodeInternal {
		for i := uint32(0); i < GetInternalNodeNumKeys(leftPage); i++ {
			childNum, err := GetInternalNodeChild(leftPage, i)
			if err != nil {
				return err
			}
			child, err = t.Pager.GetPage(int(childNum))
			if err != nil {
				return err
			}
			SetparentNodeNum(child, uint32(leftPageNum))
		}
		child, err = t.Pager.GetPage(int(GetInternalNodeRightChild(leftPage)))
		SetparentNodeNum(child, uint32(leftPageNum))
	}
	InitializeInternalNode(rootPage)
	SetIsRoot(rootPage, true)
	SetInternalNodeNumKeys(rootPage, 1)
	SetInternalNodeChild(rootPage, 0, uint32(leftPageNum))
	leftChildMaxKey, err := GetMaxKey(t, leftPage)
	if err != nil {
		return err
	}
	SetparentNodeNum(leftPage, uint32(t.RootpageNum))

	SetparentNodeNum(rightPage, uint32(t.RootpageNum))
	SetInternalNodeKey(rootPage, 0, leftChildMaxKey)
	SetInternalNodeRightChild(rootPage, uint32(rightPageNum))
	return nil
}

// findInsertPosition locates the leaf node where a key should be inserted.
// Handles navigation through internal nodes and returns a cursor positioned
// at the correct cell location within the target leaf.
func (t *Table) findInsertPosition(key uint32) (*Cursor, error) {
	rootNode, err := t.Pager.GetPage(t.RootpageNum)
	if err != nil {
		return nil, err
	}
	if GetNodeType(rootNode) == NodeLeaf {
		return t.FindLeafNodeInsertPosition(t.RootpageNum, key)
	} else {
		return t.FindInternalNodeInsertPosition(t.RootpageNum, key)
	}
}

// FindInternalNodeInsertPosition recursively searches an internal node to find the target leaf.
// Uses binary search on keys within internal nodes to route to the correct child.
// If it encounters a leaf node during traversal, it delegates to FindLeafNodeInsertPosition.
func (t *Table) FindInternalNodeInsertPosition(pageNum int, key uint32) (*Cursor, error) {
	node, err := t.Pager.GetPage(pageNum)
	if err != nil {
		return nil, err
	}
	if GetNodeType(node) == NodeLeaf {
		return t.FindLeafNodeInsertPosition(pageNum, key)
	}
	numKeys := GetInternalNodeNumKeys(node)
	left, right := uint32(0), numKeys
	for left < right {
		mid := left + (right-left)/2
		midKey := GetInternalNodeKey(node, mid)
		if key == midKey {
			left = mid + 1
			break
		} else if key < midKey {
			right = mid
		} else {
			left = mid + 1
		}
	}
	child, err := GetInternalNodeChild(node, left)
	if err != nil {
		return nil, err
	}
	return t.FindInternalNodeInsertPosition(int(child), key)
}

// FindLeafNodeInsertPosition returns a cursor pointing to where key should be inserted in a leaf node.
// Uses binary search to find the correct cell position while maintaining sorted order.
// If the key already exists, the cursor will point to that existing key's position.
func (t *Table) FindLeafNodeInsertPosition(pageNum int, key uint32) (*Cursor, error) {
	node, err := t.Pager.GetPage(pageNum)
	if err != nil {
		return nil, err
	}
	left, right := uint32(0), GetLeafNodeNumCells(node)
	for left < right {
		mid := left + (right-left)/2
		midKey := GetLeafNodeKey(node, mid)
		if key == midKey {
			left = mid
			break
		} else if key < midKey {
			right = mid
		} else {
			left = mid + 1
		}
	}
	return &Cursor{
		Table:      t,
		PageNum:    pageNum,
		CellNum:    int(left),
		EndOfTable: false,
	}, nil
}

// OpenDB opens or creates a database file and returns a Table ready for operations.
// If the file doesn't exist, it's created with one empty leaf node as the root.
// If it exists, the file must be a whole number of pages or an error is returned.
// WARNING: This function has a file handle leak on error paths before returning.
func OpenDB(filename string) (*Table, error) {
	file, err := os.OpenFile(filename, os.O_RDWR|os.O_CREATE, 0666)
	if err != nil {
		return nil, fmt.Errorf("failed to open database file: %w", err)
	}
	defer file.Close()
	fileInfo, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to get file info: %w", err)
	}
	fileLength := fileInfo.Size()
	pager := &Pager{
		File:       file,
		FileLength: fileLength,
		NumPages:   int(fileLength / PAGE_SIZE),
	}
	if fileLength%PAGE_SIZE != 0 {
		return nil, fmt.Errorf("DB file is not a whole number of pages. Corrupt file.")
	}
	res := Table{
		RootpageNum: 1,
		Pager:       pager,
	}
	if pager.NumPages == 0 {
		rootNode, err := pager.GetPage(res.RootpageNum)
		if err != nil {
			return nil, err
		}
		InitializeLeafNode(rootNode)
		SetIsRoot(rootNode, true)
	}
	return &res, nil
}

// Close flushes all cached pages to disk and closes the database file.
// Must be called to ensure modifications are persisted.
func (t *Table) Close() error {
	return t.Pager.Close(t)
}
