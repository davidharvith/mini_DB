package db

import (
	"encoding/binary"
	"fmt"
)

func LeafNodeNumCells(node []byte) []byte {
	return node[LEAF_NODE_NUM_CELLS_OFFSET : LEAF_NODE_NUM_CELLS_OFFSET+LEAF_NODE_NUM_CELLS_SIZE]
}

func LeafNodeCell(node []byte, cellNum uint32) []byte {
	offset := LEAF_NODE_HEADER_SIZE + cellNum*LEAF_NODE_CELL_SIZE
	return node[offset : offset+LEAF_NODE_CELL_SIZE]
}

func LeafNodeKey(node []byte, cellNum uint32) []byte {
	return LeafNodeCell(node, cellNum)[LEAF_NODE_KEY_OFFSET : LEAF_NODE_KEY_OFFSET+LEAF_NODE_KEY_SIZE]
}

func LeafNodeValue(node []byte, cellNum uint32) []byte {
	return LeafNodeCell(node, cellNum)[LEAF_NODE_VALUE_OFFSET : LEAF_NODE_VALUE_OFFSET+LEAF_NODE_VALUE_SIZE]
}

func InitLeafNode(node []byte) {
	node[NODE_TYPE_OFFSET] = NodeLeaf
	LeafNodeNumCells(node)[0] = 0
}

func GetLeafNodeNumCells(node []byte) uint32 {
	return binary.LittleEndian.Uint32(LeafNodeNumCells(node))
}

func SetLeafNodeNumCells(node []byte, n uint32) {
	binary.LittleEndian.PutUint32(LeafNodeNumCells(node), n)
}

func GetLeafNodeKey(node []byte, cellNum uint32) uint32 {
	return binary.LittleEndian.Uint32(LeafNodeKey(node, cellNum))
}

func SetLeafNodeKey(node []byte, cellNum uint32, key uint32) {
	binary.LittleEndian.PutUint32(LeafNodeKey(node, cellNum), key)
}

func SetLeafNodeValue(node []byte, cellNum uint32, value []byte) {
	copy(LeafNodeValue(node, cellNum), value)
}

func SetLeafNodeKeyAndValue(node []byte, cellNum uint32, key uint32, value []byte) {
	SetLeafNodeKey(node, cellNum, key)
	SetLeafNodeValue(node, cellNum, value)
}

func GetLeafNodeKeyAndValue(node []byte, cellNum uint32) (uint32, []byte) {
	key := GetLeafNodeKey(node, cellNum)
	value := LeafNodeValue(node, cellNum)
	return key, value
}

func GetLeafNodeNextLeaf(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[LEAF_NODE_NEXT_LEAF_OFFSET : LEAF_NODE_NEXT_LEAF_OFFSET+LEAF_NODE_NEXT_LEAF_SIZE])
}

func SetLeafNodeNextLeaf(node []byte, nextLeaf uint32) {
	binary.LittleEndian.PutUint32(node[LEAF_NODE_NEXT_LEAF_OFFSET:LEAF_NODE_NEXT_LEAF_OFFSET+LEAF_NODE_NEXT_LEAF_SIZE], nextLeaf)
}

func GetNodeType(node []byte) byte {
	return node[NODE_TYPE_OFFSET]
}

func SetNodeType(node []byte, nodeType byte) {
	node[NODE_TYPE_OFFSET] = nodeType
}

func GetIsRoot(node []byte) bool {
	return node[IS_ROOT_OFFSET] == 1
}

func GetPerantNodeNum(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[PARENT_POINTER_OFFSET : PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE])
}

func SetPerantNodeNum(node []byte, perantNodeNum uint32) {
	binary.LittleEndian.PutUint32(node[PARENT_POINTER_OFFSET:PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE], perantNodeNum)
}

