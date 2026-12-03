package dsl

import (
	ginkgo "github.com/onsi/ginkgo/v2"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func NewWatcherGinkgoTestStart() client.Object {
	spec := ginkgo.CurrentSpecReport()
	return &unstructured.Unstructured{Object: map[string]any{
		"kind": "GinkgoTestStart",
		"spec": map[string]any{
			"id":           spec.LeafNodeLocation.String(),
			"nodeTitles":   spec.ContainerHierarchyTexts,
			"leafTitle":    spec.LeafNodeText,
			"fileLocation": spec.LeafNodeLocation.String(),
		},
	}}
}

func NewWatcherGinkgoTestEnd() client.Object {
	spec := ginkgo.CurrentSpecReport()
	return &unstructured.Unstructured{Object: map[string]any{
		"kind": "GinkgoTestEnd",
		"spec": map[string]any{
			"id":           spec.LeafNodeLocation.String(),
			"nodeTitles":   spec.ContainerHierarchyTexts,
			"leafTitle":    spec.LeafNodeText,
			"fileLocation": spec.LeafNodeLocation.String(),
		},
	}}
}
