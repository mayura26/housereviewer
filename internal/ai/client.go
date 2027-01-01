package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"housereviwer/internal/models"
)

type Client struct {
	APIKey string
	Model  string
	HTTP   *http.Client
}

func New(apiKey, model string) *Client {
	if model == "" {
		model = "gpt-5.4"
	}
	return &Client{
		APIKey: apiKey,
		Model:  model,
		HTTP:   &http.Client{Timeout: 90 * time.Second},
	}
}

func (c *Client) Enabled() bool {
	return c != nil && strings.TrimSpace(c.APIKey) != ""
}

type ScoreResult struct {
	SpaceLayout       float64 `json:"spaceLayout"`
	LocationCommutes  float64 `json:"locationCommutes"`
	ValueForMoney     float64 `json:"valueForMoney"`
	LightOutdoor      float64 `json:"lightOutdoor"`
	ConditionComfort  float64 `json:"conditionComfort"`
	BuildingAmenities float64 `json:"buildingAmenities"`
	Strengths         string  `json:"strengths"`
	Concerns          string  `json:"concerns"`
	Recommendation    string  `json:"recommendation"`
	Notes             string  `json:"notes"`
}

func (c *Client) ExtractListing(ctx context.Context, source, url, text string) (models.ListingFacts, error) {
	schema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"address":            map[string]any{"type": []string{"string", "null"}},
			"suburb":             map[string]any{"type": []string{"string", "null"}},
			"weeklyRent":         map[string]any{"type": []string{"number", "null"}},
			"bedrooms":           map[string]any{"type": []string{"number", "null"}},
			"bathrooms":          map[string]any{"type": []string{"number", "null"}},
			"parking":            map[string]any{"type": []string{"number", "null"}},
			"hasStudy":           map[string]any{"type": []string{"boolean", "null"}},
			"furnished":          map[string]any{"type": []string{"boolean", "null"}},
			"availability":       map[string]any{"type": []string{"string", "null"}},
			"leaseDuration":      map[string]any{"type": []string{"string", "null"}},
			"floorArea":          map[string]any{"type": []string{"number", "null"}},
			"hasBathtub":         map[string]any{"type": []string{"boolean", "null"}},
			"hasAirConditioning": map[string]any{"type": []string{"boolean", "null"}},
			"hasSecureParking":   map[string]any{"type": []string{"boolean", "null"}},
			"hasInternalLaundry": map[string]any{"type": []string{"boolean", "null"}},
			"hasBalcony":         map[string]any{"type": []string{"boolean", "null"}},
			"hasPool":            map[string]any{"type": []string{"boolean", "null"}},
			"hasWasher":          map[string]any{"type": []string{"boolean", "null"}},
			"hasDryer":           map[string]any{"type": []string{"boolean", "null"}},
			"hasDishwasher":      map[string]any{"type": []string{"boolean", "null"}},
			"nbn":                map[string]any{"type": []string{"string", "null"}},
			"listingTitle":       map[string]any{"type": []string{"string", "null"}},
			"listingDescription": map[string]any{"type": []string{"string", "null"}},
			"features":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"imageUrl":           map[string]any{"type": []string{"string", "null"}},
			"inspectionTimes":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
		"required": []string{
			"address", "suburb", "weeklyRent", "bedrooms", "bathrooms", "parking", "hasStudy", "furnished",
			"availability", "leaseDuration", "floorArea", "hasBathtub", "hasAirConditioning", "hasSecureParking",
			"hasInternalLaundry", "hasBalcony", "hasPool", "hasWasher", "hasDryer", "hasDishwasher",
			"nbn", "listingTitle", "listingDescription", "features",
			"imageUrl", "inspectionTimes",
		},
	}
	prompt := fmt.Sprintf(`Extract rental listing facts from this %s page.
URL: %s
Only fill a field when the listing actually states it. If a fact is not stated, return null.
Do not infer a bathtub, study, furnishing, secure parking, pool, washing machine, dryer, or dishwasher unless the text supports it.
A hair dryer is not a clothes dryer. Laundry alone does not mean a washer or dryer is included.
A study must be an actual study or study area, not a guess from spare room language unless the listing uses study wording.
If a listing photo URL is present, copy it into imageUrl. If inspection or open-for-inspection times are listed, copy each time into inspectionTimes. If the page says there are no upcoming inspections, return an empty inspectionTimes array.

LISTING TEXT:
%s`, source, url, clip(text, 24000))

	var facts models.ListingFacts
	if err := c.completeJSON(ctx, prompt, "listing_facts", schema, &facts); err != nil {
		return facts, err
	}
	return facts, nil
}

