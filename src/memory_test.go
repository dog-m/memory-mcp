package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// --- RngState / TimestampToGenerator tests ---

func TestTimestampToGenerator_Deterministic(t *testing.T) {
	ts := int64(1700000000000)
	id1 := TimestampToGenerator(ts).ToString()
	id2 := TimestampToGenerator(ts).ToString()
	if id1 != id2 {
		t.Errorf("same timestamp produced different IDs: %q vs %q", id1, id2)
	}
}

func TestRngState_NextAdvances(t *testing.T) {
	rng := TimestampToGenerator(1609459200000)
	first := rng.ToString()
	second := rng.Next().ToString()
	if first == second {
		t.Errorf("Next() did not advance the generator: both produced %q", first)
	}
}

func TestRngState_DistinctSequence(t *testing.T) {
	rng := TimestampToGenerator(1609459200000)
	seen := make(map[string]bool)
	for range 1000 {
		id := rng.Next().ToString()
		if seen[id] {
			t.Fatalf("ID %q repeated within 1000 LCG steps", id)
		}
		seen[id] = true
	}
}

func TestRngState_IDLength(t *testing.T) {
	for i := range int64(100) {
		id := TimestampToGenerator(i * 1000000).ToString()
		if len(id) != 11 {
			t.Errorf("expected ID length 11, got %d (%q)", len(id), id)
		}
	}
}

func TestRngState_NoPadding(t *testing.T) {
	for i := range int64(100) {
		id := TimestampToGenerator(i * 1000000).ToString()
		for _, ch := range id {
			if ch == '=' {
				t.Errorf("ID %q contains padding character '='", id)
			}
		}
	}
}

func TestRngState_Base64UrlChars(t *testing.T) {
	id := TimestampToGenerator(1700000000000).ToString()
	for _, ch := range id {
		ok := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_'
		if !ok {
			t.Errorf("ID %q contains invalid base64url character: %q", id, ch)
		}
	}
}

func TestTimestampToGenerator_DifferentTimestamps(t *testing.T) {
	id1 := TimestampToGenerator(1000).ToString()
	id2 := TimestampToGenerator(2000).ToString()
	if id1 == id2 {
		t.Error("different timestamps should produce different IDs")
	}
}

// --- AddRecord ID collision-avoidance tests ---

func TestAddRecord_SameMillisecondDistinctIDs(t *testing.T) {
	dir := t.TempDir()
	storage, err := StorageInit(dir, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fixed := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	orig := getTimestamp
	getTimestamp = func() time.Time { return fixed }
	defer func() { getTimestamp = orig }()

	rec1, err := storage.AddRecord("first memory")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rec2, err := storage.AddRecord("second memory")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if rec1.ID == rec2.ID {
		t.Errorf("same-millisecond records got identical IDs: %q", rec1.ID)
	}
	if storage.Count() != 2 {
		t.Errorf("expected 2 records, got %d", storage.Count())
	}
	for _, rec := range []*MemoryRecord{rec1, rec2} {
		path := filepath.Join(dir, "mem-"+string(rec.ID)+".json")
		if _, err := os.ReadFile(path); err != nil {
			t.Errorf("expected file for record %q on disk: %v", rec.ID, err)
		}
	}
}

func TestAddRecord_BurstUniqueIDs(t *testing.T) {
	dir := t.TempDir()
	storage, err := StorageInit(dir, 5000)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	const n = 500
	seen := make(map[RecordID]bool)
	for i := range n {
		rec, err := storage.AddRecord("entry")
		if err != nil {
			t.Fatalf("unexpected error at iteration %d: %v", i, err)
		}
		if seen[rec.ID] {
			t.Fatalf("duplicate ID %q at iteration %d", rec.ID, i)
		}
		seen[rec.ID] = true
	}
	if storage.Count() != n {
		t.Errorf("expected %d records, got %d", n, storage.Count())
	}
}

func TestAddRecord_AttemptExhaustionFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	storage, err := StorageInit(dir, ADD_RECORD_ATTEMPTS+10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fixed := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	orig := getTimestamp
	getTimestamp = func() time.Time { return fixed }
	defer func() { getTimestamp = orig }()

	// fill the entire same-millisecond ID sequence
	for range ADD_RECORD_ATTEMPTS {
		if _, err := storage.AddRecord("entry"); err != nil {
			t.Fatalf("unexpected error while filling: %v", err)
		}
	}

	// the next one must return an error, not silently overwrite
	if _, err := storage.AddRecord("overflow"); err == nil {
		t.Error("expected an error when the ID sequence is exhausted, got nil")
	}
	if storage.Count() != ADD_RECORD_ATTEMPTS {
		t.Errorf("expected %d records, got %d", ADD_RECORD_ATTEMPTS, storage.Count())
	}
}

// --- StorageInit tests (hot/cold paths) ---

func TestStorageInit_CreatesDirectory(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "new-data")

	_, err := StorageInit(dataDir, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		t.Error("data directory was not created")
	}
}

