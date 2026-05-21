// Package db implements a B-tree database engine with page-based storage.
// It provides interfaces for inserting rows, querying data, and persisting to disk.
// Nodes are stored as fixed-size binary structures within 4096-byte pages.
package db

import "math"

// Basic storage sizes (in bytes)
const (
	PAGE_SIZE           = 4096                                 // Size of each page on disk
	ID_SIZE             = 4                                    // Size of ID field in a row
	USERNAME_SIZE       = 32                                   // Max size of username field
	EMAIL_SIZE          = 255                                  // Max size of email field
	ROW_SIZE            = ID_SIZE + USERNAME_SIZE + EMAIL_SIZE // Total bytes per row
	MAX_PAGES_PER_TABLE = 1000                                 // Maximum pages that can be stored in memory
)

// Node types for B-tree nodes (stored in the first byte of a node)
const (
	NodeInternal = iota // Internal node: contains keys and child page numbers
	NodeLeaf            // Leaf node: contains keys and full row values
)

// Common node header layout (first 9 bytes of every node)
// Layout: [NodeType:1 byte][IsRoot:1 byte][ParentPointer:4 bytes][...]
const (
	NODE_TYPE_SIZE          = uint32(1)                                           // 1 byte for node type (internal/leaf)
	NODE_TYPE_OFFSET        = uint32(0)                                           // Starts at byte 0
	IS_ROOT_SIZE            = uint32(1)                                           // 1 byte for root flag
	IS_ROOT_OFFSET          = NODE_TYPE_SIZE                                      // Starts at byte 1
	PARENT_POINTER_SIZE     = uint32(4)                                           // 4 bytes for parent page number
	PARENT_POINTER_OFFSET   = IS_ROOT_OFFSET + IS_ROOT_SIZE                       // Starts at byte 2
	COMMON_NODE_HEADER_SIZE = NODE_TYPE_SIZE + IS_ROOT_SIZE + PARENT_POINTER_SIZE // Total: 6 bytes
)

// Leaf node layout (data storage nodes)
// Layout: [CommonHeader:6 bytes][NumCells:4 bytes][NextLeaf:4 bytes][...cells...]
const (
	LEAF_NODE_NUM_CELLS_SIZE   = uint32(4)                                                                     // 4 bytes: number of key-value pairs in this leaf
	LEAF_NODE_NUM_CELLS_OFFSET = COMMON_NODE_HEADER_SIZE                                                       // Starts at byte 6
	LEAF_NODE_NEXT_LEAF_SIZE   = uint32(4)                                                                     // 4 bytes: page number of next leaf (for range scans)
	LEAF_NODE_NEXT_LEAF_OFFSET = LEAF_NODE_NUM_CELLS_OFFSET + LEAF_NODE_NUM_CELLS_SIZE                         // Starts at byte 10
	LEAF_NODE_HEADER_SIZE      = COMMON_NODE_HEADER_SIZE + LEAF_NODE_NUM_CELLS_SIZE + LEAF_NODE_NEXT_LEAF_SIZE // Total: 14 bytes
)

// Leaf node cell (key-value pair) layout
// Each cell contains: [Key:4 bytes][Value:291 bytes (ROW_SIZE)]
const (
	LEAF_NODE_KEY_SIZE        = uint32(4)                                       // 4 bytes: the search key (usually ID)
	LEAF_NODE_KEY_OFFSET      = uint32(0)                                       // Within a cell, starts at offset 0
	LEAF_NODE_VALUE_SIZE      = ROW_SIZE                                        // 291 bytes: full row data
	LEAF_NODE_VALUE_OFFSET    = LEAF_NODE_KEY_SIZE                              // Within a cell, starts at byte 4
	LEAF_NODE_CELL_SIZE       = LEAF_NODE_KEY_SIZE + LEAF_NODE_VALUE_SIZE       // 295 bytes per cell
	LEAF_NODE_SPACE_FOR_CELLS = PAGE_SIZE - LEAF_NODE_HEADER_SIZE               // Remaining space for cells
	LEAF_NODE_MAX_CELLS       = LEAF_NODE_SPACE_FOR_CELLS / LEAF_NODE_CELL_SIZE // ~13 cells per leaf
)

// Internal node layout (routing nodes)
// Layout: [CommonHeader:6 bytes][NumKeys:4 bytes][RightChild:4 bytes][...cells...]
// Internal nodes route keys to child pages. They have N keys and N+1 children.
// The rightmost child is stored separately to save space.
const (
	INTERNAL_NODE_NUM_KEYS_SIZE      = uint32(4)                                                                              // 4 bytes: number of keys
	INTERNAL_NODE_NUM_KEYS_OFFSET    = COMMON_NODE_HEADER_SIZE                                                                // Starts at byte 6
	INTERNAL_NODE_RIGHT_CHILD_SIZE   = uint32(4)                                                                              // 4 bytes: page number of rightmost child
	INTERNAL_NODE_RIGHT_CHILD_OFFSET = INTERNAL_NODE_NUM_KEYS_OFFSET + INTERNAL_NODE_NUM_KEYS_SIZE                            // Starts at byte 10
	INTERNAL_NODE_HEADER_SIZE        = COMMON_NODE_HEADER_SIZE + INTERNAL_NODE_NUM_KEYS_SIZE + INTERNAL_NODE_RIGHT_CHILD_SIZE // Total: 14 bytes
)

// Internal node cell (key with left child) layout
// Each cell contains: [LeftChild:4 bytes][Key:4 bytes]
// Right child is stored separately in the header
const (
	INTERNAL_NODE_CHILD_SIZE = uint32(4)                                                                 // 4 bytes: left child page number within a cell
	INTERNAL_NODE_KEY_SIZE   = uint32(4)                                                                 // 4 bytes: the routing key
	INTERNAL_NODE_CELL_SIZE  = INTERNAL_NODE_CHILD_SIZE + INTERNAL_NODE_KEY_SIZE                         // 8 bytes per cell
	INTERNAL_NODE_MAX_CELLS  = (uint32(PAGE_SIZE) - INTERNAL_NODE_HEADER_SIZE) / INTERNAL_NODE_CELL_SIZE // ~510 cells per internal node
	INVALID_PAGE_NUM         = math.MaxUint32                                                            // Sentinel value for invalid page numbers
)