func (c *Client) ScoreRental(ctx context.Context, payload string) (ScoreResult, error) {
	schema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"spaceLayout":       map[string]any{"type": "number"},
			"locationCommutes":  map[string]any{"type": "number"},
			"valueForMoney":     map[string]any{"type": "number"},
			"lightOutdoor":      map[string]any{"type": "number"},
			"conditionComfort":  map[string]any{"type": "number"},
			"buildingAmenities": map[string]any{"type": "number"},
			"strengths":         map[string]any{"type": "string"},
			"concerns":          map[string]any{"type": "string"},
			"recommendation":    map[string]any{"type": "string"},
			"notes":             map[string]any{"type": "string"},
		},
		"required": []string{"spaceLayout", "locationCommutes", "valueForMoney", "lightOutdoor", "conditionComfort", "buildingAmenities", "strengths", "concerns", "recommendation", "notes"},
	}
	prompt := `Score this rental against the inspection checklist.
Weights: internal space and layout /25, location and commutes /20, value for money /20, natural light and outdoor space /15, property condition and comfort /15, building and amenities /5.
Do not treat UNKNOWN as PASS. Score only from available evidence and keep scores conservative when information is missing.
Hard requirements are reported separately. A high score must not hide unmet requirements.
Return category scores within their maxima.

DATA:
` + payload
	var result ScoreResult
	if err := c.completeJSON(ctx, prompt, "rental_score", schema, &result); err != nil {
		return result, err
	}
	return result, nil
}

func (c *Client) ChatStream(ctx context.Context, system, user string, onDelta func(string) error) (string, error) {
	body := map[string]any{
		"model":  c.Model,
		"stream": true,
		"input": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("openai chat: %s", clip(string(b), 500))
	}

	var full strings.Builder
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}
		var event struct {
			Type  string `json:"type"`
			Delta string `json:"delta"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}
		if event.Delta == "" {
			continue
		}
		full.WriteString(event.Delta)
		if onDelta != nil {
			if err := onDelta(event.Delta); err != nil {
				return full.String(), err
			}
		}
	}
	return full.String(), scanner.Err()
}

func (c *Client) completeJSON(ctx context.Context, prompt, name string, schema map[string]any, dest any) error {
	if !c.Enabled() {
		return fmt.Errorf("OPENAI_API_KEY is not set")
	}
	body := map[string]any{
		"model": c.Model,
		"input": prompt,
		"text": map[string]any{
			"format": map[string]any{
				"type":   "json_schema",
				"name":   name,
				"strict": true,
				"schema": schema,
			},
		},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("openai: %s", clip(string(b), 800))
	}
	text, err := extractOutputText(b)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(text), dest)
}

func extractOutputText(raw []byte) (string, error) {
	var parsed struct {
		OutputText string `json:"output_text"`
		Output     []struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if strings.TrimSpace(parsed.OutputText) != "" {
		return parsed.OutputText, nil
	}
	for _, out := range parsed.Output {
		for _, c := range out.Content {
			if strings.TrimSpace(c.Text) != "" {
				return c.Text, nil
			}
		}
	}
	return "", fmt.Errorf("openai response contained no text")
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
