package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	ID_SIZE             = 4
	USERNAME_SIZE       = 32
	EMAIL_SIZE          = 255
	ID_OFFSET           = 0
	USERNAME_OFFSET     = ID_OFFSET + ID_SIZE
	EMAIL_OFFSET        = USERNAME_OFFSET + USERNAME_SIZE
	ROW_SIZE            = ID_SIZE + USERNAME_SIZE + EMAIL_SIZE
	PAGE_SIZE           = 4096
	ROWS_PER_PAGE       = PAGE_SIZE / ROW_SIZE
	MAX_PAGES_PER_TABLE = 100
)

type Row struct {
	id       int
	username [USERNAME_SIZE]byte
	email    [EMAIL_SIZE]byte
}

type Pager struct {
	file       *os.File
	fileLength int64
	pages      [MAX_PAGES_PER_TABLE][]byte
}

type Table struct {
	num_rows int
	pager    *Pager
}

type Statement struct {
	Type          string
	row_to_insert Row
}

func getPage(p *Pager, page_num int) ([]byte, error) {
	if page_num >= MAX_PAGES_PER_TABLE {
		return nil, fmt.Errorf("Page number out of bounds: %d", page_num)
	}
	if p.pages[page_num] == nil {
		curPage := make([]byte, PAGE_SIZE)
		if p.fileLength/PAGE_SIZE > int64(page_num) {
			_, err := p.file.ReadAt(curPage, int64(page_num*PAGE_SIZE))
			if err != nil {
				return nil, fmt.Errorf("Error reading page: %v", err)
			}
		}
		p.pages[page_num] = curPage
	}
	return p.pages[page_num], nil
}

func (p *Pager) flushPage(page_num int, t *Table) error {
	if p.pages[page_num] == nil {
		return fmt.Errorf("Tried to flush null page")
	}
	var bytesToWrite int
	if t.num_rows/ROWS_PER_PAGE == page_num {
		if t.num_rows%ROWS_PER_PAGE == 0 {
			bytesToWrite = PAGE_SIZE
		} else {
			bytesToWrite = (t.num_rows % ROWS_PER_PAGE) * ROW_SIZE
		}
	} else {
		bytesToWrite = PAGE_SIZE
	}
	_, err := p.file.WriteAt(
		p.pages[page_num][:bytesToWrite],
		int64(page_num*PAGE_SIZE))
	if err != nil {
		return fmt.Errorf("Error writing page: %v", err)
	}
	return nil
}

func (p *Pager) close(t *Table) error {
	for i := 0; i < MAX_PAGES_PER_TABLE; i++ {
		if p.pages[i] != nil {
			err := p.flushPage(i, t)
			if err != nil {
				return err
			}
		}
	}
	return p.file.Close()
}

func serializeRow(source *Row, destination []byte) {
	// ID (uint32 → bytes)
	binary.LittleEndian.PutUint32(
		destination[ID_OFFSET:ID_OFFSET+ID_SIZE],
		uint32(source.id),
	)

	// Username
	copy(
		destination[USERNAME_OFFSET:USERNAME_OFFSET+USERNAME_SIZE],
		source.username[:],
	)

	// Email
	copy(
		destination[EMAIL_OFFSET:EMAIL_OFFSET+EMAIL_SIZE],
		source.email[:],
	)
}

func deserializeRow(source []byte, destination *Row) {
	// ID (bytes → uint32)
	destination.id = int(binary.LittleEndian.Uint32(
		source[ID_OFFSET : ID_OFFSET+ID_SIZE],
	))

	// Username
	copy(
		destination.username[:],
		source[USERNAME_OFFSET:USERNAME_OFFSET+USERNAME_SIZE],
	)

	// Email
	copy(
		destination.email[:],
		source[EMAIL_OFFSET:EMAIL_OFFSET+EMAIL_SIZE],
	)
}

func getRowSlot(table *Table, row_num int) ([]byte, error) {
	page_num := row_num / ROWS_PER_PAGE
	if page_num >= MAX_PAGES_PER_TABLE {
		return nil, fmt.Errorf("Page number out of bounds: %d", page_num)
	}
	page, err := getPage(table.pager, page_num)
	if err != nil {
		return nil, err
	}
	row_offset := row_num % ROWS_PER_PAGE
	byte_offset := row_offset * ROW_SIZE
	return page[byte_offset : byte_offset+ROW_SIZE], nil
}

