// Package db provides a B-tree based in-memory database implementation
// with support for row insertion, scanning, and persistence to disk.
package db

import (
	"fmt"
)

// InitLeafNode initializes a raw leaf node by setting its type and cell count to zero.
func InitLeafNode(data []byte) (*LeafNode, error) {
	SetNodeType(NodeLeaf, data)
	res, err := NewNode(data).AsLeaf()
	if err != nil {
		return nil, err
	}
	res.SetNumCells(0)
	return res, nil
}

// InitializeLeafNode initializes all fields of a new leaf node.
func InitializeLeafNode(data []byte) (*LeafNode, error) {
	SetNodeType(NodeLeaf, data)
	leafNode, err := NewNode(data).AsLeaf()
	if err != nil {
		return nil, err
	}
	leafNode.SetIsRoot(false)
	leafNode.SetNumCells(0)
	leafNode.SetNextLeaf(0)
	return leafNode, nil
}

// LeafNodeInsert inserts a key-value pair into a leaf node at the cursor's position.
// If the leaf is full (>= LEAF_NODE_MAX_CELLS), delegates to LeafNodeSplitAndInsert.
// Otherwise, shifts cells to make room and inserts the new cell in sorted position.
func LeafNodeInsert(c *Cursor, key uint32, value *Row) error {
	data, err := c.Table.Pager.GetPage(c.PageNum)
	if err != nil {
		return err
	}
	node, err := NewNode(data).AsLeaf()
	numCells := node.NumCells()
	if numCells >= LEAF_NODE_MAX_CELLS {
		return LeafNodeSplitAndInsert(c, key, value)
	}
	if c.CellNum < int(numCells) {
		for i := numCells; i > uint32(c.CellNum); i-- {
			copy(node.Cell(i), node.Cell(i-1))
		}
	}
	node.SetNumCells(numCells + 1)
	node.SetKey(uint32(c.CellNum), key)
	val, err := node.Value(uint32(c.CellNum))
	if err != nil {
		return err
	}
	SerializeRow(value, val)
	return nil
}

// LeafNodeSplitAndInsert handles insertion when a leaf node is full.
// Creates a new leaf node, redistributes cells between old and new leaves,
// updates parent pointer and leaf chain links, then notifies the parent.
// If splitting the root, calls CreateNewRoot.
func LeafNodeSplitAndInsert(c *Cursor, key uint32, value *Row) error {
	data, err := c.Table.Pager.GetPage(c.PageNum)
	if err != nil {
		return err
	}
	oldNode, err := NewNode(data).AsLeaf()
	if err != nil {
		return err
	}
	newNodeNum, err := c.Table.Pager.GetUnusedPageNum()
	if err != nil {
		return err
	}
	newNode, err := c.Table.Pager.GetPage(newNodeNum)
	if err != nil {
		return err
	}
	newLeafNode, err := InitializeLeafNode(newNode)
	if err != nil {
		return err
	}
	newLeafNode.SetNextLeaf(oldNode.NextLeaf())
	oldNode.SetNextLeaf(uint32(newNodeNum))
	total := int(LEAF_NODE_MAX_CELLS + 1)
	insertAt := c.CellNum

	var tempKeys [LEAF_NODE_MAX_CELLS + 1]uint32
	var tempValues [LEAF_NODE_MAX_CELLS + 1][ROW_SIZE]byte
	for i := 0; i < total; i++ {
		if i == insertAt {
			tempKeys[i] = key
			SerializeRow(value, tempValues[i][:])
			continue
		}
		oldIndex := i
		if i > insertAt {
			oldIndex = i - 1
		}
		tempKeys[i], err = oldNode.Key(uint32(oldIndex))
		if err != nil {
			return err
		}
		valueBytes, err := oldNode.Value(uint32(oldIndex))
		if err != nil {
			return err
		}
		copy(tempValues[i][:], valueBytes)
	}

	rightCount := total / 2
	leftCount := total - rightCount
	oldNode.SetNumCells(uint32(leftCount))
	for i := 0; i < leftCount; i++ {
		err = oldNode.SetKey(uint32(i), tempKeys[i])
		if err != nil {
			return err
		}
		err = oldNode.SetValue(uint32(i), tempValues[i][:])
		if err != nil {
			return err
		}
	}
	newLeafNode.SetNumCells(uint32(rightCount))
	for i := 0; i < rightCount; i++ {
		err = newLeafNode.SetKey(uint32(i), tempKeys[leftCount+i])
		if err != nil {
			return err
		}
		err = newLeafNode.SetValue(uint32(i), tempValues[leftCount+i][:])
		if err != nil {
			return err
		}
	}
	if oldNode.IsRoot() {
		oldNode.SetIsRoot(false)
		return c.Table.CreateNewRoot(newNodeNum)
	}
	parentNodeNum := oldNode.Parent()
	newLeafNode.SetParent(parentNodeNum)
	newMaxKey, err := GetMaxKey(c.Table, newLeafNode.data)
	if err != nil {
		return err
	}
	parent, err := c.Table.Pager.GetPage(int(parentNodeNum))
	if err != nil {
		return err
	}
	parentNode, err := NewNode(parent).AsInternal()
	if err != nil {
		return err
	}
	keyIndex, isRightChild, err := GetInternalNodeChildKeyIndex(*parentNode, uint32(c.PageNum))
	if err != nil {
		return err
	}
	if !isRightChild {
		if err := parentNode.SetKey(keyIndex, newMaxKey); err != nil {
			return err
		}
	}

	return internalNodeInsert(c.Table, parentNodeNum, uint32(newNodeNum))
}

