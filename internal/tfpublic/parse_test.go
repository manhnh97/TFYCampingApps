package tfpublic

import "testing"

func TestParseKnownPhrases(t *testing.T) {
	cases := []struct {
		span   string
		status string
	}{
		{"This beta is full.", "full"},
		{"This beta isn't accepting any new testers right now.", "closed"},
		{"This beta is currently full.", "full"},
		{"This beta is accepting new testers.", "open"},
		{"This beta is accepting new testers right now.", "open"},
		{"To join the Demo Beta, open the link on your iPhone, iPad, or Mac after you install TestFlight.", "open"},
		{"To join the GitHub beta, open the link on your iPhone, iPad, or Mac after you install TestFlight.", "open"},
		{"このベータ版は満員です。", "full"},
		{"Ce programme bêta est complet.", "full"},
	}
	for _, tc := range cases {
		page := []byte(`<html><title>Demo - TestFlight - Apple</title><div class="beta-status"><span>` + tc.span + `</span></div></html>`)
		got, err := Parse(page)
		if err != nil {
			t.Fatalf("%q: %v", tc.span, err)
		}
		if got.Status != tc.status || got.Title != "Demo" {
			t.Fatalf("%q: got %+v", tc.span, got)
		}
	}
}

func TestParseOpenJoinWithAppName(t *testing.T) {
	page := []byte(`<html><title>GitHub - TestFlight - Apple</title><div class="beta-status"><span>To join the GitHub beta, open the link on your iPhone, iPad, or Mac after you install TestFlight.</span></div></html>`)
	got, err := Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "open" || got.Title != "GitHub" {
		t.Fatalf("%+v", got)
	}
}

func TestParseUnknownIsError(t *testing.T) {
	page := []byte(`<div class="beta-status"><span>Something else</span></div>`)
	if _, err := Parse(page); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseMissingSpanIsError(t *testing.T) {
	if _, err := Parse([]byte(`<html>empty</html>`)); err == nil {
		t.Fatal("expected error")
	}
}
