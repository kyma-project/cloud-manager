package looper

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	cloudresourcesv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-resources/v1beta1"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/kyma-project/cloud-manager/pkg/feature/types"
	skrmanager "github.com/kyma-project/cloud-manager/pkg/skr/runtime/manager"
	skrreconcile "github.com/kyma-project/cloud-manager/pkg/skr/runtime/reconcile"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
)

type recordingStarter struct {
	indexed    []client.Object
	setUp      []client.Object
	indexErr   error
	setUpErr   error
	indexCalls int
	setUpCalls int
}

func (s *recordingStarter) IndexField(_ context.Context, indexer registry.SkrIndexer) error {
	s.indexCalls++
	if s.indexErr != nil {
		return s.indexErr
	}
	s.indexed = append(s.indexed, indexer.Obj())
	return nil
}

func (s *recordingStarter) SetupWithManager(b registry.Builder) error {
	s.setUpCalls++
	if s.setUpErr != nil {
		return s.setUpErr
	}
	s.setUp = append(s.setUp, b.GetForObj())
	return nil
}

type runnerTestFactory struct{}

func (runnerTestFactory) New(skrreconcile.ReconcilerArguments) reconcile.Reconciler { return nil }

func registerController(t *testing.T, reg registry.SkrRegistry, obj client.Object, declared *declaration) {
	t.Helper()
	b := reg.Register().WithFactory(runnerTestFactory{})
	if obj != nil {
		b.For(obj)
	}
	if declared != nil {
		b.WithFeature(declared.feature, declared.providers...)
	}
	require.NoError(t, b.Complete())
}

func registerIndexer(reg registry.SkrRegistry, obj client.Object) {
	reg.IndexField(obj, "f", func(client.Object) []string { return nil })
}

type declaration struct {
	feature   types.FeatureName
	providers []string
}

func providerOption(runner string) *cloudcontrolv1beta1.ProviderType {
	if runner == gateNone {
		return nil
	}
	return new(cloudcontrolv1beta1.ProviderType(runner))
}

const (
	itemController = "Controller"
	itemIndexer    = "Indexer"
)

