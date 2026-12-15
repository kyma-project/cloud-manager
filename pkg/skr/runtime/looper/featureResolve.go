package looper

import (
	"errors"
	"fmt"
	"slices"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
)

var (
	// ErrDeclaredWithoutProviders is set for a declared feature, other than module and prerequisite, that has no providers.
	ErrDeclaredWithoutProviders = errors.New("declared feature has no providers")
	// ErrUnknownDeclaredProvider is set for a declared provider that is not a known provider type.
	ErrUnknownDeclaredProvider = errors.New("declared provider is not a known provider")
	// ErrDeclaredOnFeatureAwareObject is set for a declaration on a type that already names its feature.
	ErrDeclaredOnFeatureAwareObject = errors.New("feature is declared on an object that names its own feature")
)

// UnknownProviderError carries the declared provider that is not a known provider type.
type UnknownProviderError struct {
	Provider string
}

func (e *UnknownProviderError) Error() string {
	return fmt.Sprintf("%v: %q", ErrUnknownDeclaredProvider, e.Provider)
}

func (e *UnknownProviderError) Unwrap() error { return ErrUnknownDeclaredProvider }

// BindingKind names the kind of item the looper gates, the same as the SkrStatus handles.
type BindingKind string

const (
	BindingKindController        BindingKind = "Controller"
	BindingKindIndexer           BindingKind = "Indexer"
	BindingKindInstallerManifest BindingKind = "InstallerManifest"
)

const bindingSubjectNone = "<none>"

// FeatureBinding is the feature and providers of an item the looper gates.
type FeatureBinding struct {
	Kind    BindingKind
	Subject string
	Feature types.FeatureName
	// Providers nil means every provider applies.
	Providers []string
	// Err is set for an invalid declaration; Feature keeps the declared name.
	Err error
}

// BindingDefect classifies why a FeatureBinding cannot be gated.
type BindingDefect int

const (
	BindingDefectDeclaredWithoutProviders BindingDefect = iota + 1
	BindingDefectUnknownDeclaredProvider
	BindingDefectDeclaredOnFeatureAwareObject
	// BindingDefectInvalidDeclaration is an Err that is none of the declaration sentinels.
	BindingDefectInvalidDeclaration
	BindingDefectUnknownFeature
	BindingDefectUnknownKey
)

// IsDeclaration tells that the defect is an invalid declaration, as opposed to a feature the engine cannot gate.
func (d BindingDefect) IsDeclaration() bool {
	return d >= BindingDefectDeclaredWithoutProviders && d <= BindingDefectInvalidDeclaration
}

// Code is the defect code logged as the reason of a gate defect.
func (d BindingDefect) Code() string {
	switch d {
	case BindingDefectDeclaredWithoutProviders:
		return featureGateDefectDeclaredWithoutProviders
	case BindingDefectUnknownDeclaredProvider:
		return featureGateDefectUnknownDeclaredProvider
	case BindingDefectDeclaredOnFeatureAwareObject:
		return featureGateDefectDeclaredOnFeatureAwareObject
	case BindingDefectInvalidDeclaration:
		return featureGateDefectInvalidDeclaration
	case BindingDefectUnknownFeature:
		return featureGateDefectUnknownFeature
	case BindingDefectUnknownKey:
		return featureGateDefectUnknownKey
	}
	return ""
}

// DeclarationDefect returns the defect of an invalid declaration, if the binding has one.
func (b FeatureBinding) DeclarationDefect() (BindingDefect, bool) {
	switch {
	case errors.Is(b.Err, ErrDeclaredWithoutProviders):
		return BindingDefectDeclaredWithoutProviders, true
	case errors.Is(b.Err, ErrUnknownDeclaredProvider):
		return BindingDefectUnknownDeclaredProvider, true
	case errors.Is(b.Err, ErrDeclaredOnFeatureAwareObject):
		return BindingDefectDeclaredOnFeatureAwareObject, true
	case b.Err != nil:
		return BindingDefectInvalidDeclaration, true
	}
	return 0, false
}

// Defect returns the first defect of the binding, if any. known tells whether the engine knows a feature.
func (b FeatureBinding) Defect(known func(types.FeatureName) bool) (BindingDefect, bool) {
	if defect, isDeclaration := b.DeclarationDefect(); isDeclaration {
		return defect, true
	}
	switch {
	case b.Feature == types.FeatureUnknown:
		return BindingDefectUnknownFeature, true
	case !known(b.Feature):
		return BindingDefectUnknownKey, true
	}
	return 0, false
}

// BindingForBuilder resolves the builder. A declared feature replaces the one of the object.
func BindingForBuilder(b registry.Builder, scheme *runtime.Scheme) FeatureBinding {
	obj := b.GetForObj()
	binding := FeatureBinding{Kind: BindingKindController, Subject: bindingSubjectNone}
	if obj != nil {
		binding.Subject = bindingSubject(obj)
	}

	declared, providers := b.DeclaredFeature()
	if declared == "" {
		if obj == nil {
			binding.Feature = types.FeatureUnknown
			return binding
		}
		binding.Feature, binding.Providers = resolveObjectFeature(obj, scheme)
		return binding
	}

	binding.Feature = declared
	binding.Providers = normalizeProviders(providers)
	unknownIdx := slices.IndexFunc(binding.Providers, func(p string) bool { return !feature.IsKnownProvider(p) })
	switch {
	case obj != nil && feature.ObjectToFeature(obj, scheme) != types.FeatureUnknown:
		binding.Err = ErrDeclaredOnFeatureAwareObject
	case declared != types.FeatureModule && declared != types.FeaturePrerequisite && len(binding.Providers) == 0:
		binding.Err = ErrDeclaredWithoutProviders
	case unknownIdx >= 0:
		binding.Err = &UnknownProviderError{Provider: binding.Providers[unknownIdx]}
	}
	return binding
}

// BindingForObject resolves the object of an indexer or an installer document.
func BindingForObject(kind BindingKind, obj client.Object, scheme *runtime.Scheme) FeatureBinding {
	f, providers := resolveObjectFeature(obj, scheme)
	return FeatureBinding{Kind: kind, Subject: bindingSubject(obj), Feature: f, Providers: providers}
}

func resolveObjectFeature(obj client.Object, scheme *runtime.Scheme) (types.FeatureName, []string) {
	return feature.ObjectToFeature(obj, scheme), normalizeProviders(feature.ObjProviders(obj, scheme))
}

func normalizeProviders(providers []string) []string {
	if len(providers) == 0 {
		return nil
	}
	return slices.Clone(providers)
}

func bindingSubject(obj client.Object) string {
	if u, ok := obj.(*unstructured.Unstructured); ok {
		return fmt.Sprintf("%s %s", u.GroupVersionKind().String(), u.GetName())
	}
	return fmt.Sprintf("%T", obj)
}
