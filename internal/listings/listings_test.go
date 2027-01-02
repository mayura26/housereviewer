package listings

import (
	"net"
	"testing"

	"housereviwer/internal/models"
)

func TestAllowedURL(t *testing.T) {
	source, _, err := AllowedURL("https://www.realestate.com.au/property-apartment-nsw-zetland-433597962")
	if err != nil || source != "realestate.com.au" {
		t.Fatalf("rea url: %v %s", err, source)
	}
	source, _, err = AllowedURL("https://www.domain.com.au/123-example-street-zetland-nsw-2017-123")
	if err != nil || source != "domain.com.au" {
		t.Fatalf("domain url: %v %s", err, source)
	}
	if _, _, err := AllowedURL("https://example.com/listing"); err == nil {
		t.Fatal("expected other hosts to be rejected")
	}
	if _, _, err := AllowedURL("https://user:pass@www.realestate.com.au/listing"); err == nil {
		t.Fatal("expected credentialed urls to be rejected")
	}
	if _, _, err := AllowedURL("https://www.realestate.com.au:8443/listing"); err == nil {
		t.Fatal("expected unexpected ports to be rejected")
	}
}

func TestPublicIPGuard(t *testing.T) {
	if isPublicIP(net.ParseIP("127.0.0.1")) {
		t.Fatal("loopback should be rejected")
	}
	if isPublicIP(net.ParseIP("10.0.0.8")) {
		t.Fatal("private address should be rejected")
	}
	if isPublicIP(net.ParseIP("169.254.169.254")) {
		t.Fatal("link-local metadata address should be rejected")
	}
	if !isPublicIP(net.ParseIP("1.1.1.1")) {
		t.Fatal("expected public address to be allowed")
	}
}

func TestHeuristicExtractZetland(t *testing.T) {
	text := `930/20 Gadigal Ave, Zetland, NSW 2017
2 2 1 Apartment
$1,150 per week
Available now
VSQ North 2 bedder+Study with Car space
The Extra study area; Ducting Air Conditioning System.
ensuite with bath. Secure parking. nbn FTTB`
	facts := HeuristicExtract(text)
	if facts.WeeklyRent == nil || *facts.WeeklyRent != 1150 {
		if facts.WeeklyRent == nil {
			t.Fatal("rent: nil")
		}
		t.Fatalf("rent: %v", *facts.WeeklyRent)
	}
	if facts.Bedrooms == nil || *facts.Bedrooms != 2 {
		t.Fatalf("beds: %#v", facts.Bedrooms)
	}
	if facts.HasStudy == nil || !*facts.HasStudy {
		t.Fatal("expected study")
	}
	if facts.HasBathtub == nil || !*facts.HasBathtub {
		t.Fatal("expected bathtub")
	}
	if facts.HasAirConditioning == nil || !*facts.HasAirConditioning {
		t.Fatal("expected air conditioning")
	}
}

func TestHeuristicExtractAmenities(t *testing.T) {
	facts := HeuristicExtract("Internal laundry with washing machine, clothes dryer and dishwasher. Building swimming pool.")
	if facts.HasInternalLaundry == nil || !*facts.HasInternalLaundry {
		t.Fatal("expected laundry")
	}
	if facts.HasWasher == nil || !*facts.HasWasher {
		t.Fatal("expected washer")
	}
	if facts.HasDryer == nil || !*facts.HasDryer {
		t.Fatal("expected dryer")
	}
	if facts.HasDishwasher == nil || !*facts.HasDishwasher {
		t.Fatal("expected dishwasher")
	}
	if facts.HasPool == nil || !*facts.HasPool {
		t.Fatal("expected pool")
	}

	hair := HeuristicExtract("Bathroom includes a hair dryer.")
	if hair.HasDryer != nil {
		t.Fatal("hair dryer should not count as a clothes dryer")
	}
	laundryOnly := HeuristicExtract("Internal laundry.")
	if laundryOnly.HasWasher != nil || laundryOnly.HasDryer != nil {
		t.Fatal("laundry alone should not imply washer or dryer")
	}
	liverpool := HeuristicExtract("Apartment in Liverpool.")
	if liverpool.HasPool != nil {
		t.Fatal("Liverpool should not count as a pool")
	}
}

func TestAllowedImageURL(t *testing.T) {
	got, ok := AllowedImageURL("https://i2.au.reastatic.net/{size}/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg")
	if !ok || got != "https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg" {
		t.Fatalf("rea image: %v %q", ok, got)
	}
	if _, ok := AllowedImageURL("https://rimh2.domainstatic.com.au/abc/photo.jpg"); !ok {
		t.Fatal("expected domainstatic image to be allowed")
	}
	if _, ok := AllowedImageURL("https://rimh2.domain.com.au/abc/photo.jpg"); !ok {
		t.Fatal("expected domain image host to be allowed")
	}
	if _, ok := AllowedImageURL("http://i2.au.reastatic.net/800x600/abc/image.jpg"); ok {
		t.Fatal("expected http image urls to be rejected")
	}
	if _, ok := AllowedImageURL("https://example.com/photo.jpg"); ok {
		t.Fatal("expected other hosts to be rejected")
	}
	if _, ok := AllowedImageURL("https://user:pass@i2.au.reastatic.net/800x600/abc/image.jpg"); ok {
		t.Fatal("expected credentialed image urls to be rejected")
	}
}

