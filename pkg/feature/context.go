package feature

import (
	"context"
	"fmt"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/common/objkind"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	"github.com/kyma-project/cloud-manager/pkg/util"
	"k8s.io/apimachinery/pkg/runtime"
	"maps"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"strings"
)

type contextKeyType struct{}

var contextKey = contextKeyType{}

var keyToBuilderMethod = map[types.Key]func(ContextBuilder, string) ContextBuilder{
	types.KeyFeature:         ContextBuilder.Feature,
	types.KeyPlane:           ContextBuilder.Plane,
	types.KeyProvider:        ContextBuilder.Provider,
	types.KeyBrokerPlan:      ContextBuilder.BrokerPlan,
	types.KeyGlobalAccount:   ContextBuilder.GlobalAccount,
	types.KeySubAccount:      ContextBuilder.SubAccount,
	types.KeyRegion:          ContextBuilder.Region,
	types.KeyKyma:            ContextBuilder.Kyma,
	types.KeyShoot:           ContextBuilder.Shoot,
	types.KeyObjKindGroup:    ContextBuilder.ObjKindGroup,
	types.KeyCrdKindGroup:    ContextBuilder.CrdKindGroup,
	types.KeyBusolaKindGroup: ContextBuilder.BusolaKindGroup,
}

// Context holds the attributes a feature is evaluated against.
type Context struct {
	attrs map[string]any
}

// attributes returns all attributes keyed by name. The map is shared across goroutines; callers must not modify it.
func (c *Context) attributes() map[string]any {
	if c == nil {
		return nil
	}
	return c.attrs
}

// ContextReader ===============================================================

func NewContextReaderFromFFCtx(ffCtx *Context) *ContextReader {
	return &ContextReader{ffCtx: ffCtx}
}

func NewContextReaderFromCtx(ctx context.Context) *ContextReader {
	ffCtx := MustContextFromCtx(ctx)
	return NewContextReaderFromFFCtx(ffCtx)
}

type ContextReader struct {
	ffCtx *Context
}

func (r *ContextReader) Landscape() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyLandscape])
}

func (r *ContextReader) Plane() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyPlane])
}

func (r *ContextReader) Feature() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyFeature])
}

func (r *ContextReader) Provider() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyProvider])
}

func (r *ContextReader) BrokerPlan() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyBrokerPlan])
}

func (r *ContextReader) GlobalAccount() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyGlobalAccount])
}

func (r *ContextReader) SubAccount() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeySubAccount])
}

func (r *ContextReader) Region() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyRegion])
}

func (r *ContextReader) Kyma() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyKyma])
}

func (r *ContextReader) Shoot() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyShoot])
}

func (r *ContextReader) ObjKindGroup() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyObjKindGroup])
}

func (r *ContextReader) CrdKindGroup() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyCrdKindGroup])
}

func (r *ContextReader) BusolaKindGroup() string {
	return util.CastInterfaceToString(r.ffCtx.attributes()[types.KeyBusolaKindGroup])
}

// ContextBuilder ===============================================================

type ContextBuilder interface {
	Build(ctx context.Context) context.Context
	FFCtx() *Context

	LoadFromScope(scope *cloudcontrolv1beta1.Scope) ContextBuilder
	LoadFromMap(m map[string]any) ContextBuilder
	Landscape(v string) ContextBuilder
	Feature(v string) ContextBuilder
	FeatureFromObject(obj client.Object, scheme *runtime.Scheme) ContextBuilder
	Plane(v string) ContextBuilder
	Provider(v string) ContextBuilder
	BrokerPlan(v string) ContextBuilder
	GlobalAccount(v string) ContextBuilder
	SubAccount(v string) ContextBuilder
	Kyma(v string) ContextBuilder
	Shoot(v string) ContextBuilder
	Region(v string) ContextBuilder
	// KindGroup in the format kind.group, ie awsnfsvolume.cloud-resources.kyma-project.io
	ObjKindGroup(v string) ContextBuilder
	CrdKindGroup(v string) ContextBuilder
	BusolaKindGroup(v string) ContextBuilder

	// KindsFromObject finds the obj's GVK and sets objKindGroup, crdKindGroup, and busolaKindGroup keys
	// to lower(kind).lower(group) of the GVK.
	// If the obj is CustomResourceDefinition, it will set KindGroup to the CRD defining values
	// lower(spec.names.kind).lower(spec.group).
	KindsFromObject(obj client.Object, scheme *runtime.Scheme) ContextBuilder

	Custom(key string, value any) ContextBuilder
	Std(key types.Key, value string) ContextBuilder
}

func ContextFromCtx(ctx context.Context) *Context {
	ffCtx, ok := ctx.Value(contextKey).(*Context)
	if !ok {
		return nil
	}
	return ffCtx
}

func MustContextFromCtx(ctx context.Context) *Context {
	ffCtx := ContextFromCtx(ctx)
	if ffCtx == nil {
		ffCtx = &Context{attrs: map[string]any{}}
	}
	return ffCtx
}

func ContextBuilderFromCtx(ctx context.Context) ContextBuilder {
	attrs := map[string]any{}
	if ffCtx := ContextFromCtx(ctx); ffCtx != nil {
		maps.Copy(attrs, ffCtx.attrs)
	}
	return &contextBuilderImpl{attrs: attrs}
}

