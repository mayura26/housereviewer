package listings

import (
	"net"
	"testing"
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
