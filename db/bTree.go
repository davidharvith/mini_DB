// Package db provides a B-tree based in-memory database implementation
// with support for row insertion, scanning, and persistence to disk.
package db

import (
	"encoding/binary"
	"fmt"
)

// Leaf node helper functions for binary layout navigation

// LeafNodeNumCells returns a byte slice pointing to the cell count field within a leaf node.
func LeafNodeNumCells(node []byte) []byte {
	return node[LEAF_NODE_NUM_CELLS_OFFSET : LEAF_NODE_NUM_CELLS_OFFSET+LEAF_NODE_NUM_CELLS_SIZE]
}

// LeafNodeCell returns a byte slice pointing to the data of the cellNum-th cell in the leaf.
func LeafNodeCell(node []byte, cellNum uint32) []byte {
	offset := LEAF_NODE_HEADER_SIZE + cellNum*LEAF_NODE_CELL_SIZE
	return node[offset : offset+LEAF_NODE_CELL_SIZE]
}

// LeafNodeKey returns a byte slice pointing to the key portion of a cell.
func LeafNodeKey(node []byte, cellNum uint32) []byte {
	return LeafNodeCell(node, cellNum)[LEAF_NODE_KEY_OFFSET : LEAF_NODE_KEY_OFFSET+LEAF_NODE_KEY_SIZE]
}

// LeafNodeValue returns a byte slice pointing to the row value portion of a cell.
func LeafNodeValue(node []byte, cellNum uint32) []byte {
	return LeafNodeCell(node, cellNum)[LEAF_NODE_VALUE_OFFSET : LEAF_NODE_VALUE_OFFSET+LEAF_NODE_VALUE_SIZE]
}

// InitLeafNode initializes a raw leaf node by setting its type and cell count to zero.
func InitLeafNode(node []byte) {
	node[NODE_TYPE_OFFSET] = NodeLeaf
	LeafNodeNumCells(node)[0] = 0
}

// GetLeafNodeNumCells retrieves the number of cells currently stored in a leaf node.
func GetLeafNodeNumCells(node []byte) uint32 {
	return binary.LittleEndian.Uint32(LeafNodeNumCells(node))
}

// SetLeafNodeNumCells updates the cell count in a leaf node.
func SetLeafNodeNumCells(node []byte, n uint32) {
	binary.LittleEndian.PutUint32(LeafNodeNumCells(node), n)
}

// GetLeafNodeKey retrieves the key from a specific cell in a leaf node.
func GetLeafNodeKey(node []byte, cellNum uint32) uint32 {
	return binary.LittleEndian.Uint32(LeafNodeKey(node, cellNum))
}

// SetLeafNodeKey stores a key value in a specific cell of a leaf node.
func SetLeafNodeKey(node []byte, cellNum uint32, key uint32) {
	binary.LittleEndian.PutUint32(LeafNodeKey(node, cellNum), key)
}

// SetLeafNodeValue copies row data into a cell's value portion.
func SetLeafNodeValue(node []byte, cellNum uint32, value []byte) {
	copy(LeafNodeValue(node, cellNum), value)
}

// SetLeafNodeKeyAndValue atomically sets both key and value for a cell.
func SetLeafNodeKeyAndValue(node []byte, cellNum uint32, key uint32, value []byte) {
	SetLeafNodeKey(node, cellNum, key)
	SetLeafNodeValue(node, cellNum, value)
}

// GetLeafNodeKeyAndValue atomically retrieves both key and value from a cell.
func GetLeafNodeKeyAndValue(node []byte, cellNum uint32) (uint32, []byte) {
	key := GetLeafNodeKey(node, cellNum)
	value := LeafNodeValue(node, cellNum)
	return key, value
}

// GetLeafNodeNextLeaf retrieves the page number of the next leaf node in the chain.
// Used for range scans and full table iteration.
func GetLeafNodeNextLeaf(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[LEAF_NODE_NEXT_LEAF_OFFSET : LEAF_NODE_NEXT_LEAF_OFFSET+LEAF_NODE_NEXT_LEAF_SIZE])
}

// SetLeafNodeNextLeaf stores the page number of the next leaf in the chain.
func SetLeafNodeNextLeaf(node []byte, nextLeaf uint32) {
	binary.LittleEndian.PutUint32(node[LEAF_NODE_NEXT_LEAF_OFFSET:LEAF_NODE_NEXT_LEAF_OFFSET+LEAF_NODE_NEXT_LEAF_SIZE], nextLeaf)
}

// Common node header accessor functions

