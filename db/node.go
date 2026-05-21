package db

import (
	"encoding/binary"
	"fmt"
)

type LeafNode struct {
	data []byte
}

func (n *LeafNode) NumCells() uint32 {
	return binary.LittleEndian.Uint32(n.data[LEAF_NODE_NUM_CELLS_OFFSET : LEAF_NODE_NUM_CELLS_OFFSET+LEAF_NODE_NUM_CELLS_SIZE])
}

func (n *LeafNode) SetNumCells(num uint32) {
	binary.LittleEndian.PutUint32(n.data[LEAF_NODE_NUM_CELLS_OFFSET:LEAF_NODE_NUM_CELLS_OFFSET+LEAF_NODE_NUM_CELLS_SIZE], num)
}

func (n *LeafNode) Key(idx uint32) (uint32, error) {
	if idx >= n.NumCells() {
		return 0, fmt.Errorf("index out of bounds")
	}
	offset := LEAF_NODE_HEADER_SIZE + idx*LEAF_NODE_CELL_SIZE
	return binary.LittleEndian.Uint32(n.data[offset : offset+LEAF_NODE_KEY_SIZE]), nil
}

func (n *LeafNode) SetKey(idx uint32, key uint32) error {
	if idx >= n.NumCells() {
		return fmt.Errorf("index out of bounds")
	}
	offset := LEAF_NODE_HEADER_SIZE + idx*LEAF_NODE_CELL_SIZE
	binary.LittleEndian.PutUint32(n.data[offset:offset+LEAF_NODE_KEY_SIZE], key)
	return nil
}

func (n *LeafNode) Value(idx uint32) ([]byte, error) {
	if idx >= n.NumCells() {
		return nil, fmt.Errorf("index out of bounds")
	}
	offset := LEAF_NODE_HEADER_SIZE + idx*LEAF_NODE_CELL_SIZE + LEAF_NODE_VALUE_OFFSET
	return n.data[offset : offset+LEAF_NODE_VALUE_SIZE], nil
}

func (n *LeafNode) SetValue(idx uint32, value []byte) error {
	if idx >= n.NumCells() {
		return fmt.Errorf("index out of bounds")
	}
	offset := LEAF_NODE_HEADER_SIZE + idx*LEAF_NODE_CELL_SIZE + LEAF_NODE_VALUE_OFFSET
	copy(n.data[offset:offset+LEAF_NODE_VALUE_SIZE], value)
	return nil
}

func (n *LeafNode) Cell(idx uint32) []byte {
	offset := LEAF_NODE_HEADER_SIZE + idx*LEAF_NODE_CELL_SIZE
	return n.data[offset : offset+LEAF_NODE_CELL_SIZE]
}

func (n *LeafNode) NextLeaf() uint32 {
	return binary.LittleEndian.Uint32(n.data[LEAF_NODE_NEXT_LEAF_OFFSET : LEAF_NODE_NEXT_LEAF_OFFSET+LEAF_NODE_NEXT_LEAF_SIZE])
}

func (n *LeafNode) SetNextLeaf(next uint32) {
	binary.LittleEndian.PutUint32(n.data[LEAF_NODE_NEXT_LEAF_OFFSET:LEAF_NODE_NEXT_LEAF_OFFSET+LEAF_NODE_NEXT_LEAF_SIZE], next)
}

func (n *LeafNode) IsRoot() bool {
	return n.data[IS_ROOT_OFFSET] == 1
}

func (n *LeafNode) SetIsRoot(isRoot bool) {
	if isRoot {
		n.data[IS_ROOT_OFFSET] = 1
	} else {
		n.data[IS_ROOT_OFFSET] = 0
	}
}

func (n *LeafNode) Parent() uint32 {
	return binary.LittleEndian.Uint32(n.data[PARENT_POINTER_OFFSET : PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE])
}

func (n *LeafNode) SetParent(parent uint32) {
	binary.LittleEndian.PutUint32(n.data[PARENT_POINTER_OFFSET:PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE], parent)
}

type InternalNode struct {
	data []byte
}

func (n *InternalNode) NumKeys() uint32 {
	return binary.LittleEndian.Uint32(n.data[INTERNAL_NODE_NUM_KEYS_OFFSET : INTERNAL_NODE_NUM_KEYS_OFFSET+INTERNAL_NODE_NUM_KEYS_SIZE])
}

func (n *InternalNode) SetNumKeys(num uint32) {
	binary.LittleEndian.PutUint32(n.data[INTERNAL_NODE_NUM_KEYS_OFFSET:INTERNAL_NODE_NUM_KEYS_OFFSET+INTERNAL_NODE_NUM_KEYS_SIZE], num)
}

func (n *InternalNode) Key(idx uint32) (uint32, error) {
	if idx >= n.NumKeys() {
		return 0, fmt.Errorf("index out of bounds")
	}
	offset := INTERNAL_NODE_HEADER_SIZE + idx*INTERNAL_NODE_CELL_SIZE + INTERNAL_NODE_KEY_SIZE
	return binary.LittleEndian.Uint32(n.data[offset : offset+INTERNAL_NODE_KEY_SIZE]), nil
}