func executeMetaCommand(command string, table *Table) {
	switch strings.TrimSpace(command) {
	case ".exit":
		fmt.Println("Exiting...")
		table.pager.close(table)
		os.Exit(0)
	default:
		fmt.Println("Unrecognized command:", command)
	}
}

func prepareStatement(input string, statement *Statement) error {
	if len(input) == 0 {
		return errors.New("no input.\n")
	}
	input = strings.TrimSpace(input)
	if len(input) >= 6 && strings.ToUpper(input[:6]) == "INSERT" {
		statement.Type = "INSERT"
		var username, email string
		// Remove "INSERT " prefix before parsing
		rest := strings.TrimSpace(input[6:])
		n, err := fmt.Sscanf(rest, "%d %s %s", &statement.row_to_insert.id, &username, &email)
		if err != nil {
			return fmt.Errorf("Error parsing statement: %v", err)
		}
		if n != 3 {
			return fmt.Errorf("Expected 3 arguments for INSERT, got %d", n)
		}
		if len(username) > USERNAME_SIZE {
			return fmt.Errorf("Username too long")
		}
		if len(email) > EMAIL_SIZE {
			return fmt.Errorf("Email too long")
		}
		if statement.row_to_insert.id < 0 {
			return fmt.Errorf("ID must be positive")
		}
		// Optionally, check for extra arguments
		if len(strings.Fields(rest)) > 3 {
			return fmt.Errorf("Too many arguments for INSERT")
		}
		copy(statement.row_to_insert.username[:], username)
		copy(statement.row_to_insert.email[:], email)
		return nil
	} else if len(input) >= 6 && strings.ToUpper(input[:6]) == "SELECT" {
		statement.Type = "SELECT"
		return nil
	} else {
		return fmt.Errorf("Unrecognized statement: %s", input)
	}
}

func excuteInsertCommand(statement *Statement, table *Table) error {
	row := statement.row_to_insert
	slot, err := getRowSlot(table, table.num_rows)
	if err != nil {
		return err
	}
	serializeRow(&row, slot)
	table.num_rows++
	return nil
}

func executeSelectCommand(statement *Statement, table *Table) {
	for i := 0; i < table.num_rows; i++ {
		slot, err := getRowSlot(table, i)
		if err != nil {
			fmt.Println("Error retrieving row:", err)
			continue
		}
		var row Row
		deserializeRow(slot, &row)
		fmt.Printf("(%d, %s, %s)\n", row.id, string(row.username[:]), string(row.email[:]))
	}
}

func executeStatement(statement *Statement, table *Table) {
	switch statement.Type {
	case "INSERT":
		err := excuteInsertCommand(statement, table)
		if err != nil {
			fmt.Println("Error executing statement:", err)
		} else {
			fmt.Println("Executed.")
		}
	case "SELECT":
		executeSelectCommand(statement, table)
	default:
		fmt.Println("Unrecognized statement type:", statement.Type)
	}
}

func openDB(filename string) *Table {
	file, err := os.OpenFile(filename, os.O_RDWR|os.O_CREATE, 0666)
	if err != nil {
		fmt.Println("Error opening file:", err)
		os.Exit(1)
	}
	fileInfo, err := file.Stat()
	if err != nil {
		fmt.Println("Error getting file info:", err)
		os.Exit(1)
	}
	pager := &Pager{
		file:       file,
		fileLength: fileInfo.Size(),
	}
	return &Table{
		num_rows: int(pager.fileLength) / ROW_SIZE,
		pager:    pager,
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Println("Usage: go run main.go tableName.db")
		return
	}
	table := openDB(os.Args[1])
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("db > ")

		input, err := reader.ReadString('\n')
		if err != nil {
			fmt.Println("Error reading input:", err)
			continue
		}
		if len(input) == 0 {
			continue
		}
		if input[0] == '.' {
			executeMetaCommand(input, table)
			continue
		}
		statement := &Statement{}
		err = prepareStatement(input, statement)
		if err != nil {
			fmt.Println("Error preparing statement:", err)
			continue
		}

		executeStatement(statement, table)
	}

}