func SetIsRoot(newNode []byte, isRoot bool) {
	if isRoot {
		newNode[IS_ROOT_OFFSET] = 1
	} else {
		newNode[IS_ROOT_OFFSET] = 0
	}
}
func InitializeLeafNode(node []byte) {
	SetNodeType(node, NodeLeaf)
	SetIsRoot(node, false)
	SetLeafNodeNumCells(node, 0)
	SetLeafNodeNextLeaf(node, uint32(0))
}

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
	perantNodeNum := GetPerantNodeNum(oldNode)
	SetPerantNodeNum(newNode, perantNodeNum)
	oldMaxKey := GetMaxKey(oldNode)
	newMaxKey := GetMaxKey(newNode)
	perant, err := c.Table.Pager.GetPage(int(perantNodeNum))
	if err != nil {
		return err
	}

	updateInternalNodeKey(perant, oldMaxKey, newMaxKey)
	err = internalNodeInsert(c.Table, perantNodeNum, uint32(newNodeNum))
	if err != nil {
		return err
	}
	return fmt.Errorf("Need to implement spliting internal node.")
}

func internalNodeInsert(table *Table, perantNum uint32, childNodeNum uint32) error {
	perant, err := table.Pager.GetPage(int(perantNum))
	if err != nil {
		return err
	}
	childNode, err := table.Pager.GetPage(int(childNodeNum))
	if err != nil {
		return err
	}
	childNodeMaxKey := GetMaxKey(childNode)
	index := GetInternalNodeKeyIndex(perant, childNodeMaxKey)
	numKeys := GetInternalNodeNumKeys(perant)
	SetInternalNodeNumKeys(perant, numKeys+1)
	if numKeys >= INTERNAL_NODE_MAX_CELLS {
		return InternalNodeSplitAndInsert(table, perantNum, childNodeNum)
	}
	rightChildPageNum := GetInternalNodeRightChild(perant)
	rightChildNode, err := table.Pager.GetPage(int(rightChildPageNum))
	if err != nil {
		return err
	}
	if childNodeMaxKey > GetMaxKey(rightChildNode) {
		SetInternalNodeChild(perant, numKeys, GetInternalNodeRightChild(perant))
		SetInternalNodeKey(perant, numKeys, GetMaxKey(rightChildNode))
		SetInternalNodeRightChild(perant, childNodeNum)
	} else {
		for i := numKeys; i > index; i-- {
			copy(perant[INTERNAL_NODE_HEADER_SIZE+i*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+(i+1)*INTERNAL_NODE_CELL_SIZE], perant[INTERNAL_NODE_HEADER_SIZE+(i-1)*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+i*INTERNAL_NODE_CELL_SIZE])
		}
		SetInternalNodeChild(perant, index, childNodeNum)
		SetInternalNodeKey(perant, index, childNodeMaxKey)
	}
	return nil
}

func InternalNodeSplitAndInsert(table *Table, perantNum, childNodeNum uint32) error {
	panic("unimplemented")
}

func updateInternalNodeKey(perant []byte, oldKey, newKey uint32) {
	index := GetInternalNodeKeyIndex(perant, oldKey)
	SetInternalNodeKey(perant, index, newKey)
}

func GetInternalNodeKeyIndex(perant []byte, oldKey uint32) uint32 {
	left, right := uint32(0), GetInternalNodeNumKeys(perant)
	for left < right {
		mid := (right + left) / 2
		if GetInternalNodeKey(perant, mid) == oldKey {
			return mid
		} else if GetInternalNodeKey(perant, mid) < oldKey {
			left = mid + 1
		} else {
			right = mid
		}
	}
	return left
}

func SetInternalNodeNumKeys(node []byte, n uint32) {
	binary.LittleEndian.PutUint32(node[INTERNAL_NODE_NUM_KEYS_OFFSET:INTERNAL_NODE_NUM_KEYS_OFFSET+INTERNAL_NODE_NUM_KEYS_SIZE], n)
}

func GetInternalNodeNumKeys(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[INTERNAL_NODE_NUM_KEYS_OFFSET : INTERNAL_NODE_NUM_KEYS_OFFSET+INTERNAL_NODE_NUM_KEYS_SIZE])
}

