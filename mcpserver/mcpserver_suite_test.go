package main

// The one RunSpecs bootstrap for the tool server, and so the only file here
// permitted to import "testing" under the Go pack's dialect gate.

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestToolServerSuite(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "assistant tool server suite")
}
