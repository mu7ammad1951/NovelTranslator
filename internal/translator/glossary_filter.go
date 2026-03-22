package translator

import (
	"strings"

	"github.com/cloudflare/ahocorasick"
)

// GlossaryFilter uses an Aho-Corasick state machine to rapidly find applicable glossary terms within text.
type GlossaryFilter struct {
	machine    *ahocorasick.Matcher
	termsDict  map[string]string

	// Keys mapped directly back to their values in identical order as ahocorasick dictionaries
	keys []string
}

// NewGlossaryFilter initializes an empty GlossaryFilter.
func NewGlossaryFilter() *GlossaryFilter {
	return &GlossaryFilter{
		termsDict: make(map[string]string),
	}
}

// BuildMachine constructs the Aho-Corasick trie using all Chinese keys from the provided dictionary.
func (gf *GlossaryFilter) BuildMachine(terms map[string]string) {
	gf.termsDict = make(map[string]string)
	gf.keys = make([]string, 0, len(terms))

	for k, v := range terms {
		kTrim := strings.TrimSpace(k)
		if kTrim == "" {
			continue
		}
		gf.termsDict[kTrim] = v
		gf.keys = append(gf.keys, kTrim)
	}

	if len(gf.keys) > 0 {
		gf.machine = ahocorasick.NewStringMatcher(gf.keys)
	} else {
		gf.machine = nil
	}
}

// FindRelevantTerms scans the provided text block and returns a mapped subset of the glossary
// containing only the Chinese terms that actually appeared in the chunk.
func (gf *GlossaryFilter) FindRelevantTerms(chunkText string) map[string]string {
	if gf.machine == nil || len(gf.keys) == 0 {
		return nil
	}

	matches := gf.machine.Match([]byte(chunkText))
	
	if len(matches) == 0 {
		return nil
	}

	relevant := make(map[string]string)

	for _, index := range matches {
		sourceTerm := gf.keys[index]
		// Add to our relevant subset map
		relevant[sourceTerm] = gf.termsDict[sourceTerm]
	}

	return relevant
}
