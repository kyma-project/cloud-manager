package manager

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/cluster"
	"sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/conversion"
)

var _ SkrManager = &skrManager{}

type SkrManager interface {
	manager.Manager
	KymaRef() klog.ObjectRef
	IgnoreWatchErrors(bool)
}

func New(cfg *rest.Config, skrScheme *runtime.Scheme, kymaRef klog.ObjectRef, logger logr.Logger) (SkrManager, error) {
	result := &skrManager{
		kymaRef: kymaRef,
		logger:  logger,
	}
	cls, err := cluster.New(cfg, func(clusterOptions *cluster.Options) {
		clusterOptions.Scheme = skrScheme
		clusterOptions.Logger = logger
		clusterOptions.Client = client.Options{
			Cache: &client.CacheOptions{
				Unstructured: true,
			},
		}
		clusterOptions.Cache.DefaultWatchErrorHandler = func(ctx context.Context, r *cache.Reflector, err error) {
			if errors.Is(err, context.DeadlineExceeded) {
				return
			}
			if errors.Is(err, context.Canceled) {
				return
			}
			if result.ignoreWatchErrors {
				return
			}
			cache.DefaultWatchErrorHandler(ctx, r, err)
		}
	})
	if err != nil {
		return nil, err
	}
	result.Cluster = cls
	return result, nil
}

type skrManager struct {
	cluster.Cluster

	kymaRef     klog.ObjectRef
	logger      logr.Logger
	controllers []manager.Runnable

	ignoreWatchErrors bool

	mu      sync.Mutex
	wg      sync.WaitGroup
	started bool
	ctx     context.Context
}

func (m *skrManager) IgnoreWatchErrors(v bool) {
	m.ignoreWatchErrors = v
}

func (m *skrManager) KymaRef() klog.ObjectRef {
	return m.kymaRef
}

func (m *skrManager) Start(ctx context.Context) error {
	//m.logger.Info("SkrManager starting")
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return errors.New("skr manager already started")
	}
	m.ctx = ctx
	m.started = true
	m.controllers = append(m.controllers, m.Cluster)
	controllers := make([]manager.Runnable, len(m.controllers))
	copy(controllers, m.controllers)
	m.mu.Unlock()

	for _, r := range controllers {
		rr := r
		m.wg.Go(func() {
			err := rr.Start(ctx)
			if err != nil {
				logger := m.logger
				if ctrl, ok := rr.(controller.Controller); ok {
					logger = ctrl.GetLogger()
				}
				logger.Error(err, "error starting controller")
				return
			}
		})
	}

	<-ctx.Done()
	m.wg.Wait()
	//m.logger.Info("SkrManager stopped")

	return nil
}

func (m *skrManager) Add(runnable manager.Runnable) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.controllers = append(m.controllers, runnable)
	if m.started {
		ctx := m.ctx
		m.wg.Go(func() {
			if err := runnable.Start(ctx); err != nil {
				m.logger.Error(err, "error starting late-added runnable")
			}
		})
	}
	return nil
}

func (m *skrManager) Elected() <-chan struct{} {
	//TODO implement me
	panic("implement me")
}

func (m *skrManager) AddMetricsServerExtraHandler(path string, handler http.Handler) error {
	//TODO implement me
	panic("implement me")
}

func (m *skrManager) AddHealthzCheck(name string, check healthz.Checker) error {
	//TODO implement me
	panic("implement me")
}

func (m *skrManager) AddReadyzCheck(name string, check healthz.Checker) error {
	//TODO implement me
	panic("implement me")
}

func (m *skrManager) GetWebhookServer() webhook.Server {
	//TODO implement me
	panic("implement me")
}

func (m *skrManager) GetConverterRegistry() conversion.Registry {
	panic("implement me")
}

func (m *skrManager) GetLogger() logr.Logger {
	return m.logger
}

func (m *skrManager) GetControllerOptions() config.Controller {
	result := config.Controller{
		GroupKindConcurrency:    nil,
		MaxConcurrentReconciles: 1,
		CacheSyncTimeout:        0,
		RecoverPanic:            nil,
		NeedLeaderElection:      nil,
		SkipNameValidation:      new(true),
	}
	return result
}
