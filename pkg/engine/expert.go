package engine

import (
	"fmt"

	"imeca/pkg/schema"
)

// ExpertScoreSet encapsulates processed expert scores for a single element.
type ExpertScoreSet struct {
	PerExpert []schema.ScoreCell
	Average   schema.ScoreCell
}

// ProcessItemExpertScores computes per-expert scores and weighted average for a single element.
func ProcessItemExpertScores(experts []schema.Expert, rawScores map[string]float64) ExpertScoreSet {
	if len(experts) == 0 {
		return ExpertScoreSet{
			PerExpert: []schema.ScoreCell{},
			Average:   schema.ScoreCell{Valid: false, Formatted: "-"},
		}
	}

	weights := getExpertWeightMap(experts)

	perExpert := make([]schema.ScoreCell, len(experts))
	for i, exp := range experts {
		if sc, has := rawScores[exp.ID]; has {
			perExpert[i] = schema.ScoreCell{
				Value:     sc,
				Valid:     true,
				Formatted: fmt.Sprintf("%.2f", sc),
			}
		} else {
			perExpert[i] = schema.ScoreCell{
				Value:     0,
				Valid:     false,
				Formatted: "-",
			}
		}
	}

	avgCell := AggregateExpertScores(rawScores, weights)

	return ExpertScoreSet{
		PerExpert: perExpert,
		Average:   avgCell,
	}
}

func computeWeightedAverage(scores map[string]float64, weights map[string]float64) (float64, bool) {
	if len(scores) == 0 {
		return 0, false
	}
	var totalWeighted, totalWeight float64
	for expID, score := range scores {
		w := 1.0
		if weights != nil {
			weight, ok := weights[expID]
			if !ok {
				continue
			}
			if weight > 0 {
				w = weight
			}
		}
		totalWeighted += score * w
		totalWeight += w
	}
	if totalWeight <= 0 {
		return 0, false
	}
	return totalWeighted / totalWeight, true
}

// AggregateExpertScores calculates the weighted average for experts who provided scores.
func AggregateExpertScores(scores map[string]float64, weights map[string]float64) schema.ScoreCell {
	avg, ok := computeWeightedAverage(scores, weights)
	if !ok {
		return schema.ScoreCell{Valid: false, Formatted: "-"}
	}
	return schema.ScoreCell{
		Value:     avg,
		Valid:     true,
		Formatted: fmt.Sprintf("%.2f", avg),
	}
}
