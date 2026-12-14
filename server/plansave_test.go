package main

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("comparing a stored document with a computed one", func() {
	DescribeTable("by value, not by bytes",
		func(a, b string, same bool) { Expect(sameJSON([]byte(a), []byte(b))).To(Equal(same)) },
		Entry("the database's spacing and key order", `[{"name": "Atlas", "timezone": "UTC"}]`, `[{"timezone":"UTC","name":"Atlas"}]`, true),
		Entry("a different value", `[{"name":"Atlas"}]`, `[{"name":"Beacon"}]`, false),
		Entry("a different order of rows", `[{"name":"Atlas"},{"name":"Beacon"}]`, `[{"name":"Beacon"},{"name":"Atlas"}]`, false),
		Entry("nothing stored yet", ``, `[]`, false),
		Entry("unreadable", `[`, `[`, false),
	)
})