// GetNodeType returns whether this node is internal (0) or a leaf (1).
func GetNodeType(node []byte) byte {
	return node[NODE_TYPE_OFFSET]
}

// SetNodeType sets the node type (internal or leaf).
func SetNodeType(node []byte, nodeType byte) {
	node[NODE_TYPE_OFFSET] = nodeType
}

// GetIsRoot returns true if this node is the tree root, false otherwise.
func GetIsRoot(node []byte) bool {
	return node[IS_ROOT_OFFSET] == 1
}

// GetparentNodeNum retrieves the page number of this node's parent.
// Note: This function name has a typo ("parent" is misspelled as "perant").
func GetparentNodeNum(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[PARENT_POINTER_OFFSET : PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE])
}

// SetparentNodeNum stores the page number of this node's parent.
// Note: This function name has a typo ("parent" is misspelled as "perant").
func SetparentNodeNum(node []byte, parentNodeNum uint32) {
	binary.LittleEndian.PutUint32(node[PARENT_POINTER_OFFSET:PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE], parentNodeNum)
}

// SetIsRoot marks a node as the root (isRoot=true) or not (isRoot=false).
func SetIsRoot(newNode []byte, isRoot bool) {
	if isRoot {
		newNode[IS_ROOT_OFFSET] = 1
	} else {
		newNode[IS_ROOT_OFFSET] = 0
	}
}
// InitializeLeafNode initializes all fields of a new leaf node.
func InitializeLeafNode(node []byte) {
	SetNodeType(node, NodeLeaf)
	SetIsRoot(node, false)
	SetLeafNodeNumCells(node, 0)
	SetLeafNodeNextLeaf(node, uint32(0))
}

// LeafNodeInsert inserts a key-value pair into a leaf node at the cursor's position.
// If the leaf is full (>= LEAF_NODE_MAX_CELLS), delegates to LeafNodeSplitAndInsert.
// Otherwise, shifts cells to make room and inserts the new cell in sorted position.
func LeafNodeInsert(c *Cursor, key uint32, value *Row) error {
	node, err := c.Table.Pager.GetPage(c.PageNum)
	if err != nil {
		return err
	}
	numCells := GetLeafNodeNumCells(node)
	if numCells >= LEAF_NODE_MAX_CELLS {
		return LeafNodeSplitAndInsert(c, key, value)
	}
	if c.CellNum < int(numCells) {
		for i := numCells; i > uint32(c.CellNum); i-- {
			copy(LeafNodeCell(node, i), LeafNodeCell(node, i-1))
		}
	}
	SetLeafNodeNumCells(node, numCells+1)
	SetLeafNodeKey(node, uint32(c.CellNum), key)
	SerializeRow(value, LeafNodeValue(node, uint32(c.CellNum)))
	return nil
}

// LeafNodeSplitAndInsert handles insertion when a leaf node is full.
// Creates a new leaf node, redistributes cells between old and new leaves,
// updates parent pointer and leaf chain links, then notifies the parent.
// If splitting the root, calls CreateNewRoot.
func LeafNodeSplitAndInsert(c *Cursor, key uint32, value *Row) error {
	oldNode, err := c.Table.Pager.GetPage(c.PageNum)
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
	InitializeLeafNode(newNode)
	SetLeafNodeNextLeaf(newNode, GetLeafNodeNextLeaf(oldNode))
	SetLeafNodeNextLeaf(oldNode, uint32(newNodeNum))
	total := int(LEAF_NODE_MAX_CELLS + 1)
	insertAt := c.CellNum

	tempKeys := make([]uint32, total)
	tempValues := make([][ROW_SIZE]byte, total)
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
		tempKeys[i] = GetLeafNodeKey(oldNode, uint32(oldIndex))
		copy(tempValues[i][:], LeafNodeValue(oldNode, uint32(oldIndex)))
	}

	rightCount := total / 2
	leftCount := total - rightCount

	for i := 0; i < leftCount; i++ {
		SetLeafNodeKey(oldNode, uint32(i), tempKeys[i])
		SetLeafNodeValue(oldNode, uint32(i), tempValues[i][:])
	}
	for i := 0; i < rightCount; i++ {
		SetLeafNodeKey(newNode, uint32(i), tempKeys[leftCount+i])
		SetLeafNodeValue(newNode, uint32(i), tempValues[leftCount+i][:])
	}
	SetLeafNodeNumCells(oldNode, uint32(leftCount))
	SetLeafNodeNumCells(newNode, uint32(rightCount))
	if GetIsRoot(oldNode) {
		SetIsRoot(oldNode, false)
		return c.Table.CreateNewRoot(newNodeNum)
	}
	parentNodeNum := GetparentNodeNum(oldNode)
	SetparentNodeNum(newNode, parentNodeNum)
	oldMaxKey, err := GetMaxKey(c.Table, oldNode)
	if err != nil {
		return err
	}
	newMaxKey, err := GetMaxKey(c.Table, newNode)
	if err != nil {
		return err
	}
	parent, err := c.Table.Pager.GetPage(int(parentNodeNum))
	if err != nil {
		return err
	}

	updateInternalNodeKey(parent, oldMaxKey, newMaxKey)
	err = internalNodeInsert(c.Table, parentNodeNum, uint32(newNodeNum))
	if err != nil {
		return err
	}
	return nil
}

