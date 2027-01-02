package scoring

import (
	"fmt"
	"math"

	"housereviwer/internal/ai"
	"housereviwer/internal/checklist"
	"housereviwer/internal/models"
)

type Result struct {
	Breakdown      models.ScoreBreakdown
	Recommendation string
	Strengths      string
	Concerns       string
}

func Deterministic(items []models.ChecklistItem, rental models.Rental, missingCount int) Result {
	byKey := map[string]models.ChecklistItem{}
	unknown := 0
	for _, item := range items {
		byKey[item.Key] = item
		if item.Status == models.StatusUnknown {
			unknown++
		}
	}
	max := checklist.CategoryMax()
	keys := checklist.CategoryKeys()
	scoreCat := func(name string) float64 {
		if name == "value" {
			if rental.WeeklyRent == nil {
				return round1(max[name] * 0.35)
			}
			earned := 0.2
			rent := *rental.WeeklyRent
			switch {
			case rent <= 1000:
				earned = 1
			case rent <= 1200:
				earned = 0.75
			}
			return round1(max[name] * earned)
		}
		list := keys[name]
		if len(list) == 0 {
			return 0
		}
		known := 0.0
		earned := 0.0
		for _, key := range list {
			item, ok := byKey[key]
			if !ok || item.Status == models.StatusUnknown {
				continue
			}
			known++
			if item.Status == models.StatusPass {
				earned++
			}
		}
		if known == 0 {
			return round1(max[name] * 0.35)
		}
		ratio := earned / known
		coverage := known / float64(len(list))
		return round1(max[name] * ratio * (0.55 + 0.45*coverage))
	}

	space := scoreCat("space")
	location := scoreCat("location")
	value := scoreCat("value")
	light := scoreCat("light")
	condition := scoreCat("condition")
	building := scoreCat("building")
	total := round1(space + location + value + light + condition + building)
	provisional := missingCount > 0 || unknown > 8
	return Result{
		Breakdown: models.ScoreBreakdown{
			SpaceLayout:       ptr(space),
			LocationCommutes:  ptr(location),
			ValueForMoney:     ptr(value),
			LightOutdoor:      ptr(light),
			ConditionComfort:  ptr(condition),
			BuildingAmenities: ptr(building),
			Total:             ptr(total),
			Provisional:       provisional,
			Notes:             fmt.Sprintf("%d checklist items still unknown.", unknown),
		},
	}
}

func ApplyAI(base Result, aiScore ai.ScoreResult) Result {
	max := checklist.CategoryMax()
	space := clamp(aiScore.SpaceLayout, max["space"])
	location := clamp(aiScore.LocationCommutes, max["location"])
	value := clamp(aiScore.ValueForMoney, max["value"])
	light := clamp(aiScore.LightOutdoor, max["light"])
	condition := clamp(aiScore.ConditionComfort, max["condition"])
	building := clamp(aiScore.BuildingAmenities, max["building"])
	total := round1(space + location + value + light + condition + building)
	base.Breakdown.SpaceLayout = ptr(space)
	base.Breakdown.LocationCommutes = ptr(location)
	base.Breakdown.ValueForMoney = ptr(value)
	base.Breakdown.LightOutdoor = ptr(light)
	base.Breakdown.ConditionComfort = ptr(condition)
	base.Breakdown.BuildingAmenities = ptr(building)
	base.Breakdown.Total = ptr(total)
	if aiScore.Notes != "" {
		base.Breakdown.Notes = aiScore.Notes
	}
	base.Strengths = aiScore.Strengths
	base.Concerns = aiScore.Concerns
	base.Recommendation = aiScore.Recommendation
	return base
}

func ClampBreakdown(b models.ScoreBreakdown) models.ScoreBreakdown {
	max := checklist.CategoryMax()
	space := clamp(deref(b.SpaceLayout), max["space"])
	location := clamp(deref(b.LocationCommutes), max["location"])
	value := clamp(deref(b.ValueForMoney), max["value"])
	light := clamp(deref(b.LightOutdoor), max["light"])
	condition := clamp(deref(b.ConditionComfort), max["condition"])
	building := clamp(deref(b.BuildingAmenities), max["building"])
	total := round1(space + location + value + light + condition + building)
	b.SpaceLayout = ptr(space)
	b.LocationCommutes = ptr(location)
	b.ValueForMoney = ptr(value)
	b.LightOutdoor = ptr(light)
	b.ConditionComfort = ptr(condition)
	b.BuildingAmenities = ptr(building)
	b.Total = ptr(total)
	return b
}

func clamp(v, max float64) float64 {
	if v < 0 {
		return 0
	}
	if v > max {
		return max
	}
	return round1(v)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func ptr(v float64) *float64 { return &v }

func deref(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}
