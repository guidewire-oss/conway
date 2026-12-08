package oidc

import (
	"encoding/json"
	"fmt"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"strings"
)

// The OIDC/JWKS/JWT verification and PKCE exchange are exercised end to end
// against a mock IdP in package main (server/oidc_e2e_test.go); the underlying
// crypto is coreos/go-oidc + golang.org/x/oauth2. These tests cover the one
// Conway-specific piece: group-claim extraction and group -> role mapping.

// --- group claim extraction ----------------------------------------------

func rawClaims(m map[string]any) map[string]json.RawMessage {
	b, err := json.Marshal(m)
	if err != nil {
		Fail(err.Error())
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(b, &out); err != nil {
		Fail(err.Error())
	}
	return out
}

var _ = Describe("ExtractGroups", func() {
	It("behaves", func() {
		// array form
		if g := extractGroups(rawClaims(map[string]any{"groups": []string{"a", "b"}}), "groups"); strings.Join(g, ",") != "a,b" {
			Fail(fmt.Sprintf("array claim: got %v", g))
		}
		// bare-string form (some IdPs emit a single group as a string)
		if g := extractGroups(rawClaims(map[string]any{"groups": "solo"}), "groups"); len(g) != 1 || g[0] != "solo" {
			Fail(fmt.Sprintf("string claim: got %v", g))
		}
		// configurable claim name
		if g := extractGroups(rawClaims(map[string]any{"roles": []string{"x"}}), "roles"); len(g) != 1 || g[0] != "x" {
			Fail(fmt.Sprintf("custom claim: got %v", g))
		}
		// missing claim -> nil, not an error
		if g := extractGroups(rawClaims(map[string]any{"email": "a@b.com"}), "groups"); g != nil {
			Fail(fmt.Sprintf("missing claim should be nil, got %v", g))
		}
	})
})

// --- scopes --------------------------------------------------------------

var _ = Describe("ScopesDefault", func() {
	It("behaves", func() {
		if got := (&Config{}).scopes(); strings.Join(got, " ") != "openid profile email groups" {
			Fail(fmt.Sprintf("default scopes: got %v", got))
		}
	})
})

var _ = Describe("ScopesAlwaysIncludeOpenIDDeduped", func() {
	It("behaves", func() {
		// custom list omitting openid -> openid forced in, first
		got := (&Config{Scopes: []string{"profile", "email", "groups"}}).scopes()
		if got[0] != "openid" {
			Fail(fmt.Sprintf("openid must be forced in first: got %v", got))
		}
		if strings.Join(got, " ") != "openid profile email groups" {
			Fail(fmt.Sprintf("custom scopes: got %v", got))
		}
		// duplicates and blanks are dropped
		if got := (&Config{Scopes: []string{"openid", "openid", "", "email"}}).scopes(); strings.Join(got, " ") != "openid email" {
			Fail(fmt.Sprintf("dedup/blank handling: got %v", got))
		}
	})
})

// --- role mapping --------------------------------------------------------

var _ = Describe("ParseRoleMap", func() {
	It("behaves", func() {
		m := ParseRoleMap("conway-admins=admin, conway-facils=facilitator ,bad=nope,,malformed")
		if m["conway-admins"] != "admin" || m["conway-facils"] != "facilitator" {
			Fail(fmt.Sprintf("valid pairs not parsed: %v", m))
		}
		if _, ok := m["bad"]; ok {
			Fail("unknown role should be dropped")
		}
		if len(m) != 2 {
			Fail(fmt.Sprintf("expected 2 entries, got %d: %v", len(m), m))
		}
	})
})

var _ = Describe("RoleMapMapDedupAndPrecedence", func() {
	It("behaves", func() {
		m := ParseRoleMap("g-admin=admin,g-fac=facilitator,g-fac2=facilitator,g-mgr=manager")
		roles := m.Map([]string{"g-mgr", "g-fac", "g-admin", "g-fac2", "unmapped"})
		// deterministic order admin, facilitator, manager; dedup facilitator
		want := []string{"admin", "facilitator", "manager"}
		if strings.Join(roles, ",") != strings.Join(want, ",") {
			Fail(fmt.Sprintf("got %v want %v", roles, want))
		}
	})
})

var _ = Describe("RoleMapIsCaseInsensitive", func() {
	It("behaves", func() {
		// Map key casing and IdP group casing need not match: an Okta group
		// "Test-Conway-Admins" must satisfy a "test-conway-admins" map entry.
		m := ParseRoleMap("test-conway-admins=admin,Conway-Facilitators=facilitator")
		roles := m.Map([]string{"Everyone", "Test-Conway-Admins"})
		if len(roles) != 1 || roles[0] != "admin" {
			Fail(fmt.Sprintf("case-insensitive group match failed: got %v", roles))
		}
		// map-key casing is likewise normalized
		if r := m.Map([]string{"conway-facilitators"}); len(r) != 1 || r[0] != "facilitator" {
			Fail(fmt.Sprintf("case-insensitive map key failed: got %v", r))
		}
	})
})

var _ = Describe("RoleMapEmptyWhenNoMatch", func() {
	It("behaves", func() {
		m := ParseRoleMap("g-admin=admin")
		if roles := m.Map([]string{"everyone", "engineering"}); len(roles) != 0 {
			Fail(fmt.Sprintf("unrecognized groups must map to no roles, got %v", roles))
		}
	})
})

// --- public URL rule (docs/DECISION_LOG.md, Decision 22) -------------------

var _ = Describe("CheckPublicURL", func() {
	DescribeTable("accepts https anywhere and http only on this machine",
		func(publicURL string) { Expect(CheckPublicURL(publicURL)).To(Succeed()) },
		Entry("https on a public host", "https://conway.example.com"),
		Entry("https with a path and trailing slash", "https://conway.example.com/app/"),
		Entry("https on localhost", "https://localhost:8443"),
		Entry("http on localhost", "http://localhost:8741"),
		Entry("http on a localhost subdomain", "http://conway.localhost:8741"),
		Entry("http on IPv4 loopback", "http://127.0.0.1:8741"),
		Entry("http elsewhere in 127/8", "http://127.0.0.2"),
		Entry("http on IPv6 loopback", "http://[::1]:8741"),
		Entry("upper-case host", "http://LOCALHOST:8741"),
	)

	DescribeTable("refuses plain http off this machine, and anything that is not a web URL",
		func(publicURL, reason string) {
			err := CheckPublicURL(publicURL)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(reason))
		},
		Entry("http on a public host", "http://conway.example.com", "SSO needs https there"),
		Entry("http on a private address", "http://10.0.0.5:8741", "SSO needs https there"),
		Entry("http on all interfaces", "http://0.0.0.0:8741", "SSO needs https there"),
		Entry("a host that only starts with localhost", "http://localhost.example.com", "SSO needs https there"),
		Entry("a host that only ends like localhost", "http://notlocalhost", "SSO needs https there"),
		Entry("another scheme", "ftp://conway.example.com", "must start with https://"),
		Entry("no scheme", "conway.example.com", "not a URL with a host"),
		Entry("empty", "", "not a URL with a host"),
		Entry("a port with no hostname", "https://:8443", "not a URL with a host"),
		Entry("a query string", "https://conway.example.com?tenant=a", "no query, fragment or credentials"),
		Entry("a bare question mark", "https://conway.example.com?", "no query, fragment or credentials"),
		Entry("a fragment", "https://conway.example.com/#home", "no query, fragment or credentials"),
		Entry("credentials", "https://user:secret@conway.example.com", "no query, fragment or credentials"),
		Entry("credentials with whitespace", " https://user:secret@conway.example.com ", "no query, fragment or credentials"),
		Entry("credentials over plain http", "http://user:secret@conway.example.com", "no query, fragment or credentials"),
		Entry("leading whitespace", " https://conway.example.com", "surrounding whitespace"),
		Entry("trailing newline", "https://conway.example.com\n", "surrounding whitespace"),
	)
})

var _ = Describe("CheckPublicURL messages", func() {
	// The message is logged at startup; a password in the URL must not be.
	DescribeTable("never repeat credentials",
		func(publicURL string) {
			err := CheckPublicURL(publicURL)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).NotTo(ContainSubstring("s3cret"))
			Expect(err.Error()).NotTo(ContainSubstring("user"))
		},
		Entry("https", "https://user:s3cret@conway.example.com"),
		Entry("plain http", "http://user:s3cret@conway.example.com"),
		Entry("with a query", "https://user:s3cret@conway.example.com?x=1"),
		Entry("with whitespace", "  https://user:s3cret@conway.example.com"),
		Entry("unparseable", "https://user:s3cret@conway.example.com:port"),
	)
})
