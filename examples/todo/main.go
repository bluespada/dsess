package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/bluespada/dsess"
)

type todoNotePayload struct {
	Text string `json:"text"`
}

func main() {
	if err := runExampleProgram(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runExampleProgram() error {
	storeDir, err := os.MkdirTemp("", "dsess-todo-*")
	if err != nil {
		return fmt.Errorf("create store directory: %w", err)
	}
	defer os.RemoveAll(storeDir)
	db, err := dsess.Open(filepath.Join(storeDir, "todo"), &dsess.Options{Contracts: []dsess.Contract{
		{Name: "todo.note", Version: 1, Prototype: todoNotePayload{}},
	}})
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer db.Close()
	firstRef, err := db.Set("todo:1", json.RawMessage(`{"title":"ship dsess","done":false}`))
	if err != nil {
		return fmt.Errorf("set todo:1: %w", err)
	}
	if _, err := db.Set("todo:2", json.RawMessage(`{"title":"write the readme","done":false}`)); err != nil {
		return fmt.Errorf("set todo:2: %w", err)
	}
	if _, err := db.Append("todo.note", json.RawMessage(`{"text":"ship before friday"}`)); err != nil {
		return fmt.Errorf("append note: %w", err)
	}
	value, ok, err := db.Get("todo:1", dsess.GetOptions{})
	if err != nil {
		return fmt.Errorf("get todo:1: %w", err)
	}
	if !ok {
		return fmt.Errorf("todo:1 missing")
	}
	fmt.Printf("todo:1 = %s\n", value)
	hits, err := db.Find(dsess.FindQuery{Text: "ship"})
	if err != nil {
		return fmt.Errorf("find ship: %w", err)
	}
	fmt.Printf("find ship hits = %d\n", len(hits))
	if err := db.Rewind(firstRef); err != nil {
		return fmt.Errorf("rewind: %w", err)
	}
	if _, err := db.Set("todo:1", json.RawMessage(`{"title":"ship dsess branch","done":true}`)); err != nil {
		return fmt.Errorf("set branch todo:1: %w", err)
	}
	branchValue, ok, err := db.Get("todo:1", dsess.GetOptions{})
	if err != nil {
		return fmt.Errorf("get branch todo:1: %w", err)
	}
	if !ok {
		return fmt.Errorf("branch todo:1 missing")
	}
	fmt.Printf("branch todo:1 = %s\n", branchValue)
	return nil
}
