package looper

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/go-logr/logr"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	"github.com/kyma-project/cloud-manager/pkg/feature"
	"github.com/kyma-project/cloud-manager/pkg/metrics"
	scopeprovider "github.com/kyma-project/cloud-manager/pkg/skr/common/scope/provider"
	skrruntimeconfig "github.com/kyma-project/cloud-manager/pkg/skr/runtime/config"
	skrmanager "github.com/kyma-project/cloud-manager/pkg/skr/runtime/manager"
	reconcile2 "github.com/kyma-project/cloud-manager/pkg/skr/runtime/reconcile"
	"github.com/kyma-project/cloud-manager/pkg/skr/runtime/registry"
	"github.com/kyma-project/cloud-manager/pkg/util"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/cluster"
)

type RunOptions struct {
	timeout           time.Duration
	checkSkrReadiness bool
	provider          *cloudcontrolv1beta1.ProviderType
}

type RunOption = func(options *RunOptions)

func WithoutProvider() RunOption {
	return func(options *RunOptions) {
		options.provider = nil
	}
}

func WithProvider(provider cloudcontrolv1beta1.ProviderType) RunOption {
	return func(options *RunOptions) {
		options.checkSkrReadiness = true
		options.provider = &provider
	}
}

func WithTimeout(timeout time.Duration) RunOption {
	return func(options *RunOptions) {
		options.timeout = timeout
	}
}

type SkrRunner interface {
	// ScopeProvider returns used ScopeProvider when started. Before that it's nil
	ScopeProvider() scopeprovider.ScopeProviderRegistry

	// Run starts the runner. Once run the ScopeProvider() is available
	Run(ctx context.Context, skrManager skrmanager.SkrManager, opts ...RunOption) error
}

func NewSkrRunnerWithNoopStatusSaver(reg registry.SkrRegistry, kcpCluster cluster.Cluster, kymaName string) SkrRunner {
	return NewSkrRunner(reg, kcpCluster, NewNoopStatusSaver(), kymaName, newProductionFeatureGate())
}

// NewSkrRunner returns a runner that gates its items with gate, which must be non-nil.
func NewSkrRunner(reg registry.SkrRegistry, kcpCluster cluster.Cluster, skrStatusSaver SkrStatusSaver, kymaName string, gate FeatureGate) SkrRunner {
	return &skrRunner{
		kcpCluster:     kcpCluster,
		registry:       reg,
		skrStatusSaver: skrStatusSaver,
		kymaName:       kymaName,
		gate:           gate,

		skrProvidersPath: skrruntimeconfig.SkrRuntimeConfig.ProvidersDir,
	}
}

type skrRunner struct {
	kcpCluster     cluster.Cluster
	registry       registry.SkrRegistry
	skrStatusSaver SkrStatusSaver
	kymaName       string
	gate           FeatureGate

	skrProvidersPath string

	scopeProvider scopeprovider.ScopeProviderRegistry

	runOnce sync.Once
	started bool
	stopped bool
}

// itemStarter starts the indexers and controllers the runner has decided to start.
type itemStarter interface {
	IndexField(ctx context.Context, indexer registry.SkrIndexer) error
	SetupWithManager(b registry.Builder) error
}

type managerItemStarter struct {
	skrManager skrmanager.SkrManager
	args       reconcile2.ReconcilerArguments
}

func (s *managerItemStarter) IndexField(ctx context.Context, indexer registry.SkrIndexer) error {
	return indexer.IndexField(ctx, s.skrManager.GetFieldIndexer())
}

func (s *managerItemStarter) SetupWithManager(b registry.Builder) error {
	return b.SetupWithManager(s.skrManager, s.args)
}

func (r *skrRunner) newInstaller(skrStatus *SkrStatus, logger logr.Logger) *installer {
	return &installer{
		skrStatus:        skrStatus,
		skrProvidersPath: r.skrProvidersPath,
		logger:           logger,
		gate:             r.gate,
		settleDelay:      installerSettleDelay,
	}
}

