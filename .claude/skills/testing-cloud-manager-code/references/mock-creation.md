# Cloud Provider Mock Creation

## Overview

Each provider has its own mock structure under `pkg/kcp/provider/<provider>/mock/`. They are **not** interchangeable — each provider has a different architecture. Below is what each looks like; extend the relevant one when adding a new resource.

Accessed via `infra` in tests:
- `infra.GcpMock()` — GCP old mock (pkg/kcp/provider/gcp/mock/)
- `infra.GcpMock2()` — GCP new mock (pkg/kcp/provider/gcp/mock2/) — use for new resources
- `infra.AwsMock()` — AWS mock (pkg/kcp/provider/aws/mock/)
- `infra.AzureMock()` — Azure mock (pkg/kcp/provider/azure/mock/)
- `infra.SapMock()` — SAP/OpenStack mock (pkg/kcp/provider/sap/mock/)
- `infra.AlicloudMock()` — Alicloud mock (pkg/kcp/provider/alicloud/mock/)

---

## GCP mock2 — New Pattern (pkg/kcp/provider/gcp/mock2/)

**Use this for all new GCP resources.** The `Server` manages isolated subscriptions; each test scenario creates one.

### Architecture

```
pkg/kcp/provider/gcp/mock2/
├── types.go                   # Server, Store, Clients, Providers, Configs interfaces
├── server.go                  # Server implementation, NewSubscription/GetSubscription/DeleteSubscription
├── store.go                   # Store implementation (per-subscription state)
├── storeFilestore.go          # Filestore client impl (per subscription)
├── storeRedisCluster.go       # RedisCluster client impl
├── storeNetworks.go           # VPC network client impl
└── ...                        # one file per resource type
```

### Key interfaces

```go
type Server interface {
    Providers                     // provider factory methods for reconciler wiring
    NewSubscription(prefix string) Store
    GetSubscription(projectId string) Store   // used internally by providers
    DeleteSubscription(projectId string)
}

type Store interface {
    ProjectId() string
    Delete()           // shortcut for DeleteSubscription(this.ProjectId())
    Clients            // direct client calls (GCP API methods)
    Configs            // test control: set states, resolve operations, inject errors
}
```

### Adding a new resource to mock2

**1. Add to Clients interface (types.go)**

```go
type Clients interface {
    // existing...
    gcpclient.MyNewResourceClient
}
```

**2. Add a Configs interface for test control (types.go)**

```go
type MyNewResourceConfig interface {
    // Methods that tests call to control mock behavior
    SetMyResourceState(id string, state string)
    GetMyResourceByName(name string) *mypb.Resource
    ResolveMyOperation(ctx context.Context, opName string) error
}

type Configs interface {
    // existing...
    MyNewResourceConfig
}
```

**3. Create storeMyResource.go** — implement both `gcpclient.MyNewResourceClient` (real API methods) and `MyNewResourceConfig` (test-control methods) on the `store` struct. Add a `myResources *FilterableList[*mypb.Resource]` field to `store` and initialise it in `newStore()` (`store.go`). All methods share the store mutex `s.m`. See `storeRedisCluster.go` for a complete example:

```go
// storeMyResource.go
package mock2

// Client method — called by reconciler
func (s *store) CreateMyResource(ctx context.Context, req *mypb.CreateRequest, _ ...gax.CallOption) (gcpclient.ResultOperation[*mypb.Resource], error) {
    s.m.Lock()
    defer s.m.Unlock()
    if util.IsContextDone(ctx) {
        return nil, ctx.Err()
    }

    // validate, build r with State CREATING, then:
    s.myResources.Add(r, name)

    opName := s.newLongRunningOperationName()
    b := NewOperationLongRunningBuilder(opName.String(), name)
    // set the operation metadata for the resource type on b
    s.longRunningOperations.Add(b, opName)
    return NewResultOperation[*mypb.Resource](b.GetOperationPB()), nil
}

// Config method — called by tests
func (s *store) SetMyResourceState(id string, state string) {
    s.m.Lock()
    defer s.m.Unlock()
    // find the item in s.myResources and set its state
}
```

**4. Add a Provider factory to types.go + server.go**

```go
// types.go
type Providers interface {
    // existing...
    MyNewResourceProvider() gcpclient.GcpClientProvider[mypb.MyNewResourceClient]
}

// server.go — provider returns client from the subscription's Store
// (gcpclient.GcpClientProvider[T] is func(projectId string) T)
func (s *server) MyNewResourceProvider() gcpclient.GcpClientProvider[mypb.MyNewResourceClient] {
    return func(projectId string) mypb.MyNewResourceClient {
        return s.GetSubscription(projectId)
    }
}
```

---

## GCP mock (old pattern) — pkg/kcp/provider/gcp/mock/

Used for older resources (VpcPeering, ServiceUsage, ExposedData). Flat global state — no subscriptions. State is mutated globally:

```go
infra.GcpMock().SetMockVpcPeeringLifeCycleState(project, vpc, pb.NetworkPeering_ACTIVE)
infra.GcpMock().GetMockVpcPeering(project, vpc)
```

When adding to this mock: follow the existing dual-interface pattern in `vpcPeeringStore.go`. Each store implements a client interface (for reconcilers) and a `*MockClientUtils`/config interface (for tests), both aggregated in `Server` via `type.go`.

---

## AWS mock — pkg/kcp/provider/aws/mock/

AWS uses an **Account + Region** model. Each test scenario creates an account:

