package db

import (
	"fmt"
	"io"
	"os"
)

type Pager struct {
	File       *os.File
	FileLength int64
	NumPages   int
	Pages      [MAX_PAGES_PER_TABLE][]byte
}

func (p *Pager) GetUnusedPageNum() (int, error) {
	return p.NumPages, nil
}

func (p *Pager) GetPage(pageNum int) ([]byte, error) {
	if pageNum >= MAX_PAGES_PER_TABLE {
		return nil, fmt.Errorf("Page number out of bounds: %d", pageNum)
	}
	if p.Pages[pageNum] == nil {
		curPage := make([]byte, PAGE_SIZE)
		numPages := (p.FileLength + PAGE_SIZE - 1) / PAGE_SIZE
		if int64(pageNum) < numPages {
			fileOffset := int64(pageNum * PAGE_SIZE)
			bytesToRead := PAGE_SIZE
			remaining := int(p.FileLength - fileOffset)
			if remaining < bytesToRead {
				bytesToRead = remaining
			}

			_, err := p.File.ReadAt(curPage[:bytesToRead], fileOffset)
			if err != nil && err != io.EOF {
				return nil, fmt.Errorf("Error reading page: %v", err)
			}
		}
		p.Pages[pageNum] = curPage
		if pageNum >= p.NumPages {
			p.NumPages = pageNum + 1
		}
	}
	return p.Pages[pageNum], nil
}

func (p *Pager) flushPage(page_num int) error {
	if p.Pages[page_num] == nil {
		return fmt.Errorf("Tried to flush null page")
	}

	_, err := p.File.WriteAt(
		p.Pages[page_num][:PAGE_SIZE],
		int64(page_num*PAGE_SIZE))
	if err != nil {
		return fmt.Errorf("Error writing page: %v", err)
	}
	return nil
}

func (p *Pager) Close(t *Table) error {
	for i := 1; i < t.Pager.NumPages; i++ {
		if p.Pages[i] != nil {
			err := p.flushPage(i)
			if err != nil {
				return err
			}
		}
	}
	return p.File.Close()
}