func (n *InternalNode) SetKey(idx uint32, key uint32) error {
	if idx >= n.NumKeys() {
		return fmt.Errorf("index out of bounds")
	}
	offset := INTERNAL_NODE_HEADER_SIZE + idx*INTERNAL_NODE_CELL_SIZE + INTERNAL_NODE_KEY_SIZE
	binary.LittleEndian.PutUint32(n.data[offset:offset+INTERNAL_NODE_KEY_SIZE], key)
	return nil
}

func (n *InternalNode) Parent() (uint32, error) {
	return binary.LittleEndian.Uint32(n.data[PARENT_POINTER_OFFSET : PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE]), nil
}

func (n *InternalNode) SetParent(parent uint32) error {
	binary.LittleEndian.PutUint32(n.data[PARENT_POINTER_OFFSET:PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE], parent)
	return nil
}

func (n *InternalNode) RightChild() uint32 {

	offset := INTERNAL_NODE_RIGHT_CHILD_OFFSET
	return binary.LittleEndian.Uint32(n.data[offset : offset+INTERNAL_NODE_RIGHT_CHILD_SIZE])
}

func (n *InternalNode) SetRightChild(child uint32) {
	offset := INTERNAL_NODE_RIGHT_CHILD_OFFSET
	binary.LittleEndian.PutUint32(n.data[offset:offset+INTERNAL_NODE_RIGHT_CHILD_SIZE], child)
}

func (n *InternalNode) Child(idx uint32) (uint32, error) {
	if idx > n.NumKeys() {
		return 0, fmt.Errorf("index out of bounds")
	}
	if idx == n.NumKeys() {
		res := n.RightChild()
		if res == INVALID_PAGE_NUM {
			return 0, fmt.Errorf("right child is invalid")
		}
		return res, nil
	}
	return binary.LittleEndian.Uint32(n.data[INTERNAL_NODE_HEADER_SIZE+idx*INTERNAL_NODE_CELL_SIZE : INTERNAL_NODE_HEADER_SIZE+(idx+1)*INTERNAL_NODE_CELL_SIZE]), nil
}

func (n *InternalNode) SetChild(idx uint32, child uint32) error {
	if idx > n.NumKeys() {
		return fmt.Errorf("index out of bounds")
	}
	if idx == n.NumKeys() {
		n.SetRightChild(child)
		return nil
	}
	binary.LittleEndian.PutUint32(n.data[INTERNAL_NODE_HEADER_SIZE+idx*INTERNAL_NODE_CELL_SIZE:INTERNAL_NODE_HEADER_SIZE+(idx+1)*INTERNAL_NODE_CELL_SIZE], child)
	return nil
}

func (n *InternalNode) IsRoot() bool {
	return n.data[IS_ROOT_OFFSET] == 1
}

func (n *InternalNode) SetIsRoot(isRoot bool) {
	if isRoot {
		n.data[IS_ROOT_OFFSET] = 1
	} else {
		n.data[IS_ROOT_OFFSET] = 0
	}
}

// InitializeInternalNode initializes all fields of a new internal node.
func InitializeInternalNode(node *Node) (*InternalNode, error) {
	SetNodeType(NodeInternal, node.data)
	internalNode, err := node.AsInternal()

	if err != nil {
		return nil, err
	}

	internalNode.SetIsRoot(false)
	internalNode.SetNumKeys(uint32(0))
	internalNode.SetRightChild(INVALID_PAGE_NUM)
	return internalNode, nil
}

type Node struct {
	data []byte
}

func NewNode(data []byte) *Node {
	return &Node{data: data}
}

func (n *Node) AsLeaf() (*LeafNode, error) {
	if GetNodeType(n.data) != NodeLeaf {
		return nil, fmt.Errorf("node is not a leaf node")
	}
	return &LeafNode{data: n.data}, nil
}

func (n *Node) AsInternal() (*InternalNode, error) {
	if GetNodeType(n.data) != NodeInternal {
		return nil, fmt.Errorf("node is not an internal node")
	}
	return &InternalNode{data: n.data}, nil
}

func GetNodeType(node []byte) uint8 {
	return node[NODE_TYPE_OFFSET]
}

func SetNodeType(nodeType uint8, node []byte) {
	node[NODE_TYPE_OFFSET] = nodeType
}

func GetParentNodeNum(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[PARENT_POINTER_OFFSET : PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE])
}

// SetParentNodeNum stores the page number of this node's parent.
func SetParent(node []byte, parentNodeNum uint32) {
	binary.LittleEndian.PutUint32(node[PARENT_POINTER_OFFSET:PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE], parentNodeNum)
}

func GetParent(node []byte) uint32 {
	return binary.LittleEndian.Uint32(node[PARENT_POINTER_OFFSET : PARENT_POINTER_OFFSET+PARENT_POINTER_SIZE])
}

func GenericNodeKey(node []byte, idx uint32) (uint32, error) {
	nodeType := GetNodeType(node)
	switch nodeType {
	case NodeLeaf:
		leaf := &LeafNode{data: node}
		return leaf.Key(idx)
	case NodeInternal:
		internal := &InternalNode{data: node}
		return internal.Key(idx)
	default:
		return 0, fmt.Errorf("unknown node type %d", nodeType)
	}
}
