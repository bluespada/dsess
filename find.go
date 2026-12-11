package dsess

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// FindQuery carries the filters for Find. Text ranks matches by BM25 score and excludes genesis, position, and fork cells unless Kind names one of those kinds. Prefix returns the latest kv.set cell per matching key when Text is empty and restricts text hits to matching keys when Text is set. Kind restricts results to one kind. A Limit of zero or less returns every match. IncludeConsumed includes consumed cells in the candidate set; the zero value excludes consumed cells before kind filtering, text scoring, prefix selection, and limit.
type FindQuery struct {
	Text            string
	Prefix          string
	Kind            string
	Limit           int
	IncludeConsumed bool
}

// Hit carries one Find result with its relevance score and cell snapshot. Score is zero for non-text queries.
type Hit struct {
	Ref   Ref
	Score float64
	Cell  *Cell
}

type scoredCell struct {
	cell  *Cell
	score float64
}

// Find returns cells on the current leaf path matching query. Find excludes consumed cells unless query.IncludeConsumed is true. Text matches rank by descending BM25 score with append order breaking ties. Find returns an error for a closed DB.
func (db *DB) Find(query FindQuery) ([]Hit, error) {
	if err := requireOpenDB(db); err != nil {
		return nil, err
	}
	candidates := collectLeafPathCells(db)
	if !query.IncludeConsumed {
		candidates = excludeConsumedCells(db, candidates)
	}
	var scoredCells []scoredCell
	switch {
	case query.Text != "":
		textCandidates := candidates
		if query.Kind == "" {
			textCandidates = excludeStructuralCells(textCandidates)
		} else {
			textCandidates = filterCellsByKind(textCandidates, query.Kind)
		}
		scoredCells = scoreCellsByText(db, textCandidates, query.Text)
		if query.Prefix != "" {
			scoredCells = filterScoredByKeyPrefix(db, scoredCells, query.Prefix)
		}
	case query.Prefix != "":
		scoredCells = findLatestScoredByKeyPrefix(db, candidates, query.Prefix)
		scoredCells = filterScoredCellsByKind(scoredCells, query.Kind)
	default:
		candidates = filterCellsByKind(candidates, query.Kind)
		for _, cell := range candidates {
			scoredCells = append(scoredCells, scoredCell{cell: cell})
		}
	}
	if query.Limit > 0 && len(scoredCells) > query.Limit {
		scoredCells = scoredCells[:query.Limit]
	}
	hits := make([]Hit, 0, len(scoredCells))
	for _, scored := range scoredCells {
		hits = append(hits, Hit{Ref: Ref(scored.cell.ID), Score: scored.score, Cell: cloneCell(scored.cell)})
	}
	return hits, nil
}

