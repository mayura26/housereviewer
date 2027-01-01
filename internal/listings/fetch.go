package listings

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

type FetchResult struct {
	URL     string
	Source  string
	HTML    string
	Text    string
	Blocked bool
	Status  int
	Error   string
}

func AllowedURL(raw string) (source string, parsed *url.URL, err error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 2048 {
		return "", nil, fmt.Errorf("url is too long")
	}
	parsed, err = url.Parse(raw)
	if err != nil {
		return "", nil, fmt.Errorf("invalid url")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", nil, fmt.Errorf("url must be http or https")
	}
	if parsed.User != nil {
		return "", nil, fmt.Errorf("url must not include credentials")
	}
	if port := parsed.Port(); port != "" && port != "80" && port != "443" {
		return "", nil, fmt.Errorf("url must use the default http or https port")
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", nil, fmt.Errorf("invalid url")
	}
	switch {
	case host == "realestate.com.au" || strings.HasSuffix(host, ".realestate.com.au"):
		return "realestate.com.au", parsed, nil
	case host == "domain.com.au" || strings.HasSuffix(host, ".domain.com.au"):
		return "domain.com.au", parsed, nil
	default:
		return "", nil, fmt.Errorf("only realestate.com.au and domain.com.au listings are supported")
	}
}

var FetchPage = Fetch

func Fetch(rawURL string) FetchResult {
	source, parsed, err := AllowedURL(rawURL)
	if err != nil {
		return FetchResult{URL: rawURL, Error: err.Error()}
	}
	if _, err := assertSafeFetchURL(parsed.String()); err != nil {
		return FetchResult{URL: rawURL, Source: source, Blocked: true, Error: "listing page could not be read automatically; paste the listing text to continue"}
	}
	client := listingHTTPClient()
	req, err := http.NewRequest(http.MethodGet, parsed.String(), nil)
	if err != nil {
		return FetchResult{URL: rawURL, Source: source, Error: err.Error()}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "en-AU,en;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		return FetchResult{URL: rawURL, Source: source, Blocked: true, Error: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return FetchResult{URL: rawURL, Source: source, Status: resp.StatusCode, Blocked: true, Error: err.Error()}
	}
	htmlText := string(body)
	text := HTMLToText(htmlText)
	blocked := resp.StatusCode == 403 || resp.StatusCode == 429 || looksBlocked(htmlText, text)
	result := FetchResult{
		URL:     parsed.String(),
		Source:  source,
		HTML:    htmlText,
		Text:    text,
		Blocked: blocked,
		Status:  resp.StatusCode,
	}
	if blocked {
		result.Error = "listing page could not be read automatically; paste the listing text to continue"
	}
	return result
}

func looksBlocked(htmlText, text string) bool {
	lower := strings.ToLower(htmlText + " " + text)
	if len(strings.TrimSpace(text)) < 80 {
		return true
	}
	markers := []string{"kpsdk", "captcha", "access denied", "pardon our interruption", "bot protection"}
	for _, m := range markers {
		if strings.Contains(lower, m) && !strings.Contains(lower, "per week") && !strings.Contains(lower, "bedroom") {
			return true
		}
	}
	return false
}

func HTMLToText(raw string) string {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return collapseSpace(stripTags(raw))
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript", "svg":
				return
			}
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "p", "div", "li", "h1", "h2", "h3", "br", "tr", "section":
				b.WriteByte('\n')
			}
		}
	}
	walk(doc)
	return collapseSpace(b.String())
}

func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func collapseSpace(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		out = append(out, strings.Join(fields, " "))
	}
	return strings.Join(out, "\n")
}
