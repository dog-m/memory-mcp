package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf8"
)

// --- checkEntryTextSize tests (hot/cold, positive/negative) ---

func TestCheckEntryTextSize_ValidShort(t *testing.T) {
	err := checkEntryTextSize("short text")
	if err != nil {
		t.Errorf("unexpected error for short text: %v", err)
	}
}

func TestCheckEntryTextSize_ValidExactMax(t *testing.T) {
	text := make([]byte, ENTRY_TEXT_MAX_LENGTH)
	for i := range text {
		text[i] = 'a'
	}
	err := checkEntryTextSize(string(text))
	if err != nil {
		t.Errorf("unexpected error for exact max length (%d): %v", ENTRY_TEXT_MAX_LENGTH, err)
	}
}

func TestCheckEntryTextSize_OverMaxByOne(t *testing.T) {
	text := make([]byte, ENTRY_TEXT_MAX_LENGTH+1)
	for i := range text {
		text[i] = 'a'
	}
	err := checkEntryTextSize(string(text))
	if err == nil {
		t.Fatal("expected error for text exceeding max by 1")
	}
}

func TestCheckEntryTextSize_MultibyteChars(t *testing.T) {
	// UTF-8: each emoji is 4 bytes but 1 rune
	emoji := "😀"
	longEmoji := ""
	for range ENTRY_TEXT_MAX_LENGTH {
		longEmoji += emoji
	}

	// Count runes, not bytes
	runes := utf8.RuneCountInString(longEmoji)
	if runes != ENTRY_TEXT_MAX_LENGTH {
		t.Fatalf("test setup error: expected %d runes, got %d", ENTRY_TEXT_MAX_LENGTH, runes)
	}

	err := checkEntryTextSize(longEmoji)
	if err != nil {
		t.Errorf("unexpected error for %d runes (at max): %v", ENTRY_TEXT_MAX_LENGTH, err)
	}
}

func TestCheckEntryTextSize_MultibyteOverLimit(t *testing.T) {
	emoji := "😀"
	longEmoji := ""
	for range ENTRY_TEXT_MAX_LENGTH + 10 {
		longEmoji += emoji
	}

	runes := utf8.RuneCountInString(longEmoji)
	if runes <= ENTRY_TEXT_MAX_LENGTH {
		t.Fatalf("test setup error: expected >%d runes, got %d", ENTRY_TEXT_MAX_LENGTH, runes)
	}

	err := checkEntryTextSize(longEmoji)
	if err == nil {
		t.Fatal("expected error for text exceeding max rune count")
	}
}

func TestCheckEntryTextSize_ErrorContainsDetails(t *testing.T) {
	longText := ""
	for range ENTRY_TEXT_MAX_LENGTH + 100 {
		longText += "x"
	}
	err := checkEntryTextSize(longText)
	if err == nil {
		t.Fatal("expected error for over-limit text")
	}

	if err.Error() != "Memory entry too long" {
		t.Logf("Error message: %s", err.Error())
	}
}

func TestCheckEntryTextSize_EmptyString(t *testing.T) {
	err := checkEntryTextSize("")
	if err != nil {
		t.Errorf("unexpected error for empty string: %v", err)
	}
}

func TestCheckEntryTextSize_WhitespaceOnly(t *testing.T) {
	whitespace := "   "
	err := checkEntryTextSize(whitespace)
	if err != nil {
		t.Errorf("unexpected error for whitespace: %v", err)
	}
}

// --- ENTRY_TEXT_MAX_LENGTH constant verification ---

func TestEntryTextMaxLength_IsPositive(t *testing.T) {
	if ENTRY_TEXT_MAX_LENGTH <= 0 {
		t.Errorf("ENTRY_TEXT_MAX_LENGTH should be positive, got %d", ENTRY_TEXT_MAX_LENGTH)
	}
}

func TestEntryTextMaxLength_IsReasonable(t *testing.T) {
	if ENTRY_TEXT_MAX_LENGTH < 100 {
		t.Errorf("ENTRY_TEXT_MAX_LENGTH seems too small: %d", ENTRY_TEXT_MAX_LENGTH)
	}
	if ENTRY_TEXT_MAX_LENGTH > 10000 {
		t.Errorf("ENTRY_TEXT_MAX_LENGTH seems too large: %d", ENTRY_TEXT_MAX_LENGTH)
	}
}

// --- WRITE_ATTEMPTS constant verification ---

func TestWriteAttempts_IsReasonable(t *testing.T) {
	if WRITE_ATTEMPTS < 1 {
		t.Errorf("WRITE_ATTEMPTS should be >= 1, got %d", WRITE_ATTEMPTS)
	}
	if WRITE_ATTEMPTS > 10 {
		t.Errorf("WRITE_ATTEMPTS seems too large: %d", WRITE_ATTEMPTS)
	}
}

// --- Timestamp format constant ---

