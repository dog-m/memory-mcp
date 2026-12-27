package main

import (
	"strings"
	"testing"
	"time"
)

// --- buildTextMatcher tests (hot/cold paths, positive/negative) ---

func TestBuildTextMatcher_SimpleMatch(t *testing.T) {
	pattern := "hello"
	matcher, err := buildTextMatcher(&pattern)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !matcher("hello world") {
		t.Error("expected 'hello world' to match 'hello'")
	}
	if !matcher("say hello") {
		t.Error("expected 'say hello' to match 'hello'")
	}
	if matcher("goodbye") {
		t.Error("expected 'goodbye' to NOT match 'hello'")
	}
}

func TestBuildTextMatcher_WildcardMatch(t *testing.T) {
	pattern := "hello *"
	matcher, err := buildTextMatcher(&pattern)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !matcher("hello world") {
		t.Error("expected 'hello world' to match 'hello *'")
	}
	if !matcher("hello there friend") {
		t.Error("expected 'hello there friend' to match 'hello *'")
	}
}

func TestBuildTextMatcher_WildcardNoMatch(t *testing.T) {
	pattern := "hello *"
	matcher, err := buildTextMatcher(&pattern)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if matcher("say hello") {
		t.Error("expected 'say hello' to NOT match 'hello *'")
	}
}

func TestBuildTextMatcher_Alternation(t *testing.T) {
	pattern := "{coffee,tea} break"
	matcher, err := buildTextMatcher(&pattern)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !matcher("coffee break") {
		t.Error("expected 'coffee break' to match")
	}
	if !matcher("tea break") {
		t.Error("expected 'tea break' to match")
	}
	if matcher("water break") {
		t.Error("expected 'water break' to NOT match")
	}
}

func TestBuildTextMatcher_EmptyString(t *testing.T) {
	pattern := ""
	matcher, err := buildTextMatcher(&pattern)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Empty pattern should match everything (matches empty regex)
	if !matcher("") {
		t.Error("empty pattern should match empty string")
	}
	if !matcher("anything") {
		t.Error("empty pattern should match any string")
	}
}

func TestBuildTextMatcher_CaseInsensitive(t *testing.T) {
	pattern := "Hello"
	matcher, err := buildTextMatcher(&pattern)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !matcher("123 hello 456") {
		t.Error("expected '123 hello 456' to match")
	}
}

func TestBuildTextMatcher_InvalidPattern_ReturnsError(t *testing.T) {
	// Missing closing bracket is a common invalid pattern
	pattern := "hello ["
	_, err := buildTextMatcher(&pattern)
	if err == nil {
		t.Fatal("expected error for invalid pattern")
	}
}

func TestBuildTextMatcher_MissingBracket(t *testing.T) {
	pattern := "{hello"
	_, err := buildTextMatcher(&pattern)
	if err == nil {
		t.Fatal("expected error for missing bracket")
	}
}

// --- GetSearchMatchers tests (hot/cold paths) ---