func TestRunnerRecordedSkrStatusOutcomes(t *testing.T) {
	const (
		trial    = true
		notTrial = false
	)
	var (
		started      = []string{"FeatureEnabled: true", "Starting"}
		disabled     = []string{"FeatureEnabled: false"}
		notSupported = []string{"NotSupportedByProvider"}
		azureRwxPv   = func(providers ...string) *declaration {
			return &declaration{feature: types.FeatureAzureRwxPv, providers: providers}
		}
	)

	testData := []struct {
		kind     string
		obj      client.Object
		declared *declaration
		runner   string
		trial    bool
		on       string
		feature  types.FeatureName
		outcomes []string
		starts   int
	}{
		{itemController, &cloudresourcesv1beta1.CloudResources{}, nil, gateAws, trial, gateNone, types.FeatureModule, started, 1},
		{itemController, &cloudresourcesv1beta1.IpRange{}, nil, gateAws, trial, gateAws, types.FeaturePrerequisite, disabled, 0},
		{itemController, &cloudresourcesv1beta1.IpRange{}, nil, gateAws, notTrial, gateNone, types.FeaturePrerequisite, started, 1},
		{itemController, &cloudresourcesv1beta1.WafPolicy{}, nil, gateAws, notTrial, gateNone, types.FeatureWAF, disabled, 0},
		{itemController, &cloudresourcesv1beta1.WafPolicy{}, nil, gateNone, notTrial, gateAws, types.FeatureWAF, started, 1},
		{itemController, &cloudresourcesv1beta1.WafPolicy{}, nil, gateNone, notTrial, gateGcp, types.FeatureWAF, disabled, 0},
		{itemController, &cloudresourcesv1beta1.GcpNfsVolume{}, nil, gateAws, notTrial, gateAws, types.FeatureNfs, notSupported, 0},
		{itemController, &corev1.PersistentVolume{}, nil, gateAws, notTrial, gateAws, types.FeatureUnknown, disabled, 0},
		{itemController, nil, nil, gateAws, notTrial, gateAws, types.FeatureUnknown, disabled, 0},
		{itemController, &corev1.PersistentVolume{}, azureRwxPv(gateAzure), gateAws, notTrial, gateAzure, types.FeatureAzureRwxPv, notSupported, 0},
		{itemController, &corev1.PersistentVolume{}, azureRwxPv(gateAzure), gateAzure, notTrial, gateAzure, types.FeatureAzureRwxPv, started, 1},
		{itemController, &corev1.PersistentVolume{}, azureRwxPv(gateAzure), gateAzure, notTrial, gateNone, types.FeatureAzureRwxPv, disabled, 0},
		{itemController, &corev1.PersistentVolume{}, azureRwxPv(gateAzure), gateAzure, trial, gateAzure, types.FeatureAzureRwxPv, disabled, 0},
		{itemController, &corev1.PersistentVolume{}, azureRwxPv(gateAzure), gateNone, notTrial, gateAzure, types.FeatureAzureRwxPv, started, 1},
		{itemController, &corev1.PersistentVolume{}, azureRwxPv(), gateAzure, notTrial, gateAzure, types.FeatureAzureRwxPv, disabled, 0},
		{itemController, &corev1.PersistentVolume{}, &declaration{"azureRwxPv2", []string{gateAzure}}, gateAzure, notTrial, gateAzure, "azureRwxPv2", disabled, 0},
		{itemController, &corev1.PersistentVolume{}, &declaration{types.FeatureModule, nil}, gateAws, trial, gateNone, types.FeatureModule, started, 1},
		{itemIndexer, &cloudresourcesv1beta1.WafPolicy{}, nil, gateAws, notTrial, gateAws, types.FeatureWAF, started, 1},
		{itemIndexer, &cloudresourcesv1beta1.WafPolicy{}, nil, gateAws, notTrial, gateNone, types.FeatureWAF, disabled, 0},
		{itemIndexer, &cloudresourcesv1beta1.GcpNfsVolume{}, nil, gateAws, notTrial, gateAws, types.FeatureNfs, notSupported, 0},
		{itemIndexer, &corev1.ConfigMap{}, nil, gateAws, notTrial, gateAws, types.FeatureUnknown, disabled, 0},
		{itemIndexer, &cloudresourcesv1beta1.IpRange{}, nil, gateAws, trial, gateAws, types.FeaturePrerequisite, disabled, 0},
	}

	for _, data := range testData {
		reg := registry.New(commonscheme.SkrScheme)
		title := data.kind + " " + string(data.feature) + " runner " + data.runner + " on " + data.on
		t.Run(title, func(t *testing.T) {
			if data.kind == itemController {
				registerController(t, reg, data.obj, data.declared)
			} else {
				registerIndexer(reg, data.obj)
			}
			ctx := gateCtx(data.trial)
			runner := &skrRunner{registry: reg, gate: newTestFeatureGate(onFor(data.on))}
			status := NewSkrStatus(ctx)
			starter := &recordingStarter{}

			var err error
			if data.kind == itemController {
				err = runner.startControllers(ctx, status, commonscheme.SkrScheme, providerOption(data.runner), starter)
			} else {
				err = runner.startIndexers(ctx, status, commonscheme.SkrScheme, providerOption(data.runner), starter)
			}

			require.NoError(t, err)
			require.Len(t, status.handles, 1)
			assert.Equal(t, data.kind, status.handles[0].title)
			assert.Equal(t, string(data.feature), status.handles[0].feature)
			assert.Equal(t, data.outcomes, status.handles[0].outcomes)
			assert.Equal(t, data.starts, starter.setUpCalls+starter.indexCalls)
			started := append(slices.Clone(starter.setUp), starter.indexed...)
			if data.starts == 0 {
				assert.Empty(t, started)
			} else {
				assert.Equal(t, []client.Object{data.obj}, started)
			}
		})
	}
}

func TestRunnerRecordsAndReturnsFailingStart(t *testing.T) {
	boom := errors.New("boom")
	testData := []struct {
		kind   string
		prefix string
	}{
		{itemController, "setup with manager error for *v1beta1.WafPolicy: "},
		{itemIndexer, "index field error for *v1beta1.WafPolicy: "},
	}

	for _, data := range testData {
		t.Run(data.kind, func(t *testing.T) {
			ctx := gateCtx(false)
			reg := registry.New(commonscheme.SkrScheme)
			var runner = &skrRunner{registry: reg, gate: newTestFeatureGate(onFor(gateAws))}
			status := NewSkrStatus(ctx)
			starter := &recordingStarter{indexErr: boom, setUpErr: boom}

			var err error
			if data.kind == itemController {
				registerController(t, reg, &cloudresourcesv1beta1.WafPolicy{}, nil)
				registerController(t, reg, &cloudresourcesv1beta1.WafPolicy{}, nil)
				err = runner.startControllers(ctx, status, commonscheme.SkrScheme, providerOption(gateAws), starter)
			} else {
				registerIndexer(reg, &cloudresourcesv1beta1.WafPolicy{})
				registerIndexer(reg, &cloudresourcesv1beta1.WafPolicy{})
				err = runner.startIndexers(ctx, status, commonscheme.SkrScheme, providerOption(gateAws), starter)
			}

			require.ErrorIs(t, err, boom)
			assert.EqualError(t, err, data.prefix+"boom")
			require.Len(t, status.handles, 1, "the loop stops at the first failure")
			assert.Equal(t, []string{"FeatureEnabled: true", "Starting", "Error: boom"}, status.handles[0].outcomes)
		})
	}
}