func (r *skrRunner) ScopeProvider() scopeprovider.ScopeProviderRegistry {
	return r.scopeProvider
}

func (r *skrRunner) Run(ctx context.Context, skrManager skrmanager.SkrManager, opts ...RunOption) (err error) {
	if r.started {
		return errors.New("already started")
	}
	logger := skrManager.GetLogger()
	logger = feature.DecorateLogger(ctx, logger)
	//logger.Info("SKR Runner running")
	options := &RunOptions{}
	for _, o := range opts {
		o(options)
	}

	r.runOnce.Do(func() {
		r.started = true

		skrStatus := NewSkrStatus(ctx)

		defer func() {
			r.stopped = true
			r.saveSkrStatus(ctx, skrStatus, logger)
		}()

		tReadiness := time.Now()
		if options.checkSkrReadiness {
			chkr := &checker{logger: logger}
			if !chkr.IsReady(ctx, skrManager) {
				metrics.SkrLooperConnectPhaseSeconds.WithLabelValues("skr_readiness", r.kymaName, strconv.FormatBool(ctx.Err() != nil)).Observe(time.Since(tReadiness).Seconds())
				logger.Info("SKR cluster is not ready")
				skrStatus.NotReady()
				return
			}
		}
		metrics.SkrLooperConnectPhaseSeconds.WithLabelValues("skr_readiness", r.kymaName, strconv.FormatBool(ctx.Err() != nil)).Observe(time.Since(tReadiness).Seconds())

		tInstaller := time.Now()
		if options.provider != nil {
			//logger.Info(fmt.Sprintf("This SKR cluster is started with provider option %s", ptr.Deref(options.provider, "")))
			instlr := r.newInstaller(skrStatus, logger)
			err = instlr.Handle(ctx, string(ptr.Deref(options.provider, "")), ToCluster(skrManager))
			if err != nil {
				metrics.SkrLooperConnectPhaseSeconds.WithLabelValues("installer", r.kymaName, strconv.FormatBool(ctx.Err() != nil)).Observe(time.Since(tInstaller).Seconds())
				err = fmt.Errorf("installer error: %w", err)
				if util.IgnoreContextCanceledAndDeadlineExceeded(err) != nil {
					logger.
						WithValues("optionsProvider", ptr.Deref(options.provider, "")).
						Error(err, "Error installing dependencies")
				}
				return
			}
		}
		metrics.SkrLooperConnectPhaseSeconds.WithLabelValues("installer", r.kymaName, strconv.FormatBool(ctx.Err() != nil)).Observe(time.Since(tInstaller).Seconds())

		tPreStart := time.Now()
		r.scopeProvider = scopeprovider.New().
			Add(scopeprovider.Always(skrManager.KymaRef().Namespace, skrManager.KymaRef().Name))

		rArgs := reconcile2.ReconcilerArguments{
			ScopeProvider: r.scopeProvider,
			KcpCluster:    r.kcpCluster,
			SkrCluster:    skrManager,
			Provider:      options.provider,

			IgnoreWatchErrors: skrManager.IgnoreWatchErrors,
		}

		starter := &managerItemStarter{skrManager: skrManager, args: rArgs}

		if err = r.startIndexers(ctx, skrStatus, skrManager.GetScheme(), options.provider, starter); err != nil {
			return
		}

		if err = r.startControllers(ctx, skrStatus, skrManager.GetScheme(), options.provider, starter); err != nil {
			return
		}

		skrStatus.Connected()

		// this is a happy path saving, all other places are covered with the called form defer
		// we want to save skrStatus here before manager is started and waited to timeout
		// since it tracks its save status with IsSaved, after this call to save when defer is
		// executed it will not save it again
		r.saveSkrStatus(ctx, skrStatus, logger)

		metrics.SkrLooperConnectPhaseSeconds.WithLabelValues("pre_start", r.kymaName, strconv.FormatBool(ctx.Err() != nil)).Observe(time.Since(tPreStart).Seconds())

		if options.timeout == 0 {
			options.timeout = time.Minute
		}
		timeoutCtx, cancelInternal := context.WithTimeout(ctx, options.timeout)
		var cancelOnce sync.Once
		cancel := func() {
			cancelOnce.Do(cancelInternal)
		}
		defer cancel()

		tStart := time.Now()
		err = skrManager.Start(timeoutCtx)
		metrics.SkrLooperConnectPhaseSeconds.WithLabelValues("start", r.kymaName, strconv.FormatBool(timeoutCtx.Err() != nil)).Observe(time.Since(tStart).Seconds())
		if err != nil {
			skrManager.GetLogger().Error(err, "error starting SKR manager")
		}
	})
	return
}