func TestExtractMediaREAHTML(t *testing.T) {
	html := `<html><head>
<meta property="og:image" content="https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg">
</head><body>
<script>window.ArgonautExchange={"resi-property_listing-experience-web":{"urqlClientCache":"{\"listing\":{\"inspections\":[{\"label\":\"Inspection Sat 3 Jan 10:00 am - 10:15 am\",\"startTime\":\"2027-01-03T10:00:00+11:00\",\"endTime\":\"2027-01-03T10:15:00+11:00\"}],\"media\":{\"mainImage\":{\"templatedUrl\":\"https://i2.au.reastatic.net/{size}/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg\"}}}}"}};</script>
<p>930/20 Gadigal Ave, Zetland, NSW 2017</p>
</body></html>`
	imageURL, times := ExtractMedia(html, HTMLToText(html))
	if imageURL != "https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg" {
		t.Fatalf("image: %q", imageURL)
	}
	if len(times) != 1 || times[0] != "Inspection Sat 3 Jan 10:00 am - 10:15 am" {
		t.Fatalf("times: %#v", times)
	}
}

func TestExtractMediaDomainHTML(t *testing.T) {
	html := `<html><body>
<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"componentProps":{"listing":{"images":["https://rimh2.domainstatic.com.au/abc/2018799963_1.jpg"],"inspectionTimes":[{"dayOfWeek":"Saturday","day":"3","month":"January","time":"10:00am - 10:15am"}]}}}}}</script>
<p>Inspection details</p>
</body></html>`
	imageURL, times := ExtractMedia(html, HTMLToText(html))
	if imageURL != "https://rimh2.domainstatic.com.au/abc/2018799963_1.jpg" {
		t.Fatalf("image: %q", imageURL)
	}
	if len(times) != 1 || times[0] != "Saturday 3 January 10:00am - 10:15am" {
		t.Fatalf("times: %#v", times)
	}
}

func TestExtractInspectionTimesFromText(t *testing.T) {
	times := ExtractInspectionTimesFromText("Inspection Sat 3 Jan 10:00 am - 10:15 am\nOpen for inspection Sunday 4 Jan 11:00 am")
	if len(times) != 2 {
		t.Fatalf("expected two inspection times, got %#v", times)
	}
	if times[0] != "Sat 3 Jan 10:00 am - 10:15 am" {
		t.Fatalf("first time: %q", times[0])
	}
	if got := ExtractInspectionTimesFromText("No upcoming inspections"); len(got) != 0 {
		t.Fatalf("expected no times, got %#v", got)
	}
}

func TestExtractFloorPlanDoesNotStealHeroPhoto(t *testing.T) {
	html := `<html><head>
<meta property="og:image" content="https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg">
</head><body>
<img src="https://i2.au.reastatic.net/800x600/floorplan-aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg" alt="Floorplan">
<script>window.ArgonautExchange={"listing":{"media":{"floorplans":[{"templatedUrl":"https://i2.au.reastatic.net/{size}/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb/floorplan.jpg"}]}}};</script>
</body></html>`
	imageURL, _ := ExtractMedia(html, HTMLToText(html))
	if imageURL != "https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg" {
		t.Fatalf("hero image: %q", imageURL)
	}
	floorPlan := ExtractFloorPlan(html, HTMLToText(html))
	if floorPlan == "" || !looksLikeFloorplan(floorPlan) {
		t.Fatalf("expected floor plan url, got %q", floorPlan)
	}
	facts := EnrichFacts(models.ListingFacts{}, html, HTMLToText(html))
	if facts.ImageURL != imageURL {
		t.Fatalf("enriched image: %q", facts.ImageURL)
	}
	if facts.FloorPlanURL == "" {
		t.Fatal("expected enriched floor plan")
	}
}

func TestExtractFloorPlanFromDomainJSON(t *testing.T) {
	html := `<html><body>
<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"componentProps":{"listing":{"images":["https://rimh2.domainstatic.com.au/abc/2018799963_1.jpg"],"floorPlans":["https://rimh2.domainstatic.com.au/abc/floorplan-2018799963.jpg"]}}}}}</script>
</body></html>`
	if got := ExtractFloorPlan(html, HTMLToText(html)); got != "https://rimh2.domainstatic.com.au/abc/floorplan-2018799963.jpg" {
		t.Fatalf("domain floor plan: %q", got)
	}
	imageURL, _ := ExtractMedia(html, HTMLToText(html))
	if imageURL != "https://rimh2.domainstatic.com.au/abc/2018799963_1.jpg" {
		t.Fatalf("domain hero image: %q", imageURL)
	}
}

func TestEnrichFactsKeepsExplicitMedia(t *testing.T) {
	facts := models.ListingFacts{
		ImageURL:        "https://i2.au.reastatic.net/800x600/explicit/image.jpg",
		InspectionTimes: []string{"Sat 10:00 am"},
	}
	html := `<meta property="og:image" content="https://i2.au.reastatic.net/800x600/scraped/image.jpg">`
	got := EnrichFacts(facts, html, "Inspection Sat 3 Jan 10:00 am")
	if got.ImageURL != facts.ImageURL {
		t.Fatalf("expected explicit image to win, got %q", got.ImageURL)
	}
	if len(got.InspectionTimes) != 1 || got.InspectionTimes[0] != "Sat 10:00 am" {
		t.Fatalf("expected explicit times to win, got %#v", got.InspectionTimes)
	}
}
