package dnssync

import (
	"strings"
	"testing"
)

func TestHostZonesCoverExactlyTheListedNames(t *testing.T) {
	script, err := BuildHostZoneScript([]Record{{Name: "app.example.test", Address: "192.0.2.10"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`zones/create" --data-urlencode "token=$T" --data-urlencode "zone=app.example.test" --data-urlencode "type=Primary"`,
		`--data-urlencode "domain=app.example.test" --data-urlencode "zone=app.example.test" --data-urlencode "type=A"`,
		`ipAddress=192.0.2.10`, MarkerDone,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("missing %s", want)
		}
	}
	// A zone per host: never the parent, which would claim every sibling name.
	if strings.Contains(script, `zone=example.test"`) || strings.Contains(script, "delete") {
		t.Fatal("script claims a parent zone or deletes")
	}
}

func TestHostZonesRefuseMalformedValues(t *testing.T) {
	for _, r := range []Record{
		{Name: "app.example.test\"; rm -rf /", Address: "192.0.2.10"},
		{Name: "*.example.test", Address: "192.0.2.10"},
		{Name: "test", Address: "192.0.2.10"},
		{Name: "app.example.test", Address: "192.0.2.10; reboot"},
	} {
		if _, err := BuildHostZoneScript([]Record{r}); err == nil {
			t.Errorf("accepted %+v", r)
		}
	}
}

func TestHostZoneReadParsesEachZoneApex(t *testing.T) {
	out := "hlab:zone app.example.test\n" +
		`{"response":{"records":[{"name":"app.example.test","type":"A","rData":{"ipAddress":"192.0.2.10"}}]},"status":"ok"}` +
		"\nhlab:zone api.example.test\n" + `{"status":"error","errorMessage":"No such zone was found"}` + "\nhlab:dns-done\n"
	got, err := ParseHostZones(out)
	if err != nil {
		t.Fatal(err)
	}
	if got["app.example.test"] != "192.0.2.10" {
		t.Errorf("got %v", got)
	}
	if _, ok := got["api.example.test"]; ok {
		t.Error("a missing zone was reported present")
	}
	if _, err = ParseHostZones("hlab:zone app.example.test\n{}"); err == nil {
		t.Error("truncated output accepted")
	}
}