// internalNodeInsert inserts a new child pointer into an internal node.
// The child is identified by childNodeNum and positioned by its maximum key.
// If the internal node is full, delegates to InternalNodeSplitAndInsert.
func internalNodeInsert(table *Table, parentNum uint32, childNodeNum uint32) error {
	parent, err := table.Pager.GetPage(int(parentNum))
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
	index := GetInternalNodeKeyIndex(parent, childNodeMaxKey)
	numKeys := GetInternalNodeNumKeys(parent)
	if numKeys >= INTERNAL_NODE_MAX_CELLS {
		return InternalNodeSplitAndInsert(table, parentNum, childNodeNum)
	}

	rightChildPageNum := GetInternalNodeRightChild(parent)
	if rightChildPageNum == INVALID_PAGE_NUM {
		SetInternalNodeRightChild(parent, childNodeNum)
		return nil
	}
	rightChildNode, err := table.Pager.GetPage(int(rightChildPageNum))
	if err != nil {
		return err
	}
	SetInternalNodeNumKeys(parent, numKeys+1)
	rightChildMaxKey, err := GetMaxKey(table, rightChildNode)
	if err != nil {
		return err
	}
	if childNodeMaxKey > rightChildMaxKey {
		err = SetInternalNodeChild(parent, numKeys, rightChildPageNum)
		if err != nil {
			return err
		}
		SetInternalNodeKey(parent, numKeys, rightChildMaxKey)
		SetInternalNodeRightChild(parent, childNodeNum)
	} else {
		for i := numKeys; i > index; i-- {
			copy(parent[INTERNAL_NODE_HEADER_SIZE+i*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+(i+1)*INTERNAL_NODE_CELL_SIZE], parent[INTERNAL_NODE_HEADER_SIZE+(i-1)*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+i*INTERNAL_NODE_CELL_SIZE])
		}
		err = SetInternalNodeChild(parent, index, childNodeNum)
		if err != nil {
			return err
		}
		SetInternalNodeKey(parent, index, childNodeMaxKey)
	}
	return nil
}

