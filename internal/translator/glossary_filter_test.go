package translator

import (
	"testing"
)

func TestGlossaryFilter(t *testing.T) {
	testDict := map[string]string{
		"李四": "Li Si",
		"张三": "Zhang San",
		"王五": "Wang Wu",
		"宗门": "Sect",
		"飞剑": "Flying Sword",
	}

	filter := NewGlossaryFilter()
	filter.BuildMachine(testDict)

	chunkText := "This is a story about 张三 fighting with his 飞剑 in the local village."

	relevant := filter.FindRelevantTerms(chunkText)

	expected := map[string]string{
		"张三": "Zhang San",
		"飞剑": "Flying Sword",
	}

	if len(relevant) != len(expected) {
		t.Fatalf("expected %d relevant terms, got %d", len(expected), len(relevant))
	}

	for k, v := range expected {
		if relevant[k] != v {
			t.Errorf("expected term %q to map to %q, got %q", k, v, relevant[k])
		}
	}
	
	// Test empty or no-match scenario
	noMatchText := "This has no Chinese characters at all."
	relevantEmpty := filter.FindRelevantTerms(noMatchText)
	if len(relevantEmpty) != 0 {
		t.Errorf("expected 0 matches, got %d", len(relevantEmpty))
	}
}

func TestGlossaryFilter_EmptyDictionary(t *testing.T) {
	filter := NewGlossaryFilter()
	filter.BuildMachine(map[string]string{})
	
	relevant := filter.FindRelevantTerms("张三 is here")
	if len(relevant) != 0 {
		t.Errorf("expected 0 matches on empty dict, got %d", len(relevant))
	}
}
