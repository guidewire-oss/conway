package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"time"

	"conway/server/oidc"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("the OIDC flow store", func() {
	It("hands each flow out exactly once", func() {
		s := &server{oidcFlows: map[string]*oidcFlow{}}
		s.putFlow("state-1", &oidcFlow{nonce: "n", verifier: "v", expires: time.Now().Add(time.Minute)})
		f := s.takeFlow("state-1")
		Expect(f).NotTo(BeNil())
		Expect(f.nonce).To(Equal("n"))
		Expect(s.takeFlow("state-1")).To(BeNil(), "second take must be nil (single-use)")
		Expect(s.takeFlow("never-existed")).To(BeNil(), "unknown state must be nil")
	})

	It("refuses expired flows", func() {
		s := &server{oidcFlows: map[string]*oidcFlow{}}
		s.putFlow("old", &oidcFlow{expires: time.Now().Add(-time.Second)})
		Expect(s.takeFlow("old")).To(BeNil(), "expired flow must not be returned")
	})
})

// docs/DECISION_LOG.md, Decision 22: SSO never starts behind a plain-HTTP
// public URL off this machine. The refusal comes before discovery, so no
// request leaves for the identity provider.
var _ = Describe("SSO startup", func() {
	// A stand-in identity provider that counts every request it receives.
	var requests atomic.Int64
	var idp *httptest.Server
	setenv := func(k, v string) {
		old, had := os.LookupEnv(k)
		Expect(os.Setenv(k, v)).To(Succeed())
		DeferCleanup(func() {
			if had {
				_ = os.Setenv(k, old)
			} else {
				_ = os.Unsetenv(k)
			}
		})
	}
	BeforeEach(func() {
		requests.Store(0)
		idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			http.Error(w, "no discovery document here", http.StatusNotFound)
		}))
		DeferCleanup(idp.Close)
		setenv("CONWAY_OIDC_ISSUER", idp.URL)
		setenv("CONWAY_OIDC_CLIENT_ID", "conway")
		setenv("CONWAY_OIDC_ROLE_MAP", "conway-admins=admin")
	})

	It("stays off for a plain-HTTP public URL on another host, without contacting the identity provider", func() {
		Expect(buildOIDC(context.Background(), "http://conway.example.test")).To(BeNil())

		Expect(requests.Load()).To(BeZero(), "refused before discovery")
	})

	// The counter is real: an accepted public URL does reach discovery.
	It("contacts the identity provider once the public URL is acceptable", func() {
		Expect(buildOIDC(context.Background(), "https://conway.example.test")).To(BeNil(), "discovery fails against the stand-in")

		Expect(requests.Load()).To(BeNumerically(">", 0))
	})

	// Fails if the trimming is removed: the padded URL would then be refused
	// for its whitespace and discovery would never be reached.
	It("trims the public URL before checking and using it", func() {
		Expect(buildOIDC(context.Background(), "  https://conway.example.test\n")).To(BeNil(), "discovery fails against the stand-in")

		Expect(requests.Load()).To(BeNumerically(">", 0))
	})
})

var _ = Describe("SSO identity mapping", func() {
	It("prefers the lower-cased email for username, the name for display", func() {
		id := &oidc.Identity{Subject: "00u1", Email: "Dana@Acme.com", Name: "Dana Ops"}
		Expect(ssoUsername(id)).To(Equal("dana@acme.com"))
		Expect(ssoDisplay(id)).To(Equal("Dana Ops"))
	})

	It("falls back to a subject-based key when email or name are missing", func() {
		id2 := &oidc.Identity{Subject: "00u2"}
		Expect(ssoUsername(id2)).To(Equal("sso:00u2"))
		Expect(ssoDisplay(id2)).To(Equal("sso:00u2"))
	})

	// A user whose groups map to no Conway role must be denied and never provisioned.
	It("maps unrecognized groups to no roles", func() {
		m := oidc.ParseRoleMap("conway-admins=admin")
		Expect(m.Map([]string{"everyone"})).To(BeEmpty(),
			"no recognized group must yield no roles")
	})
})
