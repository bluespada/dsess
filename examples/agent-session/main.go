package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/bluespada/dsess"
)

type sessionTaskPayload struct {
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
}

type sessionTurnPayload struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type sessionResultPayload struct {
	ID     string `json:"id"`
	Answer string `json:"answer"`
}

func main() {
	if err := runAgentSessionExample(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runAgentSessionExample() error {
	storeDir, err := os.MkdirTemp("", "dsess-agent-session-*")
	if err != nil {
		return fmt.Errorf("create store directory: %w", err)
	}
	defer os.RemoveAll(storeDir)
	storePath := filepath.Join(storeDir, "sessions")
	contracts := []dsess.Contract{
		{Name: "session.task", Version: 1, Prototype: sessionTaskPayload{}},
		{Name: "session.turn", Version: 1, Prototype: sessionTurnPayload{}},
		{Name: "session.result", Version: 1, Prototype: sessionResultPayload{}},
	}
	db, err := dsess.Open(storePath, &dsess.Options{Contracts: contracts})
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer db.Close()
	taskPayload, err := json.Marshal(sessionTaskPayload{ID: "task-1", Prompt: "draft a release note"})
	if err != nil {
		return fmt.Errorf("marshal task payload: %w", err)
	}
	taskRef, err := db.Append("session.task", taskPayload)
	if err != nil {
		return fmt.Errorf("append task: %w", err)
	}
	userTurnPayload, err := json.Marshal(sessionTurnPayload{Role: "user", Text: "draft a release note"})
	if err != nil {
		return fmt.Errorf("marshal user turn: %w", err)
	}
	userTurnRef, err := db.Append("session.turn", userTurnPayload)
	if err != nil {
		return fmt.Errorf("append user turn: %w", err)
	}
	resultPayload, err := json.Marshal(sessionResultPayload{ID: "task-1", Answer: "Release note drafted"})
	if err != nil {
		return fmt.Errorf("marshal result payload: %w", err)
	}
	if _, err := db.AppendBatch([]dsess.CellInput{{
		Kind:     "session.result",
		Payload:  resultPayload,
		Consumes: []dsess.Ref{taskRef},
	}}); err != nil {
		return fmt.Errorf("append task result: %w", err)
	}
	if _, err := db.Set("session:last-answer", json.RawMessage(`"Release note drafted"`)); err != nil {
		return fmt.Errorf("set last answer: %w", err)
	}
	answer, answerOK, err := db.Get("session:last-answer", dsess.GetOptions{})
	if err != nil {
		return fmt.Errorf("get last answer: %w", err)
	}
	if !answerOK {
		return fmt.Errorf("last answer missing")
	}
	fmt.Printf("last answer = %s\n", string(answer))
	hits, err := db.Find(dsess.FindQuery{Text: "release"})
	if err != nil {
		return fmt.Errorf("find release turns: %w", err)
	}
	fmt.Printf("release hits = %d\n", len(hits))
	scratchRef, err := db.Set("session:scratch", json.RawMessage(`"old draft"`))
	if err != nil {
		return fmt.Errorf("set scratch value: %w", err)
	}
	if _, err := db.Consume(scratchRef); err != nil {
		return fmt.Errorf("consume scratch value: %w", err)
	}
	scratchValue, scratchOK, err := db.Get("session:scratch", dsess.GetOptions{})
	if err != nil {
		return fmt.Errorf("get consumed scratch value: %w", err)
	}
	includedScratch, includedOK, err := db.Get("session:scratch", dsess.GetOptions{IncludeConsumed: true})
	if err != nil {
		return fmt.Errorf("get included scratch value: %w", err)
	}
	fmt.Printf("consumed scratch default present = %v value = %s included present = %v included value = %s\n", scratchOK, string(scratchValue), includedOK, string(includedScratch))
	levelFilesBefore, err := countLevelFiles(storePath)
	if err != nil {
		return fmt.Errorf("count level files before fork: %w", err)
	}
	if err := db.ForkLeaf(nil); err != nil {
		return fmt.Errorf("fork current leaf: %w", err)
	}
	levelFilesAfter, err := countLevelFiles(storePath)
	if err != nil {
		return fmt.Errorf("count level files after fork: %w", err)
	}
	fmt.Printf("fork leaf level files before = %d after = %d created = %v\n", levelFilesBefore, levelFilesAfter, levelFilesAfter > levelFilesBefore)
	if err := db.Close(); err != nil {
		return fmt.Errorf("close store: %w", err)
	}
	reopenedDB, err := dsess.Open(storePath, &dsess.Options{Contracts: contracts})
	if err != nil {
		return fmt.Errorf("reopen store: %w", err)
	}
	defer reopenedDB.Close()
	reopenedAnswer, reopenedOK, err := reopenedDB.Get("session:last-answer", dsess.GetOptions{})
	if err != nil {
		return fmt.Errorf("get reopened last answer: %w", err)
	}
	if !reopenedOK {
		return fmt.Errorf("last answer missing after reopen")
	}
	fmt.Printf("after reopen, last answer = %s\n", string(reopenedAnswer))
	if err := reopenedDB.Rewind(userTurnRef); err != nil {
		return fmt.Errorf("rewind to user turn: %w", err)
	}
	alternatePayload, err := json.Marshal(sessionTurnPayload{Role: "assistant", Text: "Alternative release note"})
	if err != nil {
		return fmt.Errorf("marshal alternate turn: %w", err)
	}
	if _, err := reopenedDB.Append("session.turn", alternatePayload); err != nil {
		return fmt.Errorf("append alternate turn: %w", err)
	}
	alternateHits, err := reopenedDB.Find(dsess.FindQuery{Text: "alternative"})
	if err != nil {
		return fmt.Errorf("find alternate turn: %w", err)
	}
	fmt.Printf("alternate branch hits = %d\n", len(alternateHits))
	return nil
}

func countLevelFiles(storePath string) (int, error) {
	levelFileCount := 0
	for _, directoryName := range []string{"segments", "active"} {
		entries, err := os.ReadDir(filepath.Join(storePath, directoryName))
		if err != nil {
			return 0, fmt.Errorf("read level directory %s: %w", directoryName, err)
		}
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) == ".jsonl" {
				levelFileCount++
			}
		}
	}
	return levelFileCount, nil
}