// InternalNodeSplitAndInsert handles insertion when an internal node is full.
// Redistributes keys and child pointers between old and new internal nodes.
// If splitting the root, calls CreateNewRoot.
// Properly rewires parent pointers of all affected children.
func InternalNodeSplitAndInsert(table *Table, parentNum, childNodeNum uint32) error {
	originalparentNum := parentNum
	originalparentNode, err := table.Pager.GetPage(int(parentNum))
	if err != nil {
		return err
	}
	originalparentMaxKey, err := GetMaxKey(table, originalparentNode)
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
	newparentNum, err := table.Pager.GetUnusedPageNum()
	if err != nil {
		return err
	}

	rootFlag := GetIsRoot(originalparentNode)
	var newparentNode []byte
	var parentOfOriginalNum uint32
	if rootFlag {
		err = table.CreateNewRoot(newparentNum)
		if err != nil {
			return err
		}
		newparentNode, err = table.Pager.GetPage(newparentNum)
		if err != nil {
			return err
		}
		rootNode, err := table.Pager.GetPage(table.RootpageNum)
		if err != nil {
			return err
		}
		originalparentNum, err = GetInternalNodeChild(rootNode, 0)
		if err != nil {
			return err
		}
		originalparentNode, err = table.Pager.GetPage(int(originalparentNum))
		if err != nil {
			return err
		}
		parentOfOriginalNum = uint32(table.RootpageNum)
	} else {
		parentOfOriginalNum = GetparentNodeNum(originalparentNode)
		newparentNode, err = table.Pager.GetPage(int(newparentNum))
		if err != nil {
			return err
		}
		InitializeInternalNode(newparentNode)
	}

	curPageNum := GetInternalNodeRightChild(originalparentNode)
	curNode, err := table.Pager.GetPage(int(curPageNum))
	if err != nil {
		return err
	}
	err = internalNodeInsert(table, uint32(newparentNum), curPageNum)
	if err != nil {
		return err
	}
	SetparentNodeNum(curNode, uint32(newparentNum))
	SetInternalNodeRightChild(originalparentNode, INVALID_PAGE_NUM)
	for i := INTERNAL_NODE_MAX_CELLS - 1; i >= INTERNAL_NODE_MAX_CELLS/2; i-- {
		curPageNum, err = GetInternalNodeChild(originalparentNode, uint32(i))
		if err != nil {
			return err
		}
		curNode, err = table.Pager.GetPage(int(curPageNum))
		if err != nil {
			return err
		}
		err = internalNodeInsert(table, uint32(newparentNum), curPageNum)
		if err != nil {
			return err
		}
		SetparentNodeNum(curNode, uint32(newparentNum))
		SetInternalNodeNumKeys(originalparentNode, GetInternalNodeNumKeys(originalparentNode)-1)
	}
	originalNumKeys := GetInternalNodeNumKeys(originalparentNode)
	nextChildPageNum, err := GetInternalNodeChild(originalparentNode, originalNumKeys-1)
	if err != nil {
		return err
	}
	SetInternalNodeRightChild(originalparentNode, nextChildPageNum)
	SetInternalNodeNumKeys(originalparentNode, originalNumKeys-1)
	maxAfterSplit, err := GetMaxKey(table, originalparentNode)
	if err != nil {
		return err
	}
	var destPageNum uint32
	if childNodeMaxKey < maxAfterSplit {
		destPageNum = originalparentNum
	} else {
		destPageNum = uint32(newparentNum)
	}
	err = internalNodeInsert(table, destPageNum, childNodeNum)
	if err != nil {
		return err
	}
	SetparentNodeNum(childNode, destPageNum)

	parentNode, err := table.Pager.GetPage(int(parentOfOriginalNum))
	if err != nil {
		return err
	}
	originalparentMaxKey, err = GetMaxKey(table, originalparentNode)
	if err != nil {
		return err
	}
	updateInternalNodeKey(parentNode, originalparentMaxKey, originalparentMaxKey)

	if !rootFlag {
		err = internalNodeInsert(table, parentOfOriginalNum, uint32(newparentNum))
		if err != nil {
			return err
		}
		SetparentNodeNum(newparentNode, parentOfOriginalNum)
	}
	return nil
}

// updateInternalNodeKey finds a key in the parent and updates it to a new value.
func updateInternalNodeKey(parent []byte, oldKey, newKey uint32) {
	index := GetInternalNodeKeyIndex(parent, oldKey)
	SetInternalNodeKey(parent, index, newKey)
}

// GetInternalNodeKeyIndex performs binary search to find the index of a key in an internal node.
func GetInternalNodeKeyIndex(parent []byte, oldKey uint32) uint32 {
	left, right := uint32(0), GetInternalNodeNumKeys(parent)
	for left < right {
		mid := (right + left) / 2
		if GetInternalNodeKey(parent, mid) == oldKey {
			return mid
		} else if GetInternalNodeKey(parent, mid) < oldKey {
			left = mid + 1
		} else {
			right = mid
		}
	}
	return left
}

// SetInternalNodeNumKeys updates the number of keys in an internal node.
func SetInternalNodeNumKeys(node []byte, n uint32) {
	binary.LittleEndian.PutUint32(node[INTERNAL_NODE_NUM_KEYS_OFFSET:INTERNAL_NODE_NUM_KEYS_OFFSET+INTERNAL_NODE_NUM_KEYS_SIZE], n)
}

// GetInternalNodeNumKeys retrieves the number of keys in an internal node.
func GetInternalNodeNumKeys(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[INTERNAL_NODE_NUM_KEYS_OFFSET : INTERNAL_NODE_NUM_KEYS_OFFSET+INTERNAL_NODE_NUM_KEYS_SIZE])
}

// GetInternalNodeRightChild retrieves the page number of the rightmost child.
func GetInternalNodeRightChild(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[INTERNAL_NODE_RIGHT_CHILD_OFFSET : INTERNAL_NODE_RIGHT_CHILD_OFFSET+INTERNAL_NODE_RIGHT_CHILD_SIZE])
}

