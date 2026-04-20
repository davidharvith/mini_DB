package main

import (
	"bufio"
	"fmt"
	"mini_DB/db"
	"os"
	"strings"
)

func executeMetaCommand(command string, table *db.Table) bool {
	switch strings.TrimSpace(command) {
	case ".exit":
		fmt.Println("Exiting...")
		if err := table.Close(); err != nil {
			fmt.Println("Error closing database:", err)
		}
		return true
	case ".btree":
		if err := db.PrintBTree(table); err != nil {
			fmt.Println("Error printing btree:", err)
		}
		return false
	default:
		fmt.Println("Unrecognized command:", command)
		return false
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Println("Usage: go run main.go tableName.db")
		return
	}

	table, err := db.OpenDB(os.Args[1])
	if err != nil {
		fmt.Println("Error opening file:", err)
		return
	}

	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("db > ")

		input, err := reader.ReadString('\n')
		if err != nil {
			fmt.Println("Error reading input:", err)
			continue
		}
		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		if strings.HasPrefix(input, ".") {
			if shouldExit := executeMetaCommand(input, table); shouldExit {
				return
			}
			continue
		}

		statement := &db.Statement{}
		if err := db.PrepareStatement(input, statement); err != nil {
			fmt.Println("Error preparing statement:", err)
			continue
		}

		err = db.ExecuteStatement(statement, table)
		if err != nil {
			fmt.Println("Error executing statement:", err)
			continue
		}

		fmt.Println("Executed.")
	}
}
