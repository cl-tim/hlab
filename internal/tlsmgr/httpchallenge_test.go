package tlsmgr

import (
	"strings"
	"testing"
)

func httpChallengeConfig() Config {
	c := testConfig()
	c.IntermediateLifetime = "2160h"
	c.Resolvers = []string{"192.0.2.53"}
	c.HTTPChallenge = &HTTPChallenge{
		Port:     8444,
		Lifetime: "168h",
		Names: []HTTPChallengeName{
			{Name: "app.example.test", Address: "192.168.1.240"},
			{Name: "upload.example.test", Address: "192.168.1.242"},
		},
	}
	return c
}

func TestHTTPChallengeNamesGetTheirOwnEndpoint(t *testing.T) {
	c := httpChallengeConfig()
	authority, e := c.Render("host:pi")
	if e != nil {
		t.Fatal(e)
	}
	main, extra, found := strings.Cut(authority, "https://pi.lan:8444 {")
	if !found {
		t.Fatalf("no HTTP-01 endpoint:\n%s", authority)
	}
	for _, want := range []string{"challenges http-01", "lifetime 168h", "domains app.example.test upload.example.test", "ca hlab", "resolvers 192.0.2.53"} {
		if !strings.Contains(extra, want) {
			t.Errorf("HTTP-01 endpoint missing %q", want)
		}
	}
	if !strings.Contains(main, "intermediate_lifetime 2160h") {
		t.Error("intermediate lifetime not configured")
	}
	// Device names keep TLS-ALPN-01 only; HTTP-01 names never join that list.
	if strings.Contains(main, "app.example.test") || strings.Contains(extra, "tls-alpn-01") || strings.Contains(extra, "voron.lan") {
		t.Fatalf("challenge policies mixed:\n%s", authority)
	}
	leaf, e := c.Render("printer:voron")
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(leaf, "8444") || strings.Contains(leaf, "http-01") {
		t.Fatal("HTTP-01 endpoint rendered on a device")
	}
}

func TestHTTPChallengeIsOptIn(t *testing.T) {
	authority, e := testConfig().Render("host:pi")
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(authority, "http-01") || strings.Contains(authority, "intermediate_lifetime") || strings.Contains(authority, "lifetime") {
		t.Fatalf("HTTP-01 rendered without configuration:\n%s", authority)
	}
}

func TestHTTPChallengeRefusesUnsafeConfiguration(t *testing.T) {
	for name, mutation := range map[string]func(*Config){
		"wildcard":             func(c *Config) { c.HTTPChallenge.Names[0].Name = "*.example.test" },
		"injection":            func(c *Config) { c.HTTPChallenge.Names[0].Name = "app.example.test\n}" },
		"device name":          func(c *Config) { c.HTTPChallenge.Names[0].Name = "voron.lan" },
		"authority name":       func(c *Config) { c.HTTPChallenge.Names[0].Name = "pi.lan" },
		"external name":        func(c *Config) { c.ExternalNames = []string{"app.example.test"} },
		"duplicate":            func(c *Config) { c.HTTPChallenge.Names[1].Name = "app.example.test" },
		"ipv6 address":         func(c *Config) { c.HTTPChallenge.Names[0].Address = "::1" },
		"no address":           func(c *Config) { c.HTTPChallenge.Names[0].Address = "" },
		"no names":             func(c *Config) { c.HTTPChallenge.Names = nil },
		"authority port":       func(c *Config) { c.HTTPChallenge.Port = 8443 },
		"privileged port":      func(c *Config) { c.HTTPChallenge.Port = 443 },
		"bad lifetime":         func(c *Config) { c.HTTPChallenge.Lifetime = "1w; respond" },
		"lifetime too long":    func(c *Config) { c.HTTPChallenge.Lifetime = "700h" },
		"chain lapses":         func(c *Config) { c.IntermediateLifetime = "720h"; c.HTTPChallenge.Lifetime = "336h" },
		"default intermediate": func(c *Config) { c.IntermediateLifetime = "" },
		"short lifetime":       func(c *Config) { c.HTTPChallenge.Lifetime = "30m" },
	} {
		c := httpChallengeConfig()
		mutation(&c)
		if e := c.Validate(); e == nil {
			t.Errorf("%s: invalid configuration accepted", name)
		}
	}
	if e := httpChallengeConfig().Validate(); e != nil {
		t.Fatal(e)
	}
}
