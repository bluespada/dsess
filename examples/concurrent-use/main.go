package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/bluespada/dsess"
)

type concurrentStore struct {
	mu sync.RWMutex
	db *dsess.DB
}

func main() {
	if err := runConcurrentUseExample(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runConcurrentUseExample() error {
	storeDir, err := os.MkdirTemp("", "dsess-concurrent-*")
	if err != nil {
		return fmt.Errorf("create store directory: %w", err)
	}
	defer os.RemoveAll(storeDir)
	store, err := openConcurrentStore(filepath.Join(storeDir, "sessions"))
	if err != nil {
		return err
	}
	defer store.closeStore()
	if _, err := store.setValue("counter", json.RawMessage(`0`)); err != nil {
		return err
	}
	if err := runConcurrentWorkers(store); err != nil {
		return err
	}
	counterValue, counterOK, err := store.getValue("counter")
	if err != nil {
		return fmt.Errorf("get final counter: %w", err)
	}
	if !counterOK {
		return fmt.Errorf("counter missing after workers finished")
	}
	fmt.Printf("counter after 8 workers x 25 increments = %s\n", string(counterValue))
	workerHits, err := store.findByPrefix("worker:")
	if err != nil {
		return fmt.Errorf("find worker records: %w", err)
	}
	fmt.Printf("worker records = %d\n", len(workerHits))
	scratchRef, err := store.setValue("scratch", json.RawMessage(`"old draft"`))
	if err != nil {
		return err
	}
	if _, err := store.consumeRecord(scratchRef); err != nil {
		return fmt.Errorf("consume scratch record: %w", err)
	}
	scratchValue, scratchOK, err := store.getValue("scratch")
	if err != nil {
		return fmt.Errorf("get consumed scratch value: %w", err)
	}
	fmt.Printf("consumed scratch present by default = %v value = %s\n", scratchOK, string(scratchValue))
	return nil
}

func openConcurrentStore(path string) (*concurrentStore, error) {
	db, err := dsess.Open(path, nil)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	return &concurrentStore{db: db}, nil
}

func runConcurrentWorkers(store *concurrentStore) error {
	const workerCount = 8
	const incrementsPerWorker = 25
	errorChannel := make(chan error, workerCount)
	var waitGroup sync.WaitGroup
	for workerIndex := 0; workerIndex < workerCount; workerIndex++ {
		waitGroup.Add(1)
		go func(workerID int) {
			defer waitGroup.Done()
			if err := runWorkerTasks(store, workerID, incrementsPerWorker); err != nil {
				errorChannel <- err
			}
		}(workerIndex)
	}
	for readerIndex := 0; readerIndex < 4; readerIndex++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			if err := runReaderTasks(store, incrementsPerWorker); err != nil {
				errorChannel <- err
			}
		}()
	}
	waitGroup.Wait()
	close(errorChannel)
	for workerErr := range errorChannel {
		if workerErr != nil {
			return workerErr
		}
	}
	return nil
}

func runWorkerTasks(store *concurrentStore, workerID int, incrementsPerWorker int) error {
	for incrementIndex := 0; incrementIndex < incrementsPerWorker; incrementIndex++ {
		if err := store.incrementCounter(); err != nil {
			return fmt.Errorf("worker %d increment counter: %w", workerID, err)
		}
		key := fmt.Sprintf("worker:%d:%d", workerID, incrementIndex)
		value := json.RawMessage(fmt.Sprintf("%d", incrementIndex))
		if _, err := store.setValue(key, value); err != nil {
			return fmt.Errorf("worker %d set %s: %w", workerID, key, err)
		}
	}
	return nil
}

func runReaderTasks(store *concurrentStore, readsPerReader int) error {
	for readIndex := 0; readIndex < readsPerReader; readIndex++ {
		if _, _, err := store.getValue("counter"); err != nil {
			return fmt.Errorf("reader get counter: %w", err)
		}
		if _, err := store.findByText("worker"); err != nil {
			return fmt.Errorf("reader find worker records: %w", err)
		}
	}
	return nil
}

func (store *concurrentStore) setValue(key string, value json.RawMessage) (dsess.Ref, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	ref, err := store.db.Set(key, value)
	if err != nil {
		return "", fmt.Errorf("set %s: %w", key, err)
	}
	return ref, nil
}

func (store *concurrentStore) getValue(key string) (json.RawMessage, bool, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	value, ok, err := store.db.Get(key, dsess.GetOptions{})
	if err != nil {
		return nil, false, fmt.Errorf("get %s: %w", key, err)
	}
	return value, ok, nil
}

func (store *concurrentStore) findByPrefix(prefix string) ([]dsess.Hit, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	hits, err := store.db.Find(dsess.FindQuery{Prefix: prefix})
	if err != nil {
		return nil, fmt.Errorf("find prefix %q: %w", prefix, err)
	}
	return hits, nil
}

func (store *concurrentStore) findByText(text string) ([]dsess.Hit, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	hits, err := store.db.Find(dsess.FindQuery{Text: text})
	if err != nil {
		return nil, fmt.Errorf("find text %q: %w", text, err)
	}
	return hits, nil
}

func (store *concurrentStore) incrementCounter() error {
	store.mu.Lock()
	defer store.mu.Unlock()
	rawCounter, counterOK, err := store.db.Get("counter", dsess.GetOptions{})
	if err != nil {
		return fmt.Errorf("read counter: %w", err)
	}
	currentCounter := 0
	if counterOK {
		if err := json.Unmarshal(rawCounter, &currentCounter); err != nil {
			return fmt.Errorf("parse counter: %w", err)
		}
	}
	nextPayload, err := json.Marshal(currentCounter + 1)
	if err != nil {
		return fmt.Errorf("marshal counter: %w", err)
	}
	if _, err := store.db.Set("counter", nextPayload); err != nil {
		return fmt.Errorf("write counter: %w", err)
	}
	return nil
}

func (store *concurrentStore) consumeRecord(ref dsess.Ref) (dsess.Ref, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	consumeRef, err := store.db.Consume(ref)
	if err != nil {
		return "", fmt.Errorf("consume record: %w", err)
	}
	return consumeRef, nil
}

func (store *concurrentStore) closeStore() error {
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.db.Close(); err != nil {
		return fmt.Errorf("close store: %w", err)
	}
	return nil
}
