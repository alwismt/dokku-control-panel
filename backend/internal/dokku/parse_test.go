package dokku

import "testing"

func TestParseNameList(t *testing.T) {
	got := ParseNameList("=====> My Apps\nweb\napi\n")
	if len(got) != 2 || got[0] != "web" || got[1] != "api" {
		t.Fatalf("unexpected %#v", got)
	}
}
func TestParseReport(t *testing.T) {
	got := ParseReport("=====> web ps information\n       Deployed:       true\n       Running:        false\n")
	if got["web"]["deployed"] != "true" || got["web"]["running"] != "false" {
		t.Fatalf("unexpected %#v", got)
	}
}