// internalNodeInsert inserts a new child pointer into an internal node.
// The child is identified by childNodeNum and positioned by its maximum key.
// If the internal node is full, delegates to InternalNodeSplitAndInsert.
func internalNodeInsert(table *Table, parentNum uint32, childNodeNum uint32) error {
	parentData, err := table.Pager.GetPage(int(parentNum))
	if err != nil {
		return err
	}
	parent, err := NewNode(parentData).AsInternal()
	if err != nil {
		return err
	}
	childNode, err := table.Pager.GetPage(int(childNodeNum))
	if err != nil {
		return err
	}
	childNodeMaxKey, err := GetMaxKey(table, childNode)
	if err != nil {
		return err
	}
	numKeys := parent.NumKeys()
	if numKeys >= INTERNAL_NODE_MAX_CELLS {
		return InternalNodeSplitAndInsert(table, parentNum, childNodeNum)
	}

	rightChildPageNum := parent.RightChild()
	if rightChildPageNum == INVALID_PAGE_NUM {
		parent.SetRightChild(childNodeNum)
		return nil
	}
	rightChildNode, err := table.Pager.GetPage(int(rightChildPageNum))
	if err != nil {
		return err
	}
	rightChildMaxKey, err := GetMaxKey(table, rightChildNode)
	if err != nil {
		return err
	}
	index, err := GetInternalNodeKeyIndex(*parent, childNodeMaxKey)
	if err != nil {
		return err
	}

	parent.SetNumKeys(numKeys + 1)
	if childNodeMaxKey > rightChildMaxKey {
		err = parent.SetChild(numKeys, rightChildPageNum)
		if err != nil {
			return err
		}
		err = parent.SetKey(numKeys, rightChildMaxKey)
		if err != nil {
			return err
		}
		parent.SetRightChild(childNodeNum)
	} else {
		for i := numKeys; i > index; i-- {
			copy(parent.data[INTERNAL_NODE_HEADER_SIZE+i*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+(i+1)*INTERNAL_NODE_CELL_SIZE], parent.data[INTERNAL_NODE_HEADER_SIZE+(i-1)*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+i*INTERNAL_NODE_CELL_SIZE])
		}
		err = parent.SetChild(index, childNodeNum)
		if err != nil {
			return err
		}
		err = parent.SetKey(index, childNodeMaxKey)
		if err != nil {
			return err
		}
	}
	return nil
}