```go
awsAccount := infra.AwsMock().NewAccount()
defer awsAccount.Delete()

// Account exposes: AccountId(), Credentials(), Region(region) and the STS/Scope/Subscription clients.
// awsAccount.Region("eu-west-1") returns an AccountRegion with all other client methods and test config.
Eventually(CreateScopeAws).
    WithArguments(infra.Ctx(), infra, scope, awsAccount.AccountId(), ...).
    Should(Succeed())
```

Structure:
```go
type Server interface {
    Providers
    NewAccount() Account
    GetAccount(accountId string) Account
    Login(key, secret string) (Account, error)
}

type Account interface {
    StsClient
    ScopeClient
    SubscriptionClient
    AccountId() string
    Credentials() AccountCredential
    Delete()
    Region(region string) AccountRegion
}

type AccountRegion interface {
    Clients   // all other AWS client methods
    Configs   // test control: VpcConfig, NfsConfig, AwsElastiCacheMockUtils, etc.
    Region() string
}
```

Adding a new AWS resource: add client interface to `Clients`, add config interface to `Configs`, implement on the account-region store, add a `SkrClientProvider` method to `Providers`.

---

## SAP/OpenStack mock — pkg/kcp/provider/sap/mock/

SAP uses a **Project** model. Each test scenario creates a project with randomized credentials. Most tests do not delete it (isolation comes from the unique random credentials); `defer sapMock.Delete()` is available.

```go
sapMock := infra.SapMock().NewProject()
// sapMock.DomainName(), sapMock.ProjectName(), sapMock.RegionName() — random per call
// sapMock.ProviderParams() — convenience wrapper for all three

Eventually(CreateScopeOpenStack).
    WithArguments(infra.Ctx(), infra, scope, sapMock.ProviderParams(), WithName(name)).
    Should(Succeed())
```

Structure:
```go
type Server interface {
    Providers                                        // provider factory methods
    NewProject() Project                             // creates isolated project
    GetProject(domainName, project, region string) Project
    DeleteProject(p Project)
}

type Project interface {
    DomainName() string
    ProjectName() string
    RegionName() string
    ProviderParams() sapclient.ProviderParams        // all three in one struct
    Delete()
    Clients                                          // OpenStack client methods (Network, Subnet, Router, Share, Snapshot, Port)
    Config                                           // NfsConfig: AddNetwork, AddRouter, SetShareStatus, SetSnapshotStatus, DeleteNetworkWithSubnets
}
```

Test-control methods (`Config`):
```go
// Pre-seed infra that the reconciler expects to find
sapMock.AddNetwork(networkId, networkName)
sapMock.AddRouter(routerId, routerName, "10.0.0.1")
sapMock.SetShareStatus(shareId, "available")
sapMock.SetSnapshotStatus(snapshotId, "available")
```

Direct client calls work too (sapMock implements full Clients interface):
```go
subnet, err := sapMock.GetSubnetByName(infra.Ctx(), vpcId, subnetName)
arr, err := sapMock.ListRouterSubnetInterfaces(infra.Ctx(), routerId)
net, err := sapMock.GetNetwork(infra.Ctx(), networkId)
```

**Key differences from GCP/AWS:**
- Not-found: `sapmeta.NewNotFoundError("...")` and `gophercloud.ErrUnexpectedResponseCode{Actual: http.StatusNotFound}`
- Context cancel: `util.IsContextDone(ctx)` (not `isContextCanceled`)
- All client methods add `time.Sleep(time.Millisecond)` to simulate OpenStack latency
- No async operations — calls are synchronous (no operation IDs)

Adding a new SAP resource: add client interface to `Clients` in `types.go`, add test-control methods to a new `MyResourceConfig` interface under `Config`, implement both on `mainStore` in a new `mainStoreMyResource.go` file, add provider method to `Providers`.

---

## Azure mock — pkg/kcp/provider/azure/mock/

Azure uses a **tenant/subscription** model with many store types per subscription.

```go
type Server interface {
    Providers
    MockConfigs(subscription, tenant string) TenantSubscription
    NewSubscription() TenantSubscription
    DeleteSubscription(sub TenantSubscription)
}
// TenantSubscription = Clients + Configs (NetworkConfig, RedisConfig, ...) + TenantId(), SubscriptionId(), Delete()
```

Example pattern from tests (subscription from the Scope):
```go
azureMock := infra.AzureMock().MockConfigs(scope.Spec.Scope.Azure.SubscriptionId, scope.Spec.Scope.Azure.TenantId)
err := azureMock.AzureSetRedisInstanceState(infra.Ctx(), resourceGroupName, name, armredis.ProvisioningStateSucceeded)
```

Providers are injected into reconcilers:
```go
infra.AzureMock().RedisClientProvider()
infra.AzureMock().VpcPeeringProvider()
```

Adding a new Azure resource: add a store interface to the type list in `type.go`, implement it on the tenant subscription store, add provider method.

---

## Checklist (mock2 additions)

- [ ] New `Clients` entry in `types.go`
- [ ] New `Configs` interface in `types.go` with test-control methods
- [ ] `storeMyResource.go` implements both client and config methods on `store`
- [ ] All client methods check `util.IsContextDone(ctx)` and return `ctx.Err()` if true
- [ ] Create → resource in transitional state (CREATING, not READY/ACTIVE)
- [ ] Operations returned as `*longrunningpb.Operation` with non-empty `Name`
- [ ] `ResolveMyOperation` marks operation `Done=true` and transitions resource to final state
- [ ] Provider factory in `server.go` returns the `store` via `GetSubscription(projectId)`
- [ ] Provider method added to `Providers` interface in `types.go`
- [ ] Mock store initialized in `store.go` `newStore()` constructor