type contextBuilderImpl struct {
	attrs map[string]any
}

func (b *contextBuilderImpl) Build(ctx context.Context) context.Context {
	ffCtx := b.FFCtx()
	return context.WithValue(ctx, contextKey, ffCtx)
}

func (b *contextBuilderImpl) FFCtx() *Context {
	attrs := maps.Clone(b.attrs)
	attrs[types.KeyAllKindGroups] = fmt.Sprintf("%s,%s,%s",
		util.CastInterfaceToString(attrs[types.KeyObjKindGroup]),
		util.CastInterfaceToString(attrs[types.KeyCrdKindGroup]),
		util.CastInterfaceToString(attrs[types.KeyBusolaKindGroup]),
	)
	return &Context{attrs: attrs}
}

func (b *contextBuilderImpl) LoadFromScope(scope *cloudcontrolv1beta1.Scope) ContextBuilder {
	b.Provider("")
	b.Kyma("")
	b.BrokerPlan("")
	b.GlobalAccount("")
	b.SubAccount("")
	b.Region("")
	b.Shoot("")
	if scope != nil {
		b.Provider(string(scope.Spec.Provider))
		b.Kyma(scope.Name)
		b.BrokerPlan(scope.Labels[cloudcontrolv1beta1.LabelScopeBrokerPlanName])
		b.GlobalAccount(scope.Labels[cloudcontrolv1beta1.LabelScopeGlobalAccountId])
		b.SubAccount(scope.Labels[cloudcontrolv1beta1.LabelScopeSubaccountId])
		b.Region(scope.Labels[cloudcontrolv1beta1.LabelScopeRegion])
		b.Shoot(scope.Labels[cloudcontrolv1beta1.LabelScopeShootName])

	}
	return b
}

func (b *contextBuilderImpl) LoadFromMap(m map[string]any) ContextBuilder {
	for k, v := range m {
		b.Custom(k, v)
	}
	return b
}

func (b *contextBuilderImpl) Landscape(v string) ContextBuilder {
	b.attrs[types.KeyLandscape] = v
	return b
}

func (b *contextBuilderImpl) Feature(v string) ContextBuilder {
	b.attrs[types.KeyFeature] = v
	return b
}

func (b *contextBuilderImpl) FeatureFromObject(obj client.Object, scheme *runtime.Scheme) ContextBuilder {
	return b.Feature(ObjectToFeature(obj, scheme))
}

func (b *contextBuilderImpl) Plane(v string) ContextBuilder {
	b.attrs[types.KeyPlane] = v
	return b
}

func (b *contextBuilderImpl) Provider(v string) ContextBuilder {
	b.attrs[types.KeyProvider] = v
	return b
}

func (b *contextBuilderImpl) BrokerPlan(v string) ContextBuilder {
	b.attrs[types.KeyBrokerPlan] = v
	return b
}

func (b *contextBuilderImpl) GlobalAccount(v string) ContextBuilder {
	b.attrs[types.KeyGlobalAccount] = v
	return b
}

func (b *contextBuilderImpl) SubAccount(v string) ContextBuilder {
	b.attrs[types.KeySubAccount] = v
	return b
}

func (b *contextBuilderImpl) Kyma(v string) ContextBuilder {
	b.attrs[types.KeyKyma] = v
	return b
}

func (b *contextBuilderImpl) Shoot(v string) ContextBuilder {
	b.attrs[types.KeyShoot] = v
	return b
}

func (b *contextBuilderImpl) Region(v string) ContextBuilder {
	b.attrs[types.KeyRegion] = v
	return b
}

func (b *contextBuilderImpl) ObjKindGroup(v string) ContextBuilder {
	b.attrs[types.KeyObjKindGroup] = v
	return b
}

func (b *contextBuilderImpl) CrdKindGroup(v string) ContextBuilder {
	b.attrs[types.KeyCrdKindGroup] = v
	return b
}

func (b *contextBuilderImpl) BusolaKindGroup(v string) ContextBuilder {
	b.attrs[types.KeyBusolaKindGroup] = v
	return b
}

func (b *contextBuilderImpl) KindsFromObject(obj client.Object, scheme *runtime.Scheme) ContextBuilder {
	b.ObjKindGroup("")
	b.CrdKindGroup("")
	b.BusolaKindGroup("")

	kindInfo := objkind.ObjectKinds(obj, scheme)
	if !kindInfo.ObjOK {
		return b
	}

	b.ObjKindGroup(strings.ToLower(kindInfo.ObjGK.String()))
	if kindInfo.CrdOK {
		b.CrdKindGroup(strings.ToLower(kindInfo.CrdGK.String()))
	}
	if kindInfo.BusolaOK {
		b.BusolaKindGroup(strings.ToLower(kindInfo.BusolaGK.String()))
	}

	return b
}

func (b *contextBuilderImpl) Custom(key string, value any) ContextBuilder {
	b.attrs[key] = value
	return b
}

func (b *contextBuilderImpl) Std(key types.Key, value string) ContextBuilder {
	keyToBuilderMethod[key](b, value)
	return b
}
