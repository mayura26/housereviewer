package listings

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"

	"housereviwer/internal/models"
)

const (
	MaxImageURLLen          = 2048
	MaxInspectionTimes      = 20
	MaxInspectionTimeLen    = 128
	inspectionDisplayLayout = "Mon 2 Jan 3:04 pm"
)

var (
	inspectionLineRe = regexp.MustCompile(`(?i)(?:inspection|open(?:\s+for\s+inspection)?)\s*[:\-]?\s*((?:mon|tue|wed|thu|fri|sat|sun)[a-z]*\.?(?:\s+\d{1,2})?(?:\s+[a-z]{3,9})?(?:\s+\d{4})?\s*,?\s*\d{1,2}(?::\d{2})?\s*(?:am|pm)(?:\s*(?:[-–]|to)\s*\d{1,2}(?::\d{2})?\s*(?:am|pm))?)`)
	openTimeRe       = regexp.MustCompile(`(?i)\bopen\s+((?:mon|tue|wed|thu|fri|sat|sun)[a-z]*\.?\s+\d{1,2}(?::\d{2})?\s*(?:am|pm)(?:\s*(?:[-–]|to)\s*\d{1,2}(?::\d{2})?\s*(?:am|pm))?)`)
	httpsURLRe       = regexp.MustCompile(`https://[^\s"'<>\\]+`)
	jsonObjectRe     = regexp.MustCompile(`(?s)\{.*\}|\[.*\]`)
)

func AllowedImageURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.ReplaceAll(raw, "{size}", "800x600")
	if raw == "" || len(raw) > MaxImageURLLen {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if parsed.Scheme != "https" {
		return "", false
	}
	if parsed.User != nil {
		return "", false
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" || !allowedImageHost(host) {
		return "", false
	}
	if parsed.Path == "" || parsed.Path == "/" {
		return "", false
	}
	return parsed.String(), true
}

func allowedImageHost(host string) bool {
	switch {
	case host == "reastatic.net" || strings.HasSuffix(host, ".reastatic.net"):
		return true
	case host == "domainstatic.com.au" || strings.HasSuffix(host, ".domainstatic.com.au"):
		return true
	case host == "rimh2.domain.com.au":
		return true
	default:
		return false
	}
}

func NormalizeInspectionTimes(times []string) []string {
	out := make([]string, 0, len(times))
	seen := map[string]bool{}
	for _, item := range times {
		item = strings.Join(strings.Fields(strings.TrimSpace(item)), " ")
		if item == "" {
			continue
		}
		if utf8.RuneCountInString(item) > MaxInspectionTimeLen {
			item = string([]rune(item)[:MaxInspectionTimeLen])
		}
		key := strings.ToLower(item)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
		if len(out) >= MaxInspectionTimes {
			break
		}
	}
	return out
}

func EnrichFacts(facts models.ListingFacts, htmlText, text string) models.ListingFacts {
	imageURL, times := ExtractMedia(htmlText, text)
	overlay := models.ListingFacts{}
	if facts.ImageURL == "" {
		overlay.ImageURL = imageURL
	}
	if len(facts.InspectionTimes) == 0 {
		overlay.InspectionTimes = times
	}
	return MergeFacts(facts, overlay)
}

func ExtractMedia(htmlText, text string) (string, []string) {
	imageURL := ""
	var times []string
	if strings.TrimSpace(htmlText) != "" {
		imageURL, times = extractMediaFromHTML(htmlText)
	}
	if len(times) == 0 {
		times = ExtractInspectionTimesFromText(text)
	}
	if imageURL == "" {
		imageURL = firstAllowedImageURL(htmlText + "\n" + text)
	}
	return imageURL, NormalizeInspectionTimes(times)
}

func ExtractInspectionTimesFromText(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if strings.Contains(strings.ToLower(text), "no upcoming inspections") {
		return nil
	}
	var times []string
	for _, match := range inspectionLineRe.FindAllStringSubmatch(text, -1) {
		if len(match) == 2 {
			times = append(times, match[1])
		}
	}
	for _, match := range openTimeRe.FindAllStringSubmatch(text, -1) {
		if len(match) == 2 {
			times = append(times, "Open "+match[1])
		}
	}
	return NormalizeInspectionTimes(times)
}

func extractMediaFromHTML(raw string) (string, []string) {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return firstAllowedImageURL(raw), ExtractInspectionTimesFromText(HTMLToText(raw))
	}

	acc := mediaAcc{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "meta":
				prop := strings.ToLower(attr(n, "property") + " " + attr(n, "name"))
				if strings.Contains(prop, "og:image") || strings.Contains(prop, "twitter:image") {
					acc.addImage(attr(n, "content"))
				}
			case "link":
				if strings.EqualFold(attr(n, "rel"), "image_src") {
					acc.addImage(attr(n, "href"))
				}
			case "img":
				acc.addImage(attr(n, "src"))
				acc.addImage(attr(n, "data-src"))
			case "script":
				script := scriptText(n)
				if script != "" {
					acc.walkScript(script)
				}
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if acc.image == "" {
		acc.image = firstAllowedImageURL(raw)
	}
	return acc.image, NormalizeInspectionTimes(acc.times)
}