func TestStorageInit_LoadsExistingRecords(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	os.MkdirAll(dataDir, 0755)

	// Pre-create a record file
	rec := &MemoryRecord{
		ID:         "test-existing",
		CreatedAt:  "2025-01-01 00:00:00 UTC",
		LastUpdate: "2025-01-01 00:00:00 UTC",
		Text:       "I like go programming",
	}
	saveMemoryRecord(rec, dataDir)

	storage, err := StorageInit(dataDir, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(storage.memories) != 1 {
		t.Fatalf("expected 1 record, got %d", len(storage.memories))
	}
	if _, ok := storage.memories["test-existing"]; !ok {
		t.Error("expected to load existing record")
	}
}

func TestStorageInit_EmptyDirectory(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	os.MkdirAll(dataDir, 0755)

	storage, err := StorageInit(dataDir, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(storage.memories) != 0 {
		t.Errorf("expected 0 records in empty dir, got %d", len(storage.memories))
	}
}

func TestStorageInit_SkipsNonMatchingFiles(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	os.MkdirAll(dataDir, 0755)

	// Create a file that doesn't match the pattern
	os.WriteFile(filepath.Join(dataDir, "random.txt"), []byte("noise"), 0644)
	// Note: "mem-abc.json.bak" matches because the regex uses . (any char) instead of \.
	// This is a known issue documented in CURIOUS-FINDINGS.md

	storage, err := StorageInit(dataDir, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// random.txt should be skipped, mem-abc.json.bak matches due to regex bug
	if len(storage.memories) != 0 {
		t.Errorf("expected 0 records (non-matching files skipped), got %d", len(storage.memories))
	}
}

// --- AddRecord tests (hot/cold, positive/negative) ---
// Note: Records are added with delays to avoid timestamp-based ID collision

func TestAddRecord_CreatesRecord(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	rec, err := storage.AddRecord("Hello world")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if rec.ID == "" {
		t.Error("record ID should not be empty")
	}
	if rec.Text != "Hello world" {
		t.Errorf("expected text 'Hello world', got %q", rec.Text)
	}
	if rec.CreatedAt == "" {
		t.Error("CreatedAt should not be empty")
	}
	if rec.LastUpdate == "" {
		t.Error("LastUpdate should not be empty")
	}
}

func TestAddRecord_SavesToFile(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	dataDir := storage.dataPath
	rec, err := storage.AddRecord("persist me")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedPath := filepath.Join(dataDir, "mem-"+string(rec.ID)+".json")
	if _, err := os.Stat(expectedPath); os.IsNotExist(err) {
		t.Errorf("file should exist at %s", expectedPath)
	}
}

func TestAddRecord_StoresInMemory(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	_, err := storage.AddRecord("in memory")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	storage.mu.RLock()
	count := len(storage.memories)
	storage.mu.RUnlock()

	if count != 1 {
		t.Errorf("expected 1 record in memory, got %d", count)
	}
}

func TestAddRecord_MultipleRecordsWithDelay(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	for i := range 10 {
		storage.AddRecord("record " + string(rune('0'+i)))
		time.Sleep(2 * time.Millisecond) // Avoid ID collision
	}

	storage.mu.RLock()
	count := len(storage.memories)
	storage.mu.RUnlock()

	if count != 10 {
		t.Errorf("expected 10 records, got %d", count)
	}
}

// --- GetAllRecords tests (hot/cold paths) ---

func TestGetAllRecords_ReturnsAll(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	storage.AddRecord("one")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("two")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("three")

	records := storage.GetAllRecords(nil)
	if len(records) != 3 {
		t.Errorf("expected 3 records, got %d", len(records))
	}
}

func TestGetAllRecords_Filters(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	storage.AddRecord("I like coffee")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("I prefer tea")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("Coffee is life")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("Random unrelated thing")

	records := storage.GetAllRecords(func(rec *MemoryRecord) bool {
		return rec.Text == "I like coffee"
	})
	if len(records) != 1 {
		t.Fatalf("expected 1 filtered record, got %d", len(records))
	}
	if records[0].Text != "I like coffee" {
		t.Errorf("unexpected record: %s", records[0].Text)
	}
}

func TestGetAllRecords_EmptyStorage(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	records := storage.GetAllRecords(nil)
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestGetAllRecords_NilFilterReturnsAll(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	storage.AddRecord("a")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("b")

	records := storage.GetAllRecords(nil)
	if len(records) != 2 {
		t.Errorf("expected 2 records with nil filter, got %d", len(records))
	}
}

// --- DeleteRecord tests (positive/negative) ---

func TestDeleteRecord_Success(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	rec, _ := storage.AddRecord("delete me")
	err := storage.DeleteRecord(rec.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	storage.mu.RLock()
	_, exists := storage.memories[rec.ID]
	storage.mu.RUnlock()

	if exists {
		t.Error("record should be deleted from memory")
	}
}

func TestDeleteRecord_RemovesFile(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	rec, _ := storage.AddRecord("delete file")
	dataDir := storage.dataPath

	err := storage.DeleteRecord(rec.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedPath := filepath.Join(dataDir, "mem-"+string(rec.ID)+".json")
	if _, err := os.Stat(expectedPath); !os.IsNotExist(err) {
		t.Error("file should be removed from disk")
	}
}

func TestDeleteRecord_NonExistent(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	err := storage.DeleteRecord("non-existent-id")
	if err == nil {
		t.Fatal("expected error for non-existent record")
	}
}

// --- UpdateRecord tests (hot/cold, positive/negative) ---

func TestUpdateRecord_Success(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	const contentOld = "old content"
	const contentNew = "new content"

	rec, _ := storage.AddRecord(contentOld)
	updatePrev := rec.LastUpdate

	// Wait to ensure different timestamp for LastUpdate (field format has per-second level of precision)
	time.Sleep(1 * time.Second)
	err := storage.UpdateRecord(rec.ID, contentNew)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	storage.mu.RLock()
	updated := storage.memories[rec.ID]
	storage.mu.RUnlock()

	if updated.Text != contentNew {
		t.Errorf("expected '%q', got %q", contentNew, updated.Text)
	}
	if updated.LastUpdate == updatePrev {
		t.Error("LastUpdate should change after update")
	}
}

func TestUpdateRecord_PersistsToFile(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	rec, _ := storage.AddRecord("initial")
	err := storage.UpdateRecord(rec.ID, "updated on disk")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Re-read from disk
	dataDir := storage.dataPath
	filePath := filepath.Join(dataDir, "mem-"+string(rec.ID)+".json")
	loaded, err := loadMemoryRecord(filePath)
	if err != nil {
		t.Fatalf("failed to load from disk: %v", err)
	}

	if loaded.Text != "updated on disk" {
		t.Errorf("expected 'updated on disk' on disk, got %q", loaded.Text)
	}
}

func TestUpdateRecord_NonExistent(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	err := storage.UpdateRecord("non-existent", "new text")
	if err == nil {
		t.Fatal("expected error for non-existent record")
	}
}

// --- Record Clone ---

func TestClone_IndependentCopy(t *testing.T) {
	orig := &MemoryRecord{
		ID:         "test",
		CreatedAt:  "2025-01-01 00:00:00 UTC",
		LastUpdate: "2025-01-01 00:00:00 UTC",
		Text:       "original",
	}

	cloned := orig.Clone()
	cloned.Text = "modified"

	if orig.Text == cloned.Text {
		t.Error("clone should be independent of original")
	}
}

// --- RECORD_FILENAME_MATCHER regex tests ---

func TestRecordFilenameMatcher_MatchesValid(t *testing.T) {
	validPaths := []string{
		"mem-abc123.json",
		"mem-ABC.json",
		"mem-a_b-c_1.json",
		"mem-x.json",
	}
	for _, path := range validPaths {
		if !RECORD_FILENAME_MATCHER.MatchString(path) {
			t.Errorf("expected %q to match", path)
		}
	}
}

func TestRecordFilenameMatcher_RejectsInvalid(t *testing.T) {
	// These should NOT match (but note: the regex has a bug where . matches any char)
	invalidPaths := []string{
		"mem-.json", // no ID between mem- and .json
	}
	for _, path := range invalidPaths {
		if RECORD_FILENAME_MATCHER.MatchString(path) {
			t.Errorf("expected %q to NOT match", path)
		}
	}
}

// --- Cross-module: persistence roundtrip ---

func TestAddGetAll_RoundTrip(t *testing.T) {
	storage, teardown := setupTestStorage(t, 100)
	defer teardown()

	// Add records with delays to avoid ID collision
	for i := range 5 {
		storage.AddRecord("memory number " + string(rune('1'+i)))
		time.Sleep(2 * time.Millisecond)
	}

	// Get all back
	all := storage.GetAllRecords(nil)
	if len(all) != 5 {
		t.Fatalf("expected 5 records, got %d", len(all))
	}
}

func TestDeleteReload_PersistsDeletion(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")

	// Create storage and add record
	s1, err := StorageInit(dataDir, 50)
	if err != nil {
		t.Fatalf("init failed: %v", err)
	}
	rec, _ := s1.AddRecord("persist")
	s1.mu.Lock()
	id := rec.ID
	s1.mu.Unlock()

	// Delete it
	s1.DeleteRecord(id)

	// Re-open storage
	s2, err := StorageInit(dataDir, 50)
	if err != nil {
		t.Fatalf("re-init failed: %v", err)
	}

	// Record should not be present
	s2.mu.RLock()
	_, exists := s2.memories[id]
	s2.mu.RUnlock()

	if exists {
		t.Error("deleted record should not reappear after reload")
	}
}

func TestUpdateReload_PersistsUpdate(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")

	s1, _ := StorageInit(dataDir, 50)
	rec, _ := s1.AddRecord("original text")
	s1.mu.Lock()
	id := rec.ID
	s1.mu.Unlock()

	s1.UpdateRecord(id, "modified text")

	// Re-open
	s2, _ := StorageInit(dataDir, 50)

	s2.mu.RLock()
	loaded := s2.memories[id]
	s2.mu.RUnlock()

	if loaded.Text != "modified text" {
		t.Errorf("expected 'modified text' after reload, got %q", loaded.Text)
	}
}

// --- Subdirectory handling in loadAll ---

func TestLoadAll_ScansSubdirectories(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	subDir := filepath.Join(dataDir, "nested")
	os.MkdirAll(subDir, 0755)

	rec := &MemoryRecord{
		ID:         "nested-rec",
		CreatedAt:  "2025-01-01 00:00:00 UTC",
		LastUpdate: "2025-01-01 00:00:00 UTC",
		Text:       "nested content",
	}
	saveMemoryRecord(rec, subDir)

	storage, err := StorageInit(dataDir, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(storage.memories) != 1 {
		t.Errorf("expected 1 record from subdirectory, got %d", len(storage.memories))
	}
}

// --- helper ---

func setupTestStorage(t *testing.T, maxMemories int) (*MemoryStorage, func()) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "test-data")
	storage, err := StorageInit(dataDir, maxMemories)
	if err != nil {
		t.Fatalf("failed to init storage: %v", err)
	}
	teardown := func() {
		os.RemoveAll(tmp)
	}
	return storage, teardown
}
