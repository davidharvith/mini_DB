package db

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func BytesToString(b []byte) string {
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	return string(b[:n])
}

// PrintBTree prints the tree rooted at table.RootpageNum to stdout.
func PrintBTree(table *Table) error {
	return PrintBTreeTo(os.Stdout, table)
}

// PrintBTreeTo prints the tree rooted at table.RootpageNum to the provided writer.
func PrintBTreeTo(w io.Writer, table *Table) error {
	if table == nil {
		return fmt.Errorf("table is nil")
	}
	if table.Pager == nil {
		return fmt.Errorf("table pager is nil")
	}

	visited := make(map[int]bool)
	return printNodeRecursive(w, table, table.RootpageNum, 0, visited)
}

func indent(level int) string {
	return strings.Repeat("  ", level)
}

func printNodeRecursive(w io.Writer, table *Table, pageNum int, depth int, visited map[int]bool) error {
	prefix := indent(depth)

	if visited[pageNum] {
		fmt.Fprintf(w, "%s- <cycle detected>\n", prefix)
		return nil
	}
	visited[pageNum] = true

	nodeData, err := table.Pager.GetPage(pageNum)
	if err != nil {
		return err
	}

	switch GetNodeType(nodeData) {
	case NodeLeaf:
		node, err := NewNode(nodeData).AsLeaf()
		if err != nil {
			return err
		}
		numCells := node.NumCells()
		fmt.Fprintf(w, "%s- leaf (size %d)\n", prefix, numCells)

		for i := uint32(0); i < numCells; i++ {
			key, err := node.Key(i)
			if err != nil {
				return err
			}
			fmt.Fprintf(w, "%s- %d\n", indent(depth+1), key)
		}
	case NodeInternal:
		node, err := NewNode(nodeData).AsInternal()
		if err != nil {
			return err
		}
		numKeys := node.NumKeys()
		fmt.Fprintf(w, "%s- internal (size %d)\n", prefix, numKeys)
		for i := uint32(0); i < numKeys; i++ {
			childPage, err := node.Child(i)
			if err != nil {
				return err
			}
			if err := printNodeRecursive(w, table, int(childPage), depth+2, visited); err != nil {
				return err
			}
			key, err := node.Key(i)
			if err != nil {
				return err
			}
			fmt.Fprintf(w, "%s- key %d\n", indent(depth+1), key)
		}
		// Also print the right child
		rightChild := node.RightChild()
		if err := printNodeRecursive(w, table, int(rightChild), depth+2, visited); err != nil {
			return err
		}

	default:
		fmt.Fprintf(w, "%s- unknown node type %d\n", prefix, GetNodeType(nodeData))
	}

	delete(visited, pageNum)
	return nil
}

func BinarySearch(left, right uint32, node []byte, target uint32, getter func([]byte, uint32) (uint32, error)) (uint32, error) {
	for left < right {
		mid := (right + left) / 2
		value, err := getter(node, uint32(mid))
		if err != nil {
			return 0, err
		}
		if value == target {
			return mid, nil
		} else if value < target {
			left = mid + 1
		} else {
			right = mid
		}
	}
	return left, nil
}