func excludeConsumedCells(db *DB, cells []*Cell) []*Cell {
	filteredCells := make([]*Cell, 0, len(cells))
	for _, cell := range cells {
		if !db.consumed[cell.ID] {
			filteredCells = append(filteredCells, cell)
		}
	}
	return filteredCells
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

func excludeStructuralCells(cells []*Cell) []*Cell {
	filteredCells := make([]*Cell, 0, len(cells))
	for _, cell := range cells {
		if cell.Kind == genesisKind || cell.Kind == positionKind || cell.Kind == forkKind {
			continue
		}
		filteredCells = append(filteredCells, cell)
	}
	return filteredCells
}

func filterScoredCellsByKind(scoredCells []scoredCell, kind string) []scoredCell {
	if kind == "" {
		return scoredCells
	}
	filteredCells := make([]scoredCell, 0, len(scoredCells))
	for _, scored := range scoredCells {
		if scored.cell.Kind == kind {
			filteredCells = append(filteredCells, scored)
		}
	}
	return filteredCells
}

func filterScoredByKeyPrefix(db *DB, scoredCells []scoredCell, prefix string) []scoredCell {
	filteredCells := make([]scoredCell, 0, len(scoredCells))
	for _, scored := range scoredCells {
		key, err := readKVCellKey(db, scored.cell)
		if err != nil {
			continue
		}
		if strings.HasPrefix(key, prefix) {
			filteredCells = append(filteredCells, scored)
		}
	}
	return filteredCells
}

func findLatestScoredByKeyPrefix(db *DB, candidates []*Cell, prefix string) []scoredCell {
	seenKeys := make(map[string]bool)
	latestCells := make([]scoredCell, 0)
	for index := len(candidates) - 1; index >= 0; index-- {
		cell := candidates[index]
		if cell.Kind != kvSetKind && cell.Kind != kvDeleteKind {
			continue
		}
		key, err := readKVCellKey(db, cell)
		if err != nil {
			continue
		}
		if !strings.HasPrefix(key, prefix) || seenKeys[key] {
			continue
		}
		seenKeys[key] = true
		if cell.Kind == kvSetKind {
			latestCells = append(latestCells, scoredCell{cell: cell})
		}
	}
	sort.Slice(latestCells, func(i, j int) bool { return db.posByID[latestCells[i].cell.ID] < db.posByID[latestCells[j].cell.ID] })
	return latestCells
}

func scoreCellsByText(db *DB, candidates []*Cell, queryText string) []scoredCell {
	queryTerms := tokenizeSearchText(queryText)
	if len(queryTerms) == 0 || len(candidates) == 0 {
		return nil
	}
	queryTermSet := make(map[string]bool, len(queryTerms))
	for _, term := range queryTerms {
		queryTermSet[term] = true
	}
	termFreqs := make([]map[string]int, 0, len(candidates))
	docLengths := make([]int, 0, len(candidates))
	documentFreq := make(map[string]int, len(queryTermSet))
	var totalLength int
	for _, cell := range candidates {
		terms := tokenizeSearchText(string(cell.Payload))
		termFreq := make(map[string]int, len(terms))
		for _, term := range terms {
			termFreq[term]++
		}
		for term := range termFreq {
			if queryTermSet[term] {
				documentFreq[term]++
			}
		}
		termFreqs = append(termFreqs, termFreq)
		docLengths = append(docLengths, len(terms))
		totalLength += len(terms)
	}
	averageLength := float64(totalLength) / float64(len(candidates))
	idfByTerm := make(map[string]float64, len(queryTermSet))
	for term := range queryTermSet {
		df := float64(documentFreq[term])
		idfByTerm[term] = math.Log(1 + (float64(len(candidates))-df+0.5)/(df+0.5))
	}
	scoredCells := make([]scoredCell, 0)
	for index, cell := range candidates {
		score := computeBM25Score(termFreqs[index], docLengths[index], queryTerms, idfByTerm, averageLength)
		if score > 0 {
			scoredCells = append(scoredCells, scoredCell{cell: cell, score: score})
		}
	}
	sort.Slice(scoredCells, func(i, j int) bool {
		if scoredCells[i].score != scoredCells[j].score {
			return scoredCells[i].score > scoredCells[j].score
		}
		return db.posByID[scoredCells[i].cell.ID] < db.posByID[scoredCells[j].cell.ID]
	})
	return scoredCells
}

func computeBM25Score(termFreq map[string]int, documentLengthValue int, queryTerms []string, idfByTerm map[string]float64, averageLength float64) float64 {
	if documentLengthValue == 0 {
		return 0
	}
	const k1 = 1.2
	const b = 0.75
	documentLength := float64(documentLengthValue)
	var score float64
	for _, term := range queryTerms {
		freq := termFreq[term]
		if freq == 0 {
			continue
		}
		denominator := float64(freq) + k1*(1-b+b*documentLength/averageLength)
		score += idfByTerm[term] * (float64(freq) * (k1 + 1) / denominator)
	}
	return score
}

func tokenizeSearchText(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})
	return fields
}