func GetInternalNodeRightChild(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[INTERNAL_NODE_RIGHT_CHILD_OFFSET : INTERNAL_NODE_RIGHT_CHILD_OFFSET+INTERNAL_NODE_RIGHT_CHILD_SIZE])
}

func SetInternalNodeRightChild(node []byte, child uint32) {
	binary.LittleEndian.PutUint32(node[INTERNAL_NODE_RIGHT_CHILD_OFFSET:INTERNAL_NODE_RIGHT_CHILD_OFFSET+INTERNAL_NODE_RIGHT_CHILD_SIZE], child)
}

func GetInternalNodeKey(node []byte, keyNum uint32) uint32 {
	return binary.LittleEndian.Uint32(node[INTERNAL_NODE_HEADER_SIZE+keyNum*INTERNAL_NODE_CELL_SIZE+INTERNAL_NODE_KEY_SIZE : INTERNAL_NODE_HEADER_SIZE+(keyNum+1)*INTERNAL_NODE_CELL_SIZE+INTERNAL_NODE_KEY_SIZE])
}

func SetInternalNodeKey(node []byte, keyNum uint32, key uint32) {
	binary.LittleEndian.PutUint32(node[INTERNAL_NODE_HEADER_SIZE+keyNum*INTERNAL_NODE_CELL_SIZE+INTERNAL_NODE_KEY_SIZE:INTERNAL_NODE_HEADER_SIZE+(keyNum+1)*INTERNAL_NODE_CELL_SIZE+INTERNAL_NODE_KEY_SIZE], key)
}

func GetInternalNodeChild(node []byte, childNum uint32) (uint32, error) {
	if childNum > GetInternalNodeNumKeys(node) {
		return 0, fmt.Errorf("Tried to access child_num %d > num_keys %d", childNum, GetInternalNodeNumKeys(node))
	} else if childNum == GetInternalNodeNumKeys(node) {
		rightChildNum := GetInternalNodeRightChild(node)
		if rightChildNum == INVALID_PAGE_NUM {
			return 0, fmt.Errorf("Tried to access right child of internal node with no right child")
		}
		return rightChildNum, nil
	}
	resNodeNum := binary.LittleEndian.Uint32(node[INTERNAL_NODE_HEADER_SIZE+childNum*INTERNAL_NODE_CELL_SIZE : INTERNAL_NODE_HEADER_SIZE+((childNum+1)*INTERNAL_NODE_CELL_SIZE)])
	if resNodeNum == INVALID_PAGE_NUM {
		return 0, fmt.Errorf("Tried to access child_num %d but child was invalid", childNum)
	}
	return resNodeNum, nil
}

func SetInternalNodeChild(node []byte, childNum uint32, child uint32) error {
	if childNum > GetInternalNodeNumKeys(node) {
		return fmt.Errorf("Tried to access child_num %d > num_keys %d", childNum, GetInternalNodeNumKeys(node))
	}
	if childNum == GetInternalNodeNumKeys(node) {
		SetInternalNodeRightChild(node, child)
		return nil
	}
	binary.LittleEndian.PutUint32(node[INTERNAL_NODE_HEADER_SIZE+childNum*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+(childNum+1)*INTERNAL_NODE_CELL_SIZE], child)
	return nil
}

func InitializeInternalNode(node []byte) {
	SetNodeType(node, NodeInternal)
	SetInternalNodeNumKeys(node, 0)
	SetInternalNodeRightChild(node, INVALID_PAGE_NUM)
}

func GetMaxKey(node []byte) uint32 {
	switch GetNodeType(node) {
	case NodeInternal:
		return GetInternalNodeKey(node, GetInternalNodeNumKeys(node)-1)
	case NodeLeaf:
		return GetLeafNodeKey(node, GetLeafNodeNumCells(node)-1)
	default:
		panic(fmt.Sprintf("Unknown node type: %d", GetNodeType(node)))
	}
}