// SetInternalNodeRightChild stores the page number of the rightmost child.
func SetInternalNodeRightChild(node []byte, child uint32) {
	binary.LittleEndian.PutUint32(node[INTERNAL_NODE_RIGHT_CHILD_OFFSET:INTERNAL_NODE_RIGHT_CHILD_OFFSET+INTERNAL_NODE_RIGHT_CHILD_SIZE], child)
}

// GetInternalNodeKey retrieves the key at a specific index within an internal node.
func GetInternalNodeKey(node []byte, keyNum uint32) uint32 {
	return binary.LittleEndian.Uint32(node[INTERNAL_NODE_HEADER_SIZE+keyNum*INTERNAL_NODE_CELL_SIZE+INTERNAL_NODE_KEY_SIZE : INTERNAL_NODE_HEADER_SIZE+(keyNum+1)*INTERNAL_NODE_CELL_SIZE+INTERNAL_NODE_KEY_SIZE])
}

// SetInternalNodeKey stores a key at a specific index within an internal node.
func SetInternalNodeKey(node []byte, keyNum uint32, key uint32) {
	binary.LittleEndian.PutUint32(node[INTERNAL_NODE_HEADER_SIZE+keyNum*INTERNAL_NODE_CELL_SIZE+INTERNAL_NODE_KEY_SIZE:INTERNAL_NODE_HEADER_SIZE+(keyNum+1)*INTERNAL_NODE_CELL_SIZE+INTERNAL_NODE_KEY_SIZE], key)
}

// GetInternalNodeChild retrieves the page number of the child at a specific index.
// For index == numKeys, returns the right child. Otherwise returns the child in that cell.
func GetInternalNodeChild(node []byte, childNum uint32) (uint32, error) {
	numKeys := GetInternalNodeNumKeys(node)
	if childNum > numKeys {
		return 0, fmt.Errorf("Tried to get child_num %d > num_keys %d", childNum, numKeys)
	} else if childNum == numKeys {
		rightChildNum := GetInternalNodeRightChild(node)
		if rightChildNum == INVALID_PAGE_NUM {
			return INVALID_PAGE_NUM, fmt.Errorf("Tried to access right child of internal node with no right child")
		}
		return rightChildNum, nil
	}
	resNodeNum := binary.LittleEndian.Uint32(node[INTERNAL_NODE_HEADER_SIZE+childNum*INTERNAL_NODE_CELL_SIZE : INTERNAL_NODE_HEADER_SIZE+((childNum+1)*INTERNAL_NODE_CELL_SIZE)])
	if resNodeNum == INVALID_PAGE_NUM {
		return 0, fmt.Errorf("Tried to access child_num %d but child was invalid", childNum)
	}
	return resNodeNum, nil
}

// SetInternalNodeChild stores a child page number at a specific index.
// For index == numKeys, stores the right child. Otherwise stores the child in that cell.
func SetInternalNodeChild(node []byte, childNum uint32, child uint32) error {
	if childNum > GetInternalNodeNumKeys(node) {
		return fmt.Errorf("Tried to set child_num %d > num_keys %d", childNum, GetInternalNodeNumKeys(node))
	}
	if childNum == GetInternalNodeNumKeys(node) {
		SetInternalNodeRightChild(node, child)
		return nil
	}
	binary.LittleEndian.PutUint32(node[INTERNAL_NODE_HEADER_SIZE+childNum*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+(childNum+1)*INTERNAL_NODE_CELL_SIZE], child)
	return nil
}

// InitializeInternalNode initializes all fields of a new internal node.
func InitializeInternalNode(node []byte) {
	SetNodeType(node, NodeInternal)
	SetInternalNodeNumKeys(node, 0)
	SetInternalNodeRightChild(node, INVALID_PAGE_NUM)
}

// GetMaxKey recursively finds the maximum key in the subtree rooted at node.
// For leaf nodes, returns the last key. For internal nodes, follows the right child.
func GetMaxKey(table *Table, node []byte) (uint32, error) {
	switch GetNodeType(node) {
	case NodeInternal:
		rightChildNum := GetInternalNodeRightChild(node)
		rightChild, err := table.Pager.GetPage(int(rightChildNum))
		if err != nil {
			return 0, fmt.Errorf("Failed to get right child of internal node: %v", err)
		}
		return GetMaxKey(table, rightChild)
	case NodeLeaf:
		return GetLeafNodeKey(node, GetLeafNodeNumCells(node)-1), nil
	default:
		return 0, fmt.Errorf("Unknown node type: %d", GetNodeType(node))
	}
}