// recordGateDecision records the gate's decision on the handle and tells whether the item is to be started.
func (r *skrRunner) recordGateDecision(ctx context.Context, handle *KindHandle, binding FeatureBinding, provider string) bool {
	outcome, _ := r.gate.Decide(ctx, binding, provider)
	switch outcome {
	case FeatureGateNotSupportedByProvider:
		handle.NotSupportedByProvider()
		return false
	case FeatureGateEnabled:
		handle.RecordFeatureDecision(true)
		return true
	}
	handle.RecordFeatureDecision(false)
	return false
}

func (r *skrRunner) startIndexers(ctx context.Context, skrStatus *SkrStatus, scheme *runtime.Scheme, provider *cloudcontrolv1beta1.ProviderType, starter itemStarter) error {
	providerName := string(ptr.Deref(provider, ""))
	for _, indexer := range r.registry.Indexers() {
		binding := BindingForObject(BindingKindIndexer, indexer.Obj(), scheme)
		ctx := feature.ContextBuilderFromCtx(ctx).
			Provider(providerName).
			KindsFromObject(indexer.Obj(), scheme).
			Feature(binding.Feature).
			Build(ctx)

		handle := skrStatus.Handle(ctx, string(binding.Kind))
		handle.WithObj(indexer.Obj())

		if !r.recordGateDecision(ctx, handle, binding, providerName) {
			continue
		}
		handle.Starting()
		if err := starter.IndexField(ctx, indexer); err != nil {
			handle.Error(err)
			return fmt.Errorf("index field error for %s: %w", binding.Subject, err)
		}
	}
	return nil
}

func (r *skrRunner) startControllers(ctx context.Context, skrStatus *SkrStatus, scheme *runtime.Scheme, provider *cloudcontrolv1beta1.ProviderType, starter itemStarter) error {
	providerName := string(ptr.Deref(provider, ""))
	for _, b := range r.registry.Builders() {
		binding := BindingForBuilder(b, scheme)
		cb := feature.ContextBuilderFromCtx(ctx).
			Provider(providerName).
			Feature(binding.Feature)
		if b.GetForObj() != nil {
			cb = cb.KindsFromObject(b.GetForObj(), scheme)
		}
		ctx := cb.Build(ctx)

		handle := skrStatus.Handle(ctx, string(binding.Kind))

		if !r.recordGateDecision(ctx, handle, binding, providerName) {
			continue
		}
		handle.Starting()
		if err := starter.SetupWithManager(b); err != nil {
			handle.Error(err)
			return fmt.Errorf("setup with manager error for %s: %w", binding.Subject, err)
		}
	}
	return nil
}

func (r *skrRunner) saveSkrStatus(ctx context.Context, skrStatus *SkrStatus, logger logr.Logger) {
	// save it only once
	if skrStatus.IsSaved {
		return
	}

	err := r.skrStatusSaver.Save(ctx, skrStatus)
	if util.IgnoreContextCanceledAndDeadlineExceeded(err) != nil {
		if !apierrors.IsTimeout(err) {
			logger.Error(err, "error saving SKR status")
		}
	}
	if err == nil {
		skrStatus.IsSaved = true
	}
}
