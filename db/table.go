package db

import (
	"fmt"
	"os"
)

type Table struct {
	RootpageNum int
	Pager       *Pager
}

func (t *Table) CreateNewRoot(rightPageNum int) error {
	rootPage, err := t.Pager.GetPage(t.RootpageNum)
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
	copy(leftPage, rootPage)
	SetIsRoot(leftPage, false)

	InitializeInternalNode(rootPage)
	SetIsRoot(rootPage, true)
	SetInternalNodeNumKeys(rootPage, 1)
	SetInternalNodeChild(rootPage, 0, uint32(leftPageNum))
	leftChildMaxKey := GetMaxKey(leftPage)
	SetPerantNodeNum(leftPage, uint32(t.RootpageNum))
	rightPage, err := t.Pager.GetPage(rightPageNum)
	if err != nil {
		return err
	}
	SetPerantNodeNum(rightPage, uint32(t.RootpageNum))
	SetInternalNodeKey(rootPage, 0, leftChildMaxKey)
	SetInternalNodeRightChild(rootPage, uint32(rightPageNum))
	return nil
}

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

func OpenDB(filename string) (*Table, error) {
	file, err := os.OpenFile(filename, os.O_RDWR|os.O_CREATE, 0666)
	if err != nil {
		return nil, err
	}
	fileInfo, err := file.Stat()
	if err != nil {
		return nil, err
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

func (t *Table) Close() error {
	return t.Pager.Close(t)
}
