package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bluespada/dsess"
)

type piSessionPayload struct {
	Version       int    `json:"version"`
	ID            string `json:"id"`
	Cwd           string `json:"cwd,omitempty"`
	ParentSession string `json:"parentSession,omitempty"`
}

type piMessagePayload struct {
	EntryID string          `json:"entryId"`
	Message json.RawMessage `json:"message"`
}

type piModelChangePayload struct {
	EntryID  string `json:"entryId"`
	Provider string `json:"provider"`
	ModelID  string `json:"modelId"`
}

type piThinkingLevelChangePayload struct {
	EntryID       string `json:"entryId"`
	ThinkingLevel string `json:"thinkingLevel"`
}

type piUsagePayload struct {
	EntryID     string `json:"entryId"`
	Kind        string `json:"kind"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	TotalTokens int64  `json:"totalTokens"`
}

type piCompactionPayload struct {
	EntryID          string `json:"entryId"`
	Summary          string `json:"summary"`
	FirstKeptEntryID string `json:"firstKeptEntryId"`
	TokensBefore     int64  `json:"tokensBefore"`
}

type piContextEditPayload struct {
	EntryID     string          `json:"entryId"`
	TargetID    string          `json:"targetId"`
	Replacement json.RawMessage `json:"replacement"`
}

type piBranchSummaryPayload struct {
	EntryID string `json:"entryId"`
	FromID  string `json:"fromId"`
	Summary string `json:"summary"`
}

type piCustomPayload struct {
	EntryID    string          `json:"entryId"`
	CustomType string          `json:"customType"`
	Data       json.RawMessage `json:"data"`
}

type piCustomMessagePayload struct {
	EntryID    string          `json:"entryId"`
	CustomType string          `json:"customType"`
	Content    json.RawMessage `json:"content"`
	Display    bool            `json:"display"`
}

type piLabelPayload struct {
	EntryID  string `json:"entryId"`
	TargetID string `json:"targetId"`
	Label    string `json:"label,omitempty"`
}

type piSessionInfoPayload struct {
	EntryID string `json:"entryId"`
	Name    string `json:"name"`
}

type piEntryUsage struct {
	TotalTokens int64 `json:"totalTokens"`
}

type piEntry struct {
	Type             string          `json:"type"`
	ID               string          `json:"id"`
	ParentID         *string         `json:"parentId"`
	Version          int             `json:"version"`
	Cwd              string          `json:"cwd"`
	ParentSession    string          `json:"parentSession"`
	Message          json.RawMessage `json:"message"`
	Provider         string          `json:"provider"`
	ModelID          string          `json:"modelId"`
	Model            string          `json:"model"`
	ThinkingLevel    string          `json:"thinkingLevel"`
	Kind             string          `json:"kind"`
	Usage            *piEntryUsage   `json:"usage"`
	Summary          string          `json:"summary"`
	FirstKeptEntryID string          `json:"firstKeptEntryId"`
	TokensBefore     int64           `json:"tokensBefore"`
	FromID           string          `json:"fromId"`
	TargetID         string          `json:"targetId"`
	Replacement      json.RawMessage `json:"replacement"`
	CustomType       string          `json:"customType"`
	Data             json.RawMessage `json:"data"`
	Content          json.RawMessage `json:"content"`
	Display          bool            `json:"display"`
	Label            *string         `json:"label"`
	Name             string          `json:"name"`
}

type piImportStats struct {
	Imported   int
	Skipped    int
	SessionRef dsess.Ref
}

type piMessageSummary struct {
	Role string
	Text string
}

func main() {
	if err := runPiSessionExample(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runPiSessionExample(args []string) error {
	content, err := loadPiSessionContent(args)
	if err != nil {
		return err
	}
	storeDir, err := os.MkdirTemp("", "dsess-pi-session-*")
	if err != nil {
		return fmt.Errorf("create store directory: %w", err)
	}
	defer os.RemoveAll(storeDir)
	storePath := filepath.Join(storeDir, "pi-session")
	contracts := buildPiSessionContracts()
	db, err := dsess.Open(storePath, &dsess.Options{Contracts: contracts})
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	stats, importErr := importPiSessionEntries(db, content)
	closeErr := db.Close()
	if importErr != nil {
		return importErr
	}
	if closeErr != nil {
		return fmt.Errorf("close store: %w", closeErr)
	}
	fmt.Printf("imported pi entries = %d skipped entries = %d\n", stats.Imported, stats.Skipped)
	reopenedDB, err := dsess.Open(storePath, &dsess.Options{Contracts: contracts})
	if err != nil {
		return fmt.Errorf("reopen store: %w", err)
	}
	defer reopenedDB.Close()
	branchCells, err := reopenedDB.All(dsess.AllOptions{LeafPathOnly: true})
	if err != nil {
		return fmt.Errorf("read current branch: %w", err)
	}
	printPiBranchEntries(branchCells)
	allCells, err := reopenedDB.All(dsess.AllOptions{})
	if err != nil {
		return fmt.Errorf("read all records: %w", err)
	}
	fmt.Printf("all records = %d\n", len(allCells))
	hits, err := reopenedDB.Find(dsess.FindQuery{Text: "expiry"})
	if err != nil {
		return fmt.Errorf("find expiry mentions: %w", err)
	}
	fmt.Printf("find expiry hits = %d\n", len(hits))
	return nil
}

func loadPiSessionContent(args []string) ([]byte, error) {
	if len(args) == 0 {
		return []byte(buildSyntheticPiSessionContent()), nil
	}
	if len(args) > 1 {
		return nil, fmt.Errorf("usage: pi-session [pi-session.jsonl]")
	}
	content, err := os.ReadFile(args[0])
	if err != nil {
		return nil, fmt.Errorf("read pi session file: %w", err)
	}
	return content, nil
}

func buildSyntheticPiSessionContent() string {
	lines := []string{
		`{"type":"session","version":3,"id":"11111111-1111-7111-8111-111111111111","timestamp":"2026-12-11T12:00:00.000Z","cwd":"/work/project"}`,
		`{"type":"message","id":"a1b2c3d4","parentId":null,"timestamp":"2026-12-11T12:00:01.000Z","message":{"role":"user","content":"Sketch the cache design","timestamp":1733234401000}}`,
		`{"type":"message","id":"b2c3d4e5","parentId":"a1b2c3d4","timestamp":"2026-12-11T12:00:02.000Z","message":{"role":"assistant","content":[{"type":"text","text":"A small map with timestamps works."}],"provider":"demo","model":"demo-model","timestamp":1733234402000}}`,
		`{"type":"model_change","id":"c3d4e5f6","parentId":"b2c3d4e5","timestamp":"2026-12-11T12:00:03.000Z","provider":"demo","modelId":"other-model"}`,
		`{"type":"message","id":"d4e5f6g7","parentId":"c3d4e5f6","timestamp":"2026-12-11T12:00:04.000Z","message":{"role":"user","content":"Sketch expiry too","timestamp":1733234404000}}`,
		`{"type":"message","id":"e5f6g7h8","parentId":"d4e5f6g7","timestamp":"2026-12-11T12:00:05.000Z","message":{"role":"assistant","content":[{"type":"text","text":"Expiry checks timestamps on read."}],"provider":"demo","model":"other-model","timestamp":1733234405000}}`,
		`{"type":"message","id":"f6g7h8i9","parentId":"b2c3d4e5","timestamp":"2026-12-11T12:00:06.000Z","message":{"role":"user","content":"Try a queue instead","timestamp":1733234406000}}`,
		`{"type":"message","id":"a2b3c4d5","parentId":"f6g7h8i9","timestamp":"2026-12-11T12:00:07.000Z","message":{"role":"assistant","content":[{"type":"text","text":"A queue can expire in order."}],"provider":"demo","model":"other-model","timestamp":1733234407000}}`,
		`{"type":"compaction","id":"b3c4d5e6","parentId":"a2b3c4d5","timestamp":"2026-12-11T12:00:08.000Z","summary":"Cache sketch and expiry options discussed.","firstKeptEntryId":"f6g7h8i9","tokensBefore":1200}`,
		`{"type":"message","id":"c4d5e6f7","parentId":"b3c4d5e6","timestamp":"2026-12-11T12:00:09.000Z","message":{"role":"user","content":"Continue from the summary","timestamp":1733234409000}}`,
	}
	return strings.Join(lines, "\n") + "\n"
}

func buildPiSessionContracts() []dsess.Contract {
	return []dsess.Contract{
		{Name: "pi.session", Version: 1, Prototype: piSessionPayload{}},
		{Name: "pi.message", Version: 1, Prototype: piMessagePayload{}},
		{Name: "pi.model_change", Version: 1, Prototype: piModelChangePayload{}},
		{Name: "pi.thinking_level_change", Version: 1, Prototype: piThinkingLevelChangePayload{}},
		{Name: "pi.usage", Version: 1, Prototype: piUsagePayload{}},
		{Name: "pi.compaction", Version: 1, Prototype: piCompactionPayload{}},
		{Name: "pi.context_edit", Version: 1, Prototype: piContextEditPayload{}},
		{Name: "pi.branch_summary", Version: 1, Prototype: piBranchSummaryPayload{}},
		{Name: "pi.custom", Version: 1, Prototype: piCustomPayload{}},
		{Name: "pi.custom_message", Version: 1, Prototype: piCustomMessagePayload{}},
		{Name: "pi.label", Version: 1, Prototype: piLabelPayload{}},
		{Name: "pi.session_info", Version: 1, Prototype: piSessionInfoPayload{}},
	}
}

func importPiSessionEntries(db *dsess.DB, content []byte) (piImportStats, error) {
	stats := piImportStats{}
	refsByEntryID := make(map[string]dsess.Ref)
	var currentRef dsess.Ref
	hasSession := false
	for lineIndex, line := range bytes.Split(content, []byte("\n")) {
		trimmedLine := bytes.TrimSpace(line)
		if len(trimmedLine) == 0 {
			continue
		}
		var entry piEntry
		if err := json.Unmarshal(trimmedLine, &entry); err != nil {
			stats.Skipped++
			continue
		}
		entryID := entry.ID
		if entryID == "" {
			entryID = fmt.Sprintf("line-%d", lineIndex+1)
		}
		if entry.Type == "session" {
			if hasSession {
				stats.Skipped++
				continue
			}
			kind, payload, ok := mapPiEntryToKindPayload(entry, entryID)
			if !ok {
				stats.Skipped++
				continue
			}
			ref, err := appendPiEntry(db, kind, payload)
			if err != nil {
				return stats, err
			}
			stats.SessionRef = ref
			hasSession = true
			currentRef = ref
			refsByEntryID[entryID] = ref
			stats.Imported++
			continue
		}
		if !hasSession {
			stats.Skipped++
			continue
		}
		if _, duplicateEntry := refsByEntryID[entryID]; duplicateEntry {
			stats.Skipped++
			continue
		}
		targetParentRef := stats.SessionRef
		parentLabel := "session header"
		if entry.ParentID != nil {
			parentRef, knownParent := refsByEntryID[*entry.ParentID]
			if !knownParent {
				stats.Skipped++
				continue
			}
			targetParentRef = parentRef
			parentLabel = *entry.ParentID
		}
		kind, payload, ok := mapPiEntryToKindPayload(entry, entryID)
		if !ok {
			stats.Skipped++
			continue
		}
		if currentRef != targetParentRef {
			if err := db.Rewind(targetParentRef); err != nil {
				return stats, fmt.Errorf("rewind to pi parent %s: %w", parentLabel, err)
			}
			currentRef = targetParentRef
		}
		ref, err := appendPiEntry(db, kind, payload)
		if err != nil {
			if errors.Is(err, dsess.ErrInvalidInput) {
				stats.Skipped++
				continue
			}
			return stats, err
		}
		refsByEntryID[entryID] = ref
		currentRef = ref
		stats.Imported++
	}
	return stats, nil
}

func appendPiEntry(db *dsess.DB, kind string, payload any) (dsess.Ref, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal %s payload: %w", kind, err)
	}
	ref, err := db.Append(kind, payloadBytes)
	if err != nil {
		return "", fmt.Errorf("append %s entry: %w", kind, err)
	}
	return ref, nil
}

func mapPiEntryToKindPayload(entry piEntry, entryID string) (string, any, bool) {
	switch entry.Type {
	case "session":
		return "pi.session", piSessionPayload{Version: entry.Version, ID: entryID, Cwd: entry.Cwd, ParentSession: entry.ParentSession}, true
	case "message":
		return "pi.message", piMessagePayload{EntryID: entryID, Message: entry.Message}, true
	case "model_change":
		return "pi.model_change", piModelChangePayload{EntryID: entryID, Provider: entry.Provider, ModelID: entry.ModelID}, true
	case "thinking_level_change":
		return "pi.thinking_level_change", piThinkingLevelChangePayload{EntryID: entryID, ThinkingLevel: entry.ThinkingLevel}, true
	case "usage":
		totalTokens := int64(0)
		if entry.Usage != nil {
			totalTokens = entry.Usage.TotalTokens
		}
		return "pi.usage", piUsagePayload{EntryID: entryID, Kind: entry.Kind, Provider: entry.Provider, Model: entry.Model, TotalTokens: totalTokens}, true
	case "compaction":
		return "pi.compaction", piCompactionPayload{EntryID: entryID, Summary: entry.Summary, FirstKeptEntryID: entry.FirstKeptEntryID, TokensBefore: entry.TokensBefore}, true
	case "context_edit":
		return "pi.context_edit", piContextEditPayload{EntryID: entryID, TargetID: entry.TargetID, Replacement: entry.Replacement}, true
	case "branch_summary":
		return "pi.branch_summary", piBranchSummaryPayload{EntryID: entryID, FromID: entry.FromID, Summary: entry.Summary}, true
	case "custom":
		return "pi.custom", piCustomPayload{EntryID: entryID, CustomType: entry.CustomType, Data: entry.Data}, true
	case "custom_message":
		return "pi.custom_message", piCustomMessagePayload{EntryID: entryID, CustomType: entry.CustomType, Content: entry.Content, Display: entry.Display}, true
	case "label":
		label := ""
		if entry.Label != nil {
			label = *entry.Label
		}
		return "pi.label", piLabelPayload{EntryID: entryID, TargetID: entry.TargetID, Label: label}, true
	case "session_info":
		return "pi.session_info", piSessionInfoPayload{EntryID: entryID, Name: entry.Name}, true
	default:
		return "", nil, false
	}
}

func printPiBranchEntries(cells []*dsess.Cell) {
	fmt.Println("current branch:")
	for _, cell := range cells {
		printPiBranchEntry(cell)
	}
}

func printPiBranchEntry(cell *dsess.Cell) {
	switch cell.Kind {
	case "pi.session":
		var payload piSessionPayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("pi.session %s\n", payload.ID)
		}
	case "pi.message":
		var payload piMessagePayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			summary := summarizePiMessage(payload.Message)
			fmt.Printf("message %s: %s\n", summary.Role, summary.Text)
		}
	case "pi.model_change":
		var payload piModelChangePayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("model_change %s/%s\n", payload.Provider, payload.ModelID)
		}
	case "pi.thinking_level_change":
		var payload piThinkingLevelChangePayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("thinking_level_change %s\n", payload.ThinkingLevel)
		}
	case "pi.usage":
		var payload piUsagePayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("usage %s %d tokens\n", payload.Kind, payload.TotalTokens)
		}
	case "pi.compaction":
		var payload piCompactionPayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("compaction: %s\n", payload.Summary)
		}
	case "pi.context_edit":
		var payload piContextEditPayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("context_edit target %s\n", payload.TargetID)
		}
	case "pi.branch_summary":
		var payload piBranchSummaryPayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("branch_summary: %s\n", payload.Summary)
		}
	case "pi.custom":
		var payload piCustomPayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("custom %s\n", payload.CustomType)
		}
	case "pi.custom_message":
		var payload piCustomMessagePayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("custom_message %s\n", payload.CustomType)
		}
	case "pi.label":
		var payload piLabelPayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("label %s\n", payload.Label)
		}
	case "pi.session_info":
		var payload piSessionInfoPayload
		if json.Unmarshal(cell.Payload, &payload) == nil {
			fmt.Printf("session_info %s\n", payload.Name)
		}
	}
}

func summarizePiMessage(messageRaw json.RawMessage) piMessageSummary {
	var parsedMessage struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(messageRaw, &parsedMessage) != nil {
		return piMessageSummary{}
	}
	summary := piMessageSummary{Role: parsedMessage.Role}
	var textContent string
	if json.Unmarshal(parsedMessage.Content, &textContent) == nil {
		summary.Text = textContent
		return summary
	}
	var contentBlocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(parsedMessage.Content, &contentBlocks) == nil {
		textParts := make([]string, 0, len(contentBlocks))
		for _, block := range contentBlocks {
			if block.Type == "text" && block.Text != "" {
				textParts = append(textParts, block.Text)
			}
		}
		summary.Text = strings.Join(textParts, " ")
	}
	return summary
}
