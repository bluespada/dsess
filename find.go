package dsess

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// FindQuery carries the filters for Find. Text ranks matches by BM25 score. Prefix returns the latest kv.set cell per matching key when Text is empty. Kind restricts results to one kind. A Limit of zero returns every match.
type FindQuery struct {
	Text   string
	Prefix string
	Kind   string
	Limit  int
}

// Hit carries one Find result with its relevance score and cell snapshot. Score is zero for non-text queries.
type Hit struct {
	Ref   Ref
	Score float64
	Cell  *Cell
}

// Find returns cells on the current leaf path matching query. Text matches rank by descending BM25 score with seq order breaking ties. Find returns an error for a closed DB.
func (db *DB) Find(query FindQuery) ([]Hit, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := requireOpenDB(db); err != nil {
		return nil, err
	}
	candidates := filterCellsByKind(leafPathCells(db), query.Kind)
	var hits []Hit
	switch {
	case query.Text != "":
		hits = scoreCellsByText(candidates, query.Text)
		if query.Prefix != "" {
			hits = filterHitsByKeyPrefix(hits, query.Prefix)
		}
	case query.Prefix != "":
		hits = findLatestCellsByKeyPrefix(candidates, query.Prefix)
	default:
		for _, cell := range candidates {
			hits = append(hits, Hit{Ref: Ref(cell.ID), Cell: cloneCell(cell)})
		}
	}
	if query.Limit > 0 && len(hits) > query.Limit {
		hits = hits[:query.Limit]
	}
	return hits, nil
}

func filterCellsByKind(cells []*Cell, kind string) []*Cell {
	if kind == "" {
		return cells
	}
	filteredCells := make([]*Cell, 0)
	for _, cell := range cells {
		if cell.Kind == kind {
			filteredCells = append(filteredCells, cell)
		}
	}
	return filteredCells
}

func filterHitsByKeyPrefix(hits []Hit, prefix string) []Hit {
	filteredHits := make([]Hit, 0, len(hits))
	for _, hit := range hits {
		key, err := readKVCellKey(hit.Cell)
		if err != nil {
			continue
		}
		if strings.HasPrefix(key, prefix) {
			filteredHits = append(filteredHits, hit)
		}
	}
	return filteredHits
}

func findLatestCellsByKeyPrefix(candidates []*Cell, prefix string) []Hit {
	seenKeys := make(map[string]bool)
	latestHits := make([]Hit, 0)
	for index := len(candidates) - 1; index >= 0; index-- {
		cell := candidates[index]
		if cell.Kind != kvSetKind && cell.Kind != kvDeleteKind {
			continue
		}
		key, err := readKVCellKey(cell)
		if err != nil {
			continue
		}
		if !strings.HasPrefix(key, prefix) || seenKeys[key] {
			continue
		}
		seenKeys[key] = true
		if cell.Kind == kvSetKind {
			latestHits = append(latestHits, Hit{Ref: Ref(cell.ID), Cell: cloneCell(cell)})
		}
	}
	sort.Slice(latestHits, func(i, j int) bool { return latestHits[i].Cell.Seq < latestHits[j].Cell.Seq })
	return latestHits
}

func scoreCellsByText(candidates []*Cell, queryText string) []Hit {
	queryTerms := tokenizeSearchText(queryText)
	if len(queryTerms) == 0 {
		return nil
	}
	documents := make([][]string, 0, len(candidates))
	documentFreq := make(map[string]int)
	var totalLength int
	for _, cell := range candidates {
		terms := tokenizeSearchText(string(cell.Payload))
		documents = append(documents, terms)
		totalLength += len(terms)
		countTermFreq(terms, documentFreq)
	}
	if len(candidates) == 0 {
		return nil
	}
	averageLength := float64(totalLength) / float64(len(candidates))
	hits := make([]Hit, 0)
	for index, cell := range candidates {
		score := computeBM25Score(documents[index], queryTerms, documentFreq, len(candidates), averageLength)
		if score > 0 {
			hits = append(hits, Hit{Ref: Ref(cell.ID), Score: score, Cell: cloneCell(cell)})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Cell.Seq < hits[j].Cell.Seq
	})
	return hits
}

func countTermFreq(terms []string, documentFreq map[string]int) {
	seenTerms := make(map[string]bool, len(terms))
	for _, term := range terms {
		if seenTerms[term] {
			continue
		}
		seenTerms[term] = true
		documentFreq[term]++
	}
}

func computeBM25Score(terms []string, queryTerms []string, documentFreq map[string]int, documentCount int, averageLength float64) float64 {
	if len(terms) == 0 {
		return 0
	}
	termFreq := make(map[string]int, len(terms))
	for _, term := range terms {
		termFreq[term]++
	}
	const k1 = 1.2
	const b = 0.75
	documentLength := float64(len(terms))
	var score float64
	for _, term := range queryTerms {
		freq := termFreq[term]
		if freq == 0 {
			continue
		}
		df := float64(documentFreq[term])
		idf := math.Log(1 + (float64(documentCount)-df+0.5)/(df+0.5))
		denominator := float64(freq) + k1*(1-b+b*documentLength/averageLength)
		score += idf * (float64(freq) * (k1 + 1) / denominator)
	}
	return score
}

func tokenizeSearchText(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})
	return fields
}