func TestGetSearchMatchers_NoFilters(t *testing.T) {
	filters, err := GetSearchMatchers(nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should match everything, deny nothing
	if !filters.allowFilter("anything") {
		t.Error("allowFilter should match everything when nil")
	}
	if filters.denyFilter("anything") {
		t.Error("denyFilter should not match anything when nil")
	}
}

func TestGetSearchMatchers_EmptyStrings(t *testing.T) {
	empty := ""
	filters, err := GetSearchMatchers(&empty, &empty)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !filters.allowFilter("anything") {
		t.Error("allowFilter should match everything for empty string")
	}
	if filters.denyFilter("anything") {
		t.Error("denyFilter should not match anything for empty string")
	}
}

func TestGetSearchMatchers_IncludeOnly(t *testing.T) {
	pattern := "coffee"
	filters, err := GetSearchMatchers(&pattern, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !filters.allowFilter("I love coffee") {
		t.Error("allowFilter should match coffee")
	}
	// "coffee" is a substring match, so "coffee shop" also matches
	if !filters.allowFilter("coffee shop") {
		t.Error("allowFilter should match 'coffee shop' (substring)")
	}
	if filters.denyFilter("anything") {
		t.Error("denyFilter should not match anything when nil")
	}
}

func TestGetSearchMatchers_ExcludeOnly(t *testing.T) {
	pattern := "spam"
	filters, err := GetSearchMatchers(nil, &pattern)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !filters.allowFilter("anything") {
		t.Error("allowFilter should match everything when nil")
	}
	if !filters.denyFilter("this is spam") {
		t.Error("denyFilter should match spam")
	}
}

func TestGetSearchMatchers_IncludeAndExclude(t *testing.T) {
	include := "coffee"
	exclude := "delivery"
	filters, err := GetSearchMatchers(&include, &exclude)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !filters.allowFilter("I love coffee") {
		t.Error("should match 'coffee'")
	}
	if !filters.allowFilter("coffee shop") {
		t.Error("should match 'coffee shop' (substring)")
	}
	if !filters.denyFilter("food delivery") {
		t.Error("should deny 'delivery'")
	}
}

func TestGetSearchMatchers_InvalidInclude(t *testing.T) {
	invalid := "["
	_, err := GetSearchMatchers(&invalid, nil)
	if err == nil {
		t.Fatal("expected error for invalid include pattern")
	}
}

func TestGetSearchMatchers_InvalidExclude(t *testing.T) {
	invalid := "["
	_, err := GetSearchMatchers(nil, &invalid)
	if err == nil {
		t.Fatal("expected error for invalid exclude pattern")
	}
}

func TestGetSearchMatchers_IncludeEmptyString(t *testing.T) {
	empty := ""
	filters, err := GetSearchMatchers(&empty, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Empty include string should act like no filter (MATCH_ALL)
	if !filters.allowFilter("anything at all") {
		t.Error("empty include string should not filter")
	}
}

// --- MATCH_ALL and MATCH_NONE sentinel values ---

func TestMatchAll_AlwaysTrue(t *testing.T) {
	if !MATCH_ALL("") {
		t.Error("MATCH_ALL should match empty string")
	}
	if !MATCH_ALL("anything") {
		t.Error("MATCH_ALL should match anything")
	}
	if !MATCH_ALL("x") {
		t.Error("MATCH_ALL should match single char")
	}
}

func TestMatchNone_AlwaysFalse(t *testing.T) {
	if MATCH_NONE("") {
		t.Error("MATCH_NONE should not match empty string")
	}
	if MATCH_NONE("anything") {
		t.Error("MATCH_NONE should not match anything")
	}
	if MATCH_NONE("x") {
		t.Error("MATCH_NONE should not match single char")
	}
}

// --- Integration: filters work with GetAllRecords ---

func TestSearchFilter_Integration_AllPass(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	storage.AddRecord("I love coffee")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("I drink tea")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("Coffee is life")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("Random unrelated")

	filters, _ := GetSearchMatchers(nil, nil)

	result := storage.GetAllRecords(func(rec *MemoryRecord) bool {
		return filters.allowFilter(rec.Text) && !filters.denyFilter(rec.Text)
	})
	if len(result) != 4 {
		t.Errorf("expected 4 records, got %d", len(result))
	}
}

func TestSearchFilter_Integration_ExcludeWorks(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	storage.AddRecord("I love coffee")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("Coffee delivery service")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("I drink tea")

	exclude := "delivery"
	filters, _ := GetSearchMatchers(nil, &exclude)

	result := storage.GetAllRecords(func(rec *MemoryRecord) bool {
		return filters.allowFilter(rec.Text) && !filters.denyFilter(rec.Text)
	})
	if len(result) != 2 {
		t.Errorf("expected 2 records (excluding 'delivery'), got %d", len(result))
	}
}

func TestSearchFilter_Integration_IncludeWorks(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	storage.AddRecord("I drink coffee")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("They are drinking tea")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("Random unrelated")

	include := "drink"
	filters, _ := GetSearchMatchers(&include, nil)

	result := storage.GetAllRecords(func(rec *MemoryRecord) bool {
		return filters.allowFilter(rec.Text) && !filters.denyFilter(rec.Text)
	})

	// 'drink' + 'drinking'
	if len(result) != 2 {
		t.Errorf("expected 2 '%q' records, got %d", include, len(result))
	}
}

func TestSearchFilter_Integration_IncludeAndExclude(t *testing.T) {
	storage, teardown := setupTestStorage(t, 50)
	defer teardown()

	storage.AddRecord("I love coffee")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("Coffee shop near home")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("Coffee delivery is great")
	time.Sleep(2 * time.Millisecond)
	storage.AddRecord("I drink tea")

	include := "coffee"
	exclude := "delivery"
	filters, _ := GetSearchMatchers(&include, &exclude)

	result := storage.GetAllRecords(func(rec *MemoryRecord) bool {
		textLowercase := strings.ToLower(rec.Text)
		return filters.allowFilter(textLowercase) && !filters.denyFilter(textLowercase)
	})

	// 3 coffee records minus 1 with delivery = 2
	if len(result) != 2 {
		t.Errorf("expected 2 coffee records (excluding delivery), got %d", len(result))
	}
}
