package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

type RecordID string

const TIMESTAMP_FORMAT = "2006-01-02 15:04:05 MST"
const RECORD_FILENAME_FORMAT = "mem-%s.json"

var RECORD_FILENAME_MATCHER = regexp.MustCompile(`^mem-[0-9A-Za-z_-]+\.json$`)

type MemoryRecord struct {
	ID         RecordID `json:"id"`
	CreatedAt  string   `json:"created_at"`
	LastUpdate string   `json:"last_update"`
	Text       string   `json:"text"`
}

func (m *MemoryRecord) Clone() *MemoryRecord {
	return &MemoryRecord{
		ID:         m.ID,
		CreatedAt:  m.CreatedAt,
		LastUpdate: m.LastUpdate,
		Text:       m.Text,
	}
}

type MemoryStorage struct {
	mu          sync.RWMutex
	memories    map[RecordID]*MemoryRecord
	dataPath    string
	maxMemories int
}

func StorageInit(dataPath string, maxMemories int) (*MemoryStorage, error) {
	if err := os.MkdirAll(dataPath, 0755); err != nil {
		return nil, err
	}

	storage := &MemoryStorage{
		memories:    make(map[RecordID]*MemoryRecord),
		dataPath:    dataPath,
		maxMemories: maxMemories,
	}

	if loaded, err := storage.loadAll(); err != nil {
		return nil, err
	} else {
		log.Printf("Loaded %d memory entries", loaded)
	}

	return storage, nil
}

func loadMemoryRecord(path string) (*MemoryRecord, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	res := &MemoryRecord{}
	if err = json.NewDecoder(file).Decode(res); err != nil {
		return nil, err
	}

	return res, nil
}

func saveMemoryRecord(rec *MemoryRecord, dataPath string) error {
	data, err := json.MarshalIndent(rec, "", "    ")
	if err != nil {
		return err
	}

	path := fmt.Sprintf(RECORD_FILENAME_FORMAT, rec.ID)
	path = filepath.Join(dataPath, path)
	return os.WriteFile(path, data, 0644)
}

func (storage *MemoryStorage) loadAll() (loaded uint, err error) {
	loaded = 0

	err = filepath.WalkDir(storage.dataPath, func(path string, info fs.DirEntry, err error) error {
		if err == nil {
			if !info.IsDir() && RECORD_FILENAME_MATCHER.MatchString(info.Name()) {
				if rec, err := loadMemoryRecord(path); err == nil {
					storage.memories[rec.ID] = rec
					loaded++
				}
			}
		}
		return nil
	})

	return loaded, err
}

func (storage *MemoryStorage) Count() int {
	storage.mu.RLock()
	defer storage.mu.RUnlock()

	return len(storage.memories)
}

const ADD_RECORD_ATTEMPTS int = 100 // is this reasonable?

func (storage *MemoryStorage) AddRecord(text string) (*MemoryRecord, error) {
	storage.mu.Lock()
	defer storage.mu.Unlock()

	// generate record ID
	now := getTimestamp()
	now_str := now.Format(TIMESTAMP_FORMAT)
	rng := TimestampToGenerator(now.UnixMilli())
	id_found, id := false, RecordID(rng.ToString())

	for range ADD_RECORD_ATTEMPTS {
		if _, exists := storage.memories[id]; exists {
			id = RecordID(rng.Next().ToString())
		} else {
			id_found = true
			break
		}
	}
	if !id_found {
		return nil, fmt.Errorf("Unable to assign record ID, please try again later")
	}

	// create the complete record
	record := &MemoryRecord{
		ID:         id,
		CreatedAt:  now_str,
		LastUpdate: now_str,
		Text:       text,
	}

	// store to disk
	if err := saveMemoryRecord(record, storage.dataPath); err != nil {
		return nil, err
	}

	// register it only after we were able to store it
	storage.memories[record.ID] = record

	return record, nil
}

type RecordFilter = func(*MemoryRecord) bool

func (storage *MemoryStorage) GetAllRecords(filter RecordFilter) []*MemoryRecord {
	storage.mu.RLock()
	defer storage.mu.RUnlock()

	list := make([]*MemoryRecord, 0, len(storage.memories))
	for _, rec := range storage.memories {
		if filter == nil || filter(rec) {
			list = append(list, rec)
		}
	}
	return list
}

func (storage *MemoryStorage) DeleteRecord(id RecordID) error {
	storage.mu.Lock()
	defer storage.mu.Unlock()

	if _, ok := storage.memories[id]; !ok {
		return fmt.Errorf("memory record '%s' does not exist", id)
	}

	path := fmt.Sprintf(RECORD_FILENAME_FORMAT, id)
	path = filepath.Join(storage.dataPath, path)
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("failed to remove file entry for ID '%s': %w", id, err)
	}

	// updating collection only after successful file removal
	delete(storage.memories, id)

	return nil
}

func (storage *MemoryStorage) UpdateRecord(id RecordID, text string) error {
	storage.mu.Lock()
	defer storage.mu.Unlock()

	record, ok := storage.memories[id]
	if !ok {
		return fmt.Errorf("memory record '%s' does not exist", id)
	}

	// backup
	oldText, oldUpdate := record.Text, record.LastUpdate

	// update internal
	record.Text = text
	record.LastUpdate = getTimestamp().Format(TIMESTAMP_FORMAT)

	// update file
	if err := saveMemoryRecord(record, storage.dataPath); err != nil {
		// restore
		record.Text = oldText
		record.LastUpdate = oldUpdate

		return fmt.Errorf("failed to save after update: %w", err)
	}

	return nil
}