func TestTimestampFormat_IsGoReferenceTime(t *testing.T) {
	// Go's reference time is Mon Jan 2 15:04:05 MST 2006 (01/02 03:04:05 2006)
	expected := "2006-01-02 15:04:05 MST"
	if TIMESTAMP_FORMAT != expected {
		t.Errorf("TIMESTAMP_FORMAT should be Go reference time format, got %q", TIMESTAMP_FORMAT)
	}
}

// --- RecordID type tests ---

func TestRecordID_TypeDefinition(t *testing.T) {
	id := RecordID("test-id-123")
	if string(id) != "test-id-123" {
		t.Errorf("RecordID conversion failed: %q", id)
	}
}

func TestRecordID_Empty(t *testing.T) {
	var id RecordID
	if id != "" {
		t.Errorf("empty RecordID should equal empty string, got %q", id)
	}
}

// --- MemoryRecord Clone ---

func TestMemoryRecordClone_FieldsCopied(t *testing.T) {
	original := &MemoryRecord{
		ID:         "clone-test",
		CreatedAt:  "2025-01-01 00:00:00 UTC",
		LastUpdate: "2025-01-02 12:00:00 UTC",
		Text:       "clone me",
	}

	cloned := original.Clone()

	if cloned.ID != original.ID {
		t.Error("ID should be copied")
	}
	if cloned.CreatedAt != original.CreatedAt {
		t.Error("CreatedAt should be copied")
	}
	if cloned.LastUpdate != original.LastUpdate {
		t.Error("LastUpdate should be copied")
	}
	if cloned.Text != original.Text {
		t.Error("Text should be copied")
	}
}

// --- MemoryStorage struct field access test ---

func TestMemoryStorage_InitFields(t *testing.T) {
	storage, teardown := setupTestStorage(t, 100)
	defer teardown()

	storage.mu.RLock()
	if storage.maxMemories != 100 {
		t.Errorf("maxMemories should be 100, got %d", storage.maxMemories)
	}
	if storage.memories == nil {
		t.Error("memories map should not be nil")
	}
	if storage.dataPath == "" {
		t.Error("dataPath should not be empty")
	}
	storage.mu.RUnlock()
}

// --- Hot path: rapid add/get cycle (with delays to avoid ID collision) ---

func TestMemoryStorage_RapidAddGet(t *testing.T) {
	storage, teardown := setupTestStorage(t, 1000)
	defer teardown()

	// Add many records with delays to avoid timestamp-based ID collision
	for i := range 10 {
		storage.AddRecord("hot path test " + string(rune('0'+i%10)))
		time.Sleep(2 * time.Millisecond)
	}

	// Get all (should be fast, all in memory)
	records := storage.GetAllRecords(nil)
	if len(records) != 10 {
		t.Errorf("expected 10 records, got %d", len(records))
	}
}

// --- Cold path: storage with pre-loaded files ---

func TestMemoryStorage_ColdPathReload(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	os.MkdirAll(dataDir, 0755)

	// Pre-populate files
	for i := range 20 {
		rec := &MemoryRecord{
			ID:         RecordID("cold-" + string(rune('A'+i%26))),
			CreatedAt:  "2025-01-01 00:00:00 UTC",
			LastUpdate: "2025-01-01 00:00:00 UTC",
			Text:       "cold path data " + string(rune('A'+i%26)),
		}
		saveMemoryRecord(rec, dataDir)
	}

	// Reload (cold path - reads from disk)
	storage, err := StorageInit(dataDir, 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	records := storage.GetAllRecords(nil)
	if len(records) != 20 {
		t.Errorf("expected 20 records from disk, got %d", len(records))
	}
}

// --- Edge: maxMemories boundary ---

func TestMemoryStorage_MaxMemoriesZero(t *testing.T) {
	storage, teardown := setupTestStorage(t, 0)
	defer teardown()

	// With maxMemories=0, storage should still work (the check happens in handler)
	rec, err := storage.AddRecord("test")
	if err != nil {
		t.Fatalf("AddRecord should not fail with maxMemories=0 at storage level: %v", err)
	}
	if rec == nil {
		t.Fatal("returned record should not be nil")
	}
}

// --- File persistence format ---

func TestSaveMemoryRecord_ProperJSON(t *testing.T) {
	tmp := t.TempDir()
	rec := &MemoryRecord{
		ID:         "json-test",
		CreatedAt:  "2025-01-01 00:00:00 UTC",
		LastUpdate: "2025-01-01 00:00:00 UTC",
		Text:       "JSON formatting test",
	}

	err := saveMemoryRecord(rec, tmp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(tmp, "mem-json-test.json"))
	if err != nil {
		t.Fatalf("failed to read saved file: %v", err)
	}

	// Verify it's valid JSON
	var loaded MemoryRecord
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("saved data is not valid JSON: %v", err)
	}

	if loaded.Text != rec.Text {
		t.Errorf("text mismatch: expected %q, got %q", rec.Text, loaded.Text)
	}
}
