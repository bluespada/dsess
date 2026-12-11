package dsess_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluespada/dsess"
)

func openDurableStoreForTest(t *testing.T, storeDir string, opts *dsess.Options) *dsess.DB {
	t.Helper()
	db, err := dsess.Open(storeDir, opts)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func findSingleActiveSegmentPathForTest(t *testing.T, storeDir string) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(storeDir, "active"))
	if err != nil {
		t.Fatalf("read active directory: %v", err)
	}
	var activePaths []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".jsonl") {
			activePaths = append(activePaths, filepath.Join(storeDir, "active", entry.Name()))
		}
	}
	if len(activePaths) != 1 {
		t.Fatalf("active segment paths = %v, want exactly 1", activePaths)
	}
	return activePaths[0]
}

func setValueForTest(t *testing.T, db *dsess.DB, key string, value string) dsess.Ref {
	t.Helper()
	ref, err := db.Set(key, json.RawMessage(value))
	if err != nil {
		t.Fatalf("Set %s: %v", key, err)
	}
	return ref
}

func TestIntegrationDurableReopen_FR001_FR026(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableStoreForTest(t, storeDir, nil)
	setValueForTest(t, db, "alpha", `"one"`)
	setValueForTest(t, db, "beta", `"two"`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	reopenedDB := openDurableStoreForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("beta", dsess.GetOptions{})
	if err != nil || !ok || string(value) != `"two"` {
		t.Fatalf("Get beta after reopen = %s, %v, %v", value, ok, err)
	}
}

func TestIntegrationTornTailRecovery_FR027(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableStoreForTest(t, storeDir, nil)
	setValueForTest(t, db, "alpha", `"one"`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	activePath := findSingleActiveSegmentPathForTest(t, storeDir)
	activeFile, err := os.OpenFile(activePath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("open active segment: %v", err)
	}
	defer activeFile.Close()
	if _, err := activeFile.WriteString(`{"id":"torn`); err != nil {
		t.Fatalf("write torn tail: %v", err)
	}
	if err := activeFile.Sync(); err != nil {
		t.Fatalf("sync torn tail: %v", err)
	}
	activeFile.Close()
	reopenedDB := openDurableStoreForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("alpha", dsess.GetOptions{})
	if err != nil || !ok || string(value) != `"one"` {
		t.Fatalf("Get alpha after torn tail = %s, %v, %v", value, ok, err)
	}
}

func TestIntegrationTinySealAndTamper_FR003_FR028(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableStoreForTest(t, storeDir, &dsess.Options{SealCells: 3})
	setValueForTest(t, db, "alpha", `"one"`)
	setValueForTest(t, db, "beta", `"two"`)
	segmentEntries, err := os.ReadDir(filepath.Join(storeDir, "segments"))
	if err != nil {
		t.Fatalf("read segments: %v", err)
	}
	sealedCount := 0
	var sealedPath string
	for _, entry := range segmentEntries {
		if strings.HasSuffix(entry.Name(), ".jsonl") {
			sealedCount++
			sealedPath = filepath.Join(storeDir, "segments", entry.Name())
		}
	}
	if sealedCount != 1 {
		t.Fatalf("sealed segment files = %d, want 1", sealedCount)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	segmentBytes, err := os.ReadFile(sealedPath)
	if err != nil {
		t.Fatalf("read sealed segment: %v", err)
	}
	flipAt := bytes.Index(segmentBytes, []byte(`"one"`))
	if flipAt < 0 {
		t.Fatal("payload marker not found in sealed segment")
	}
	flipAt += 2
	segmentBytes[flipAt] = 'x'
	if err := os.WriteFile(sealedPath, segmentBytes, 0o600); err != nil {
		t.Fatalf("rewrite sealed segment: %v", err)
	}
	if _, err := dsess.Open(storeDir, nil); err == nil {
		t.Fatal("open with tampered sealed segment succeeded, want error")
	}
}

func TestIntegrationBranchIsolation_FR020_FR021(t *testing.T) {
	db, err := dsess.OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	firstRef := setValueForTest(t, db, "k", `"one"`)
	setValueForTest(t, db, "k", `"two"`)
	if err := db.Rewind(firstRef); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	setValueForTest(t, db, "k", `"branch"`)
	value, ok, err := db.Get("k", dsess.GetOptions{})
	if err != nil || !ok || string(value) != `"branch"` {
		t.Fatalf("Get on branch = %s, %v, %v", value, ok, err)
	}
}

func TestIntegrationConsumeExactlyOnce_FR014(t *testing.T) {
	db, err := dsess.OpenMemory(nil)
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer db.Close()
	targetRef := setValueForTest(t, db, "target", `"1"`)
	if _, err := db.Consume(targetRef); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if _, err := db.Consume(targetRef); err == nil {
		t.Fatal("second consume succeeded, want error")
	}
}

func TestHelperKillProcess_FR009(t *testing.T) {
	storeDir := os.Getenv("DSKILL_STORE_DIR")
	if storeDir == "" {
		t.Skip("helper process only")
	}
	db, err := dsess.Open(storeDir, nil)
	if err != nil {
		t.Fatalf("helper open: %v", err)
	}
	if _, err := db.Set("killkey", json.RawMessage(`"survived"`)); err != nil {
		t.Fatalf("helper set: %v", err)
	}
	fmt.Println("READY")
	select {}
}

func TestIntegrationKillAndReopen_FR009(t *testing.T) {
	storeDir := t.TempDir()
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatalf("locate test binary: %v", err)
	}
	command := exec.Command(testBinary, "-test.run", "^TestHelperKillProcess_FR009$", "-test.v")
	command.Env = append(os.Environ(), "DSKILL_STORE_DIR="+storeDir)
	stdoutPipe, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	reader := bufio.NewReader(stdoutPipe)
	readyLine, err := reader.ReadString('\n')
	if err != nil {
		command.Process.Kill()
		t.Fatalf("read helper ready line: %v", err)
	}
	foundReady := false
	for !foundReady {
		if readyLine == "READY\n" {
			foundReady = true
			break
		}
		readyLine, err = reader.ReadString('\n')
		if err != nil {
			command.Process.Kill()
			t.Fatalf("read helper output: %v", err)
		}
	}
	if err := command.Process.Kill(); err != nil {
		t.Fatalf("kill helper: %v", err)
	}
	command.Wait()
	reopenedDB := openDurableStoreForTest(t, storeDir, nil)
	defer reopenedDB.Close()
	value, ok, err := reopenedDB.Get("killkey", dsess.GetOptions{})
	if err != nil || !ok || string(value) != `"survived"` {
		t.Fatalf("Get killkey after helper kill = %s, %v, %v", value, ok, err)
	}
}

func TestIntegrationPersistedLinesParseAsJSON_NFR002(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableStoreForTest(t, storeDir, nil)
	setValueForTest(t, db, "alpha", `"one"`)
	setValueForTest(t, db, "beta", `"two"`)
	if err := db.SealActiveSegment(); err != nil {
		t.Fatalf("SealActiveSegment: %v", err)
	}
	setValueForTest(t, db, "gamma", `"three"`)
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	lineCount := countParseablePersistedLinesForTest(t, storeDir)
	if lineCount != 8 {
		t.Fatalf("persisted JSON line count = %d, want 8", lineCount)
	}
}

func countParseablePersistedLinesForTest(t *testing.T, storeDir string) int {
	t.Helper()
	lineCount := 0
	walkErr := filepath.WalkDir(storeDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Ext(entry.Name()) != ".jsonl" {
			return nil
		}
		fileBytes, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(fileBytes), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var parsedValue any
			if err := json.Unmarshal([]byte(line), &parsedValue); err != nil {
				return fmt.Errorf("persisted line in %s does not parse: %w", path, err)
			}
			lineCount++
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk store: %v", walkErr)
	}
	return lineCount
}

func TestIntegrationSecondWriterRefused_FR029(t *testing.T) {
	storeDir := t.TempDir()
	db := openDurableStoreForTest(t, storeDir, nil)
	defer db.Close()
	if _, err := dsess.Open(storeDir, nil); err == nil {
		t.Fatal("second writable open succeeded, want error")
	}
}
