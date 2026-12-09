package auth

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// specs/037-api-access-tokens.md:158: a token is 256 random bits and is
// stored only as its SHA-256.
var _ = Describe("access tokens", func() {
	It("makes a recognisable token from 256 random bits", func() {
		token, prefix, hash := NewAPIToken()
		Expect(token).To(HavePrefix(APITokenPrefix))
		Expect(token).To(HaveLen(len(APITokenPrefix) + 43)) // 32 bytes, unpadded base64url
		Expect(prefix).To(Equal(token[:12]))
		Expect(hash).To(HaveLen(32))
		Expect(hash).To(Equal(HashAPIToken(token)))
		Expect(IsAPIToken(token)).To(BeTrue())
	})

	It("never repeats", func() {
		a, _, _ := NewAPIToken()
		b, _, _ := NewAPIToken()
		Expect(a).NotTo(Equal(b))
	})

	It("is told apart from a session token, which a session cannot forge into", func() {
		session := SignToken([]byte("secret"), "someone", []string{"admin"}, 1<<40)
		Expect(IsAPIToken(session)).To(BeFalse())
		claims, err := ParseToken([]byte("secret"), session, 1)
		Expect(err).NotTo(HaveOccurred())
		Expect(claims.APIToken).To(BeFalse())
	})
})
