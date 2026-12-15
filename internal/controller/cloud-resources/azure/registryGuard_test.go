package azure

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kyma-project/cloud-manager/pkg/testinfra"
)

// Kept so the suite has a spec: without one BeforeSuite, and the guard it runs, never executes.
var _ = Describe("Feature: SKR controller registry", func() {
	It("Scenario: Every registered controller resolves to a feature", func() {
		Expect(testinfra.CheckRegistryFeatures(infra.Registry(), infra.SKR().Scheme())).To(Succeed())
	})
})
