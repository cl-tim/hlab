package dnssync

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cl-tim/hlab/internal/shellword"
)

// MarkerZone precedes each per-host zone listing in the host-zone read script.
const MarkerZone = "hlab:zone"

// Host zones answer for exactly one name each. A name outside every zone the
// server holds (an ACME HTTP-01 name such as app.example.test) is published as
// a zone of its own rather than under its parent, which would make the server
// authoritative for, and answer NXDOMAIN to, every sibling name.

func validHostZone(r Record) error {
	if !validName(r.Name) || !strings.Contains(r.Name, ".") || !validAddress(r.Address) {
		return fmt.Errorf("refusing host zone %q -> %q", r.Name, r.Address)
	}
	return nil
}

// BuildHostZoneReadScript lists each name's own zone.
func BuildHostZoneReadScript(records []Record) (string, error) {
	var b strings.Builder
	b.WriteString(preamble())
	for _, r := range records {
		if err := validHostZone(r); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "echo %s\ncurl -s -G \"$API/zones/records/get\" --data-urlencode \"token=$T\" --data-urlencode \"domain=%s\" --data-urlencode \"zone=%s\"\necho\n",
			shellword.Quote(MarkerZone+" "+r.Name), r.Name, r.Name)
	}
	b.WriteString("echo '" + MarkerDone + "'\n")
	return b.String(), nil
}

// ParseHostZones returns the apex A record of each per-host zone that exists.
func ParseHostZones(out string) (map[string]string, error) {
	if strings.Contains(out, MarkerNoAuth) {
		return nil, fmt.Errorf("no Technitium admin password at %s, so hlab cannot authenticate", PasswordPath)
	}
	if !strings.Contains(out, MarkerDone) {
		return nil, fmt.Errorf("the zone listing was cut short, so the comparison would be wrong")
	}
	out = out[:strings.LastIndex(out, MarkerDone)]
	got := map[string]string{}
	for _, part := range strings.Split(out, MarkerZone+" ")[1:] {
		name, body, _ := strings.Cut(part, "\n")
		name = strings.TrimSpace(name)
		var doc recordsResponse
		if err := json.Unmarshal([]byte(strings.TrimSpace(body)), &doc); err != nil {
			return nil, fmt.Errorf("could not read zone %s: %w", name, err)
		}
		if doc.Status != "ok" {
			continue // no such zone yet
		}
		for _, r := range doc.Response.Records {
			if r.Type == "A" && strings.EqualFold(strings.TrimSuffix(r.Name, "."), name) {
				got[name] = r.RData.IPAddress
			}
		}
	}
	return got, nil
}

// BuildHostZoneScript creates each name's zone if missing and sets its A
// record. Nothing is deleted.
func BuildHostZoneScript(records []Record) (string, error) {
	var b strings.Builder
	b.WriteString(preamble())
	for _, r := range records {
		if err := validHostZone(r); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, `curl -s -G "$API/zones/create" --data-urlencode "token=$T" --data-urlencode "zone=%s" --data-urlencode "type=Primary" >/dev/null
printf 'zone %%s ' %s
curl -s -G "$API/zones/records/add" --data-urlencode "token=$T" --data-urlencode "domain=%s" --data-urlencode "zone=%s" --data-urlencode "type=A" --data-urlencode "ttl=300" --data-urlencode "ipAddress=%s" --data-urlencode "overwrite=true" | sed -n 's/.*"status":"\([^"]*\)".*/\1/p'
`, r.Name, shellword.Quote(r.Name), r.Name, r.Name, r.Address)
	}
	b.WriteString("echo '" + MarkerDone + "'\n")
	return b.String(), nil
}