func TestRunnerNamesABuilderWithoutForObjectInAFailingStart(t *testing.T) {
	reg := registry.New(commonscheme.SkrScheme)
	registerController(t, reg, nil, &declaration{types.FeatureModule, nil})
	runner := &skrRunner{registry: reg, gate: newTestFeatureGate(onFor(gateAws))}
	starter := &recordingStarter{setUpErr: errors.New("boom")}

	err := runner.startControllers(gateCtx(false), NewSkrStatus(context.Background()), commonscheme.SkrScheme, providerOption(gateAws), starter)

	assert.EqualError(t, err, "setup with manager error for <none>: boom")
}

type failingFieldIndexer struct{ err error }

func (f failingFieldIndexer) IndexField(context.Context, client.Object, string, client.IndexerFunc) error {
	return f.err
}

// failingIndexerManager is the part of an SkrManager that Run touches before and while starting indexers.
type failingIndexerManager struct {
	skrmanager.SkrManager
	err error
}

func (m *failingIndexerManager) GetLogger() logr.Logger     { return logr.Discard() }
func (m *failingIndexerManager) GetScheme() *runtime.Scheme { return commonscheme.SkrScheme }
func (m *failingIndexerManager) KymaRef() klog.ObjectRef    { return klog.KRef("kcp-system", "kyma") }
func (m *failingIndexerManager) IgnoreWatchErrors(bool)     {}
func (m *failingIndexerManager) GetFieldIndexer() client.FieldIndexer {
	return failingFieldIndexer{m.err}
}

type countingStatusSaver struct{ saved []*SkrStatus }

func (s *countingStatusSaver) Save(_ context.Context, status *SkrStatus) error {
	s.saved = append(s.saved, status)
	return nil
}

func TestRunSavesStatusWhenStartFails(t *testing.T) {
	boom := errors.New("boom")
	reg := registry.New(commonscheme.SkrScheme)
	registerIndexer(reg, &cloudresourcesv1beta1.WafPolicy{})
	saver := &countingStatusSaver{}
	runner := NewSkrRunner(reg, nil, saver, "kyma", newAllOnGate())

	err := runner.Run(gateCtx(false), &failingIndexerManager{err: boom}, WithoutProvider())

	require.ErrorIs(t, err, boom)
	require.Len(t, saver.saved, 1)
	require.Len(t, saver.saved[0].handles, 1)
	assert.Equal(t, []string{"FeatureEnabled: true", "Starting", "Error: boom"}, saver.saved[0].handles[0].outcomes)
}

func TestRunnerHandsItsGateToTheInstallerItBuilds(t *testing.T) {
	gate := newTestFeatureGate(allOn)
	runner := &skrRunner{gate: gate, skrProvidersPath: "/some/providers"}
	status := NewSkrStatus(context.Background())

	i := runner.newInstaller(status, logr.Discard())

	assert.Same(t, gate, i.gate)
	assert.Equal(t, "/some/providers", i.skrProvidersPath)
	assert.Same(t, status, i.skrStatus)
	assert.Equal(t, installerSettleDelay, i.settleDelay)
}

func TestNoopStatusSaverRunnersEachBuildTheirOwnGate(t *testing.T) {
	reg := registry.New(commonscheme.SkrScheme)

	first := NewSkrRunnerWithNoopStatusSaver(reg, nil, "kyma").(*skrRunner)
	second := NewSkrRunnerWithNoopStatusSaver(reg, nil, "kyma").(*skrRunner)

	require.NotNil(t, first.gate)
	assert.NotSame(t, first.gate, second.gate)
}