type mediaAcc struct {
	image string
	times []string
}

func (a *mediaAcc) addImage(raw string) {
	if a.image != "" {
		return
	}
	if allowed, ok := AllowedImageURL(html.UnescapeString(raw)); ok && !looksLikeFloorplan(allowed) {
		a.image = allowed
	}
}

func (a *mediaAcc) addTime(raw string) {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		a.times = append(a.times, raw)
	}
}

func (a *mediaAcc) walkScript(script string) {
	script = strings.TrimSpace(script)
	if script == "" {
		return
	}
	if strings.Contains(script, "ArgonautExchange") {
		if blob := jsonObjectRe.FindString(script); blob != "" {
			a.walkJSONBytes([]byte(blob))
		}
	}
	if parsed, ok := parseJSONValue(script); ok {
		a.walkJSON(parsed)
		return
	}
	if blob := jsonObjectRe.FindString(script); blob != "" {
		a.walkJSONBytes([]byte(blob))
	}
}

func (a *mediaAcc) walkJSONBytes(raw []byte) {
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return
	}
	a.walkJSON(parsed)
}

func (a *mediaAcc) walkJSON(v any) {
	switch typed := v.(type) {
	case map[string]any:
		a.walkMap(typed)
	case []any:
		for _, item := range typed {
			a.walkJSON(item)
		}
	case string:
		trimmed := strings.TrimSpace(typed)
		if allowed, ok := AllowedImageURL(trimmed); ok && !looksLikeFloorplan(allowed) {
			a.addImage(allowed)
			return
		}
		if parsed, ok := parseJSONValue(trimmed); ok {
			a.walkJSON(parsed)
		}
	}
}

func (a *mediaAcc) walkMap(m map[string]any) {
	for _, key := range []string{"mainImage", "heroImage", "ogImage", "image", "templatedUrl", "imageUrl"} {
		if value, ok := m[key]; ok {
			a.addImage(stringValue(value))
			if nested, ok := value.(map[string]any); ok {
				a.addImage(stringValue(nested["templatedUrl"]))
				a.addImage(stringValue(nested["url"]))
			}
		}
	}
	if images, ok := m["images"].([]any); ok {
		for _, item := range images {
			a.addImage(stringValue(item))
			if nested, ok := item.(map[string]any); ok {
				a.addImage(stringValue(nested["templatedUrl"]))
				a.addImage(stringValue(nested["url"]))
				if original, ok := nested["original"].(map[string]any); ok {
					a.addImage(stringValue(original["url"]))
				}
			}
		}
	}
	for _, key := range []string{"inspections", "inspectionTimes"} {
		if items, ok := m[key].([]any); ok {
			for _, item := range items {
				a.addTime(inspectionLabel(item))
			}
		}
	}
	if inspection, ok := m["inspection"].(map[string]any); ok {
		a.addTime(inspectionLabel(inspection))
	}
	for _, value := range m {
		a.walkJSON(value)
	}
}

func inspectionLabel(v any) string {
	switch typed := v.(type) {
	case string:
		return strings.TrimSpace(typed)
	case map[string]any:
		for _, key := range []string{"label", "display", "labelShort"} {
			if label := strings.TrimSpace(stringValue(typed[key])); label != "" {
				return label
			}
		}
		start := firstNonEmpty(
			stringValue(typed["startTime"]),
			stringValue(typed["openTime"]),
			stringValue(typed["openingDateTime"]),
			stringValue(typed["start"]),
		)
		end := firstNonEmpty(
			stringValue(typed["endTime"]),
			stringValue(typed["closeTime"]),
			stringValue(typed["end"]),
		)
		if formatted := formatInspectionRange(start, end); formatted != "" {
			return formatted
		}
		day := strings.TrimSpace(strings.Join([]string{
			stringValue(typed["dayOfWeek"]),
			stringValue(typed["day"]),
			stringValue(typed["month"]),
		}, " "))
		clock := strings.TrimSpace(stringValue(typed["time"]))
		return strings.TrimSpace(day + " " + clock)
	default:
		return ""
	}
}

func formatInspectionRange(start, end string) string {
	startTime, ok := parseInspectionTime(start)
	if !ok {
		return ""
	}
	label := startTime.Format(inspectionDisplayLayout)
	if endTime, ok := parseInspectionTime(end); ok {
		label += " - " + endTime.Format("3:04 pm")
	}
	return label
}

func parseInspectionTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func parseJSONValue(raw string) (any, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || (raw[0] != '{' && raw[0] != '[') {
		return nil, false
	}
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, false
	}
	return parsed, true
}

func firstAllowedImageURL(raw string) string {
	for _, match := range httpsURLRe.FindAllString(raw, -1) {
		match = strings.TrimRight(match, ".,);]")
		if allowed, ok := AllowedImageURL(html.UnescapeString(match)); ok && !looksLikeFloorplan(allowed) {
			return allowed
		}
	}
	return ""
}

func looksLikeFloorplan(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.Contains(lower, "floorplan") || strings.Contains(lower, "floor-plan")
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func scriptText(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}

func stringValue(v any) string {
	switch typed := v.(type) {
	case string:
		return typed
	default:
		return ""
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
