// Package pager manages page allocation, caching, and persistence to disk.
// Pages are 4KB fixed-size blocks that contain B-tree nodes.
// The pager maintains an in-memory cache of pages and flushes them to disk on close.
package db

import (
	"fmt"
	"io"
	"os"
)

// Pager manages reading and writing pages to/from disk.
// It maintains an in-memory cache of pages and handles lazy loading.
type Pager struct {
	File       *os.File                        // Open database file handle
	FileLength int64                          // Current file size in bytes
	NumPages   int                            // Number of pages currently allocated
	Pages      [MAX_PAGES_PER_TABLE][]byte    // In-memory page cache
}

// GetUnusedPageNum returns the page number for the next unused page.
// This is used when allocating new pages for split operations.
func (p *Pager) GetUnusedPageNum() (int, error) {
	return p.NumPages, nil
}

// GetPage retrieves a page from the cache or loads it from disk.
// If the page is not cached, it allocates 4KB of memory and reads from disk if needed.
// Automatically updates NumPages if accessing beyond previously allocated pages.
// Returns an error if the page number is out of bounds or disk read fails.
func (p *Pager) GetPage(pageNum int) ([]byte, error) {
	if pageNum >= MAX_PAGES_PER_TABLE {
		return nil, fmt.Errorf("page number out of bounds: %d while using pager", pageNum)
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
				return nil, fmt.Errorf("error reading page: %v", err)
			}
		}
		p.Pages[pageNum] = curPage
		if pageNum >= p.NumPages {
			p.NumPages = pageNum + 1
		}
	}
	return p.Pages[pageNum], nil
}

// flushPage writes a page from the cache to disk at its correct offset.
// Returns an error if the page is not cached or if the write fails.
func (p *Pager) flushPage(page_num int) error {
	if p.Pages[page_num] == nil {
		return fmt.Errorf("tried to flush null page")
	}

	_, err := p.File.WriteAt(
		p.Pages[page_num][:PAGE_SIZE],
		int64(page_num*PAGE_SIZE))
	if err != nil {
		return fmt.Errorf("error writing page: %v", err)
	}
	return nil
}

// Close flushes all cached pages to disk and closes the database file.
// Must be called to ensure all modifications are persisted.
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