// InternalNodeSplitAndInsert handles insertion when an internal node is full.
// Redistributes keys and child pointers between old and new internal nodes.
// If splitting the root, calls CreateNewRoot.
// Properly rewires parent pointers of all affected children.
func InternalNodeSplitAndInsert(table *Table, parentNum, childNodeNum uint32) error {
	originalParentNum := parentNum
	originalParentData, err := table.Pager.GetPage(int(originalParentNum))
	if err != nil {
		return err
	}
	originalParentNode, err := NewNode(originalParentData).AsInternal()
	if err != nil {
		return err
	}
	childNodeData, err := table.Pager.GetPage(int(childNodeNum))
	if err != nil {
		return err
	}
	childNodeMaxKey, err := GetMaxKey(table, childNodeData)
	if err != nil {
		return err
	}

	rootFlag := originalParentNode.IsRoot()
	var newParentNum int
	var newParentNode *InternalNode
	var parentOfOriginalNum uint32
	if rootFlag {
		newParentNode, newParentNum, err = AllocateAndInitializeInternalNode(table)
		if err != nil {
			return err
		}
		parentOfOriginalNum = uint32(table.RootpageNum)
	} else {
		parentOfOriginalNum = GetParent(originalParentNode.data)
		newParentNode, newParentNum, err = AllocateAndInitializeInternalNode(table)
		if err != nil {
			return err
		}
	}

	curPageNum := originalParentNode.RightChild()
	curData, err := table.Pager.GetPage(int(curPageNum))
	if err != nil {
		return err
	}
	curNode := NewNode(curData)

	err = internalNodeInsert(table, uint32(newParentNum), curPageNum)
	if err != nil {
		return err
	}
	SetParent(curNode.data, uint32(newParentNum))
	originalParentNode.SetRightChild(INVALID_PAGE_NUM)
	for i := INTERNAL_NODE_MAX_CELLS - 1; i >= INTERNAL_NODE_MAX_CELLS/2; i-- {
		curPageNum, err = originalParentNode.Child(i)
		if err != nil {
			return err
		}
		curData, err = table.Pager.GetPage(int(curPageNum))
		if err != nil {
			return err
		}
		curNode = NewNode(curData)
		err = internalNodeInsert(table, uint32(newParentNum), curPageNum)
		if err != nil {
			return err
		}
		SetParent(curNode.data, uint32(newParentNum))
		originalParentNode.SetNumKeys(originalParentNode.NumKeys() - 1)
	}
	originalNumKeys := originalParentNode.NumKeys()
	nextChildPageNum, err := originalParentNode.Child(originalNumKeys - 1)
	if err != nil {
		return err
	}
	originalParentNode.SetRightChild(nextChildPageNum)
	originalParentNode.SetNumKeys(originalNumKeys - 1)
	maxAfterSplit, err := GetMaxKey(table, originalParentNode.data)
	if err != nil {
		return err
	}
	var destPageNum uint32
	if childNodeMaxKey < maxAfterSplit {
		destPageNum = originalParentNum
	} else {
		destPageNum = uint32(newParentNum)
	}
	err = internalNodeInsert(table, destPageNum, childNodeNum)
	if err != nil {
		return err
	}
	SetParent(childNodeData, destPageNum)

	if !rootFlag {
		parentData, err := table.Pager.GetPage(int(parentOfOriginalNum))
		if err != nil {
			return err
		}
		parentNode, err := NewNode(parentData).AsInternal()
		if err != nil {
			return err
		}
		updatedMaxKey, err := GetMaxKey(table, originalParentNode.data)
		if err != nil {
			return err
		}
		keyIndex, isRightChild, err := GetInternalNodeChildKeyIndex(*parentNode, originalParentNum)
		if err != nil {
			return err
		}
		if !isRightChild {
			if err := parentNode.SetKey(keyIndex, updatedMaxKey); err != nil {
				return err
			}
		}
	}

	if rootFlag {
		return table.CreateNewRoot(newParentNum)
	}
	if err := internalNodeInsert(table, parentOfOriginalNum, uint32(newParentNum)); err != nil {
		return err
	}
	SetParent(newParentNode.data, parentOfOriginalNum)
	return nil
}

// GetInternalNodeChildKeyIndex returns the key index for a child page in an internal node.
// Key(i) stores the max key of Child(i). The right child has no key slot (isRightChild=true).
func GetInternalNodeChildKeyIndex(parent InternalNode, childPageNum uint32) (uint32, bool, error) {
	numKeys := parent.NumKeys()
	for i := uint32(0); i < numKeys; i++ {
		child, err := parent.Child(i)
		if err != nil {
			return 0, false, err
		}
		if child == childPageNum {
			return i, false, nil
		}
	}
	if parent.RightChild() == childPageNum {
		return numKeys, true, nil
	}
	return 0, false, fmt.Errorf("child page %d not found in internal node", childPageNum)
}

// GetInternalNodeKeyIndex performs binary search to find the index of a key in an internal node.
func GetInternalNodeKeyIndex(parent InternalNode, oldKey uint32) (uint32, error) {
	left, right := uint32(0), parent.NumKeys()
	key, err := BinarySearch(left, right, parent.data, oldKey, GenericNodeKey)
	if err != nil {
		return 0, err
	}
	return key, nil
}

// GetMaxKey recursively finds the maximum key in the subtree rooted at node.
// For leaf nodes, returns the last key. For internal nodes, follows the right child.
func GetMaxKey(table *Table, node []byte) (uint32, error) {
	switch GetNodeType(node) {
	case NodeInternal:
		internalNode, err := NewNode(node).AsInternal()
		if err != nil {
			return 0, err
		}
		rightChildNum := internalNode.RightChild()
		rightChild, err := table.Pager.GetPage(int(rightChildNum))
		if err != nil {
			return 0, fmt.Errorf("Failed to get right child of internal node: %v", err)
		}
		return GetMaxKey(table, rightChild)
	case NodeLeaf:
		leafNode, err := NewNode(node).AsLeaf()
		if err != nil {
			return 0, err
		}

		return leafNode.Key(leafNode.NumCells() - 1)
	default:
		return 0, fmt.Errorf("Unknown node type: %d", GetNodeType(node))
	}
}

// AllocateAndInitializeInternalNode allocates a page and initializes a new internal node.
func AllocateAndInitializeInternalNode(table *Table) (*InternalNode, int, error) {
	pageNum, err := table.Pager.GetUnusedPageNum()
	if err != nil {
		return nil, 0, err
	}
	pageData, err := table.Pager.GetPage(pageNum)
	if err != nil {
		return nil, 0, err
	}
	node, err := InitializeInternalNode(NewNode(pageData))
	if err != nil {
		return nil, 0, err
	}
	return node, pageNum, nil
}
