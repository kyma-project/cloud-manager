package looper

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	cloudcontrolv1beta1 "github.com/kyma-project/cloud-manager/api/cloud-control/v1beta1"
	commonscheme "github.com/kyma-project/cloud-manager/pkg/common/scheme"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	sigsyaml "sigs.k8s.io/yaml"
)

func TestInstaller(t *testing.T) {

	prepare := func(ctx context.Context) (*SkrStatus, *installer, *runtime.Scheme, Cluster) {
		skrStatus := NewSkrStatus(ctx)
		instlr := &installer{
			skrStatus:        skrStatus,
			skrProvidersPath: "../../../../config/dist/skr/crd/bases/providers",
			logger:           logr.Discard(),
			gate:             newAllOnGate(),
			settleDelay:      0,
		}

		clnt := fake.NewFakeClient()
		clstr := NewCluster(commonscheme.SkrScheme, clnt, clnt)

		return skrStatus, instlr, commonscheme.SkrScheme, clstr
	}

	run := func(ctx context.Context, t *testing.T, provider cloudcontrolv1beta1.ProviderType, testCases []SkrStatusTestCase) {
		skrStatus, instlr, _, clstr := prepare(ctx)
		assert.NoError(t, instlr.Handle(ctx, string(provider), clstr))

		checker := NewSkrStatusChecker(skrStatus).InstallerManifest()
		checker.CheckAll(t, testCases)

		uncheker := checker.Unchecked()
		assert.Equal(t, 0, uncheker.Len(), "Unchecked handles:\n this manifest was installed but test didnt assert them:"+uncheker.String())
	}

	t.Run("aws", func(t *testing.T) {
		run(context.Background(), t, cloudcontrolv1beta1.ProviderAws, []SkrStatusTestCase{
			{"awsnfsbackupschedule.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"awsnfsvolumebackup.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"awsnfsvolumerestore.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"awsnfsvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfs"},
			{"awsrediscluster.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
			{"awsredisinstance.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "redis"},
			{"awsvpcpeering.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "peering"},
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
			{"wafpolicy.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "waf"},
			{"certificate.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "certificate"},

			{"awsnfsbackupschedule.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"awsnfsvolumebackup.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"awsnfsvolumerestore.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"awsnfsvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfs"},
			{"awsrediscluster.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
			{"awsredisinstance.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "redis"},
			{"awsvpcpeering.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "peering"},
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
			{"wafpolicy.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "waf"},
			{"certificate.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "certificate"},
		})
	})

	t.Run("azure", func(t *testing.T) {
		run(context.Background(), t, cloudcontrolv1beta1.ProviderAzure, []SkrStatusTestCase{
			{"azurerwxbackupschedule.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"azurerwxvolumebackup.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"azurerwxvolumerestore.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			//{"azurerwxvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, ""},
			{"azurerediscluster.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
			{"azureredisinstance.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "redis"},
			{"azuremanagedredis.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "azureManagedRedis"},
			{"azurevpcpeering.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "peering"},
			{"azurevpcdnslink.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "vpcdnslink"},
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},

			{"azurerwxbackupschedule.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			//{"azurerwxvolumebackup.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, ""},
			{"azurerwxvolumerestore.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			//{"azurerwxvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, ""},
			{"azurerediscluster.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
			{"azureredisinstance.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "redis"},
			//{"azuremanagedredis.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, ""},
			{"azurevpcpeering.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "peering"},
			{"azurevpcdnslink.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "vpcdnslink"},
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
		})
	})

	t.Run("gcp", func(t *testing.T) {
		run(context.Background(), t, cloudcontrolv1beta1.ProviderGCP, []SkrStatusTestCase{
			{"gcpnfsbackupschedule.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"gcpnfsvolumebackup.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"gcpnfsvolumebackupdiscovery.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"gcpnfsvolumerestore.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"gcpnfsvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfs"},
			{"gcprediscluster.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
			{"gcpredisinstance.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "redis"},
			{"gcpvpcpeering.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "peering"},
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
			{"gcpsubnet.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},

			{"gcpnfsbackupschedule.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"gcpnfsvolumebackup.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			// {"gcpnfsvolumebackupdiscovery.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, ""},
			{"gcpnfsvolumerestore.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"gcpnfsvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfs"},
			{"gcprediscluster.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
			{"gcpredisinstance.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "redis"},
			{"gcpsubnet.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
			{"gcpvpcpeering.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "peering"},
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
		})
	})

	t.Run("openstack", func(t *testing.T) {
		run(context.Background(), t, cloudcontrolv1beta1.ProviderOpenStack, []SkrStatusTestCase{
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
			{"sapnfsvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfs"},
			{"sapnfsvolumesnapshot.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"sapnfsvolumesnapshotrestore.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"sapnfsvolumesnapshotschedule.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
			{"sapnfsvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfs"},
			{"sapnfsvolumesnapshot.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"sapnfsvolumesnapshotrestore.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
			{"sapnfsvolumesnapshotschedule.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "nfsBackup"},
		})
	})

	t.Run("alicloud", func(t *testing.T) {
		run(context.Background(), t, cloudcontrolv1beta1.ProviderAlicloud, []SkrStatusTestCase{
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
			{"iprange.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "prerequisite"},
			{"alicloudredisinstance.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "redis"},
			{"alicloudrediscluster.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
			{"alicloudnfsvolume.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormCrd, []string{"FeatureEnabled: true", "Creating"}, "nfs"},
			{"alicloudredisinstance.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "redis"},
			{"alicloudrediscluster.cloud-resources.kyma-project.io", true, "InstallerManifest", KindFormBusola, []string{"FeatureEnabled: true", "Creating"}, "rediscluster"},
		})
	})
}

const (
	docVersionAnnotation = "cloud-resources.kyma-project.io/version"
	docDesiredVersion    = "v1"
	docOlderVersion      = "v0"
)

type installerDoc struct {
	apiVersion string
	kind       string
	namespace  string
	name       string
	yaml       string
	subject    string
}

func crdDoc(group, kind, plural string) installerDoc {
	name := plural + "." + group
	return installerDoc{
		apiVersion: "apiextensions.k8s.io/v1",
		kind:       "CustomResourceDefinition",
		name:       name,
		subject:    "apiextensions.k8s.io/v1, Kind=CustomResourceDefinition " + name,
		yaml: fmt.Sprintf(`apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: %s
  annotations:
    %s: %s
spec:
  group: %s
  names:
    kind: %s
    plural: %s
`, name, docVersionAnnotation, docDesiredVersion, group, kind, plural),
	}
}

var (
	wafCrdDoc            = crdDoc("cloud-resources.kyma-project.io", "WafPolicy", "wafpolicies")
	cloudResourcesCrdDoc = crdDoc("cloud-resources.kyma-project.io", "CloudResources", "cloudresources")
	ipRangeCrdDoc        = crdDoc("cloud-resources.kyma-project.io", "IpRange", "ipranges")
	fooCrdDoc            = crdDoc("example.com", "Foo", "foos")

	cloudResourcesBusolaDoc = installerDoc{
		apiVersion: "v1",
		kind:       "ConfigMap",
		namespace:  "kyma-system",
		name:       "cloudresources",
		subject:    "/v1, Kind=ConfigMap cloudresources",
		yaml: fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: cloudresources
  namespace: kyma-system
  labels:
    busola.io/extension: resource
  annotations:
    %s: %s
data:
  general: |
    resource:
      kind: CloudResources
      group: cloud-resources.kyma-project.io
`, docVersionAnnotation, docDesiredVersion),
	}
)

func (d installerDoc) existing(version string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	if err := sigsyaml.Unmarshal([]byte(d.yaml), &u.Object); err != nil {
		panic(err)
	}
	u.SetAnnotations(map[string]string{docVersionAnnotation: version})
	return u
}

func (d installerDoc) storedVersion(t *testing.T, clnt client.Client) (string, bool) {
	t.Helper()
	u := &unstructured.Unstructured{}
	u.SetAPIVersion(d.apiVersion)
	u.SetKind(d.kind)
	err := clnt.Get(context.Background(), client.ObjectKey{Namespace: d.namespace, Name: d.name}, u)
	if apierrors.IsNotFound(err) {
		return "", false
	}
	require.NoError(t, err)
	return u.GetAnnotations()[docVersionAnnotation], true
}

func writeProviderDir(t *testing.T, provider string, docs ...installerDoc) string {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, provider), 0o755))
	var sb strings.Builder
	for _, d := range docs {
		sb.WriteString("---\n" + d.yaml)
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, provider, "docs.yaml"), []byte(sb.String()), 0o600))
	return root
}

func TestInstallerCreatesOnlyEnabledDocumentsButStillUpdatesExistingOnes(t *testing.T) {
	const (
		absent  = "absent"
		older   = "older"
		same    = "same"
		trial   = true
		noTrial = false
	)
	creating := []string{"FeatureEnabled: true", "Creating"}
	disabled := []string{"FeatureEnabled: false"}
	updating := []string{"Updating", "ExistingVersion: " + docOlderVersion, "DesiredVersion: " + docDesiredVersion}
	sameVersion := []string{"AlreadyExistsWithSameVersion", "Version: " + docDesiredVersion}
	notSupported := []string{"NotSupportedByProvider"}

	testData := []struct {
		title    string
		runner   string
		trial    bool
		on       string
		doc      installerDoc
		existing string
		feature  string
		outcomes []string
		// stored is the version in the SKR after the run, empty if the document is not there
		stored  string
		defects []featureGateDefect
	}{
		{"waf off absent", gateAws, noTrial, gateNone, wafCrdDoc, absent, "waf", disabled, "", nil},
		{"waf on absent", gateAws, noTrial, gateAws, wafCrdDoc, absent, "waf", creating, docDesiredVersion, nil},
		{"waf off older", gateAws, noTrial, gateNone, wafCrdDoc, older, "waf", updating, docDesiredVersion, nil},
		{"waf off same", gateAws, noTrial, gateNone, wafCrdDoc, same, "waf", sameVersion, docDesiredVersion, nil},
		{"waf on other provider absent", gateGcp, noTrial, gateGcp, wafCrdDoc, absent, "waf", notSupported, "", nil},
		{"waf on other provider older", gateGcp, noTrial, gateGcp, wafCrdDoc, older, "waf", notSupported, docOlderVersion, nil},
		{"module crd on trial", gateAws, trial, gateNone, cloudResourcesCrdDoc, absent, "module", creating, docDesiredVersion, nil},
		{"module busola on trial", gateAws, trial, gateNone, cloudResourcesBusolaDoc, absent, "module", creating, docDesiredVersion, nil},
		{"prerequisite on trial absent", gateAws, trial, gateAws, ipRangeCrdDoc, absent, "prerequisite", disabled, "", nil},
		{"prerequisite on trial older", gateAws, trial, gateAws, ipRangeCrdDoc, older, "prerequisite", updating, docDesiredVersion, nil},
		{"prerequisite not trial", gateAws, noTrial, gateNone, ipRangeCrdDoc, absent, "prerequisite", creating, docDesiredVersion, nil},
		{"waf without runner provider on", gateNone, noTrial, gateAws, wafCrdDoc, absent, "waf", creating, docDesiredVersion, nil},
		{"waf without runner provider off", gateNone, noTrial, gateNone, wafCrdDoc, absent, "waf", disabled, "", nil},
		{
			"unknown absent", gateAws, noTrial, gateAws, fooCrdDoc, absent, "unknown", disabled, "",
			[]featureGateDefect{{kind: BindingKindInstallerManifest, subject: fooCrdDoc.subject, feature: "unknown", reason: featureGateDefectUnknownFeature}},
		},
		{"unknown older", gateAws, noTrial, gateAws, fooCrdDoc, older, "unknown", updating, docDesiredVersion, nil},
	}

	for _, data := range testData {
		t.Run(data.title, func(t *testing.T) {
			ctx := gateCtx(data.trial)
			gate := newTestFeatureGate(onFor(data.on))
			var objs []client.Object
			if data.existing != absent {
				version := docOlderVersion
				if data.existing == same {
					version = docDesiredVersion
				}
				objs = append(objs, data.doc.existing(version))
			}
			clnt := fake.NewClientBuilder().WithObjects(objs...).Build()
			status := NewSkrStatus(ctx)
			runner := &skrRunner{gate: gate, skrProvidersPath: writeProviderDir(t, data.runner, data.doc)}
			instlr := runner.newInstaller(status, logr.Discard())
			instlr.settleDelay = 0

			require.NoError(t, instlr.Handle(ctx, data.runner, NewCluster(commonscheme.SkrScheme, clnt, clnt)))

			require.Len(t, status.handles, 1)
			assert.Equal(t, data.outcomes, status.handles[0].outcomes)
			assert.Equal(t, data.feature, status.handles[0].feature)
			version, found := data.doc.storedVersion(t, clnt)
			assert.Equal(t, data.stored != "", found)
			assert.Equal(t, data.stored, version)
			assert.Equal(t, data.defects, gate.Defects())
		})
	}
}

// bindingRecorder remembers the bindings the installer asks about.
type bindingRecorder struct {
	FeatureGate
	bindings []FeatureBinding
}

func (r *bindingRecorder) Decide(ctx context.Context, binding FeatureBinding, provider string) (FeatureGateOutcome, string) {
	r.bindings = append(r.bindings, binding)
	return r.FeatureGate.Decide(ctx, binding, provider)
}

func TestShippedInstallerManifestsHaveNoDefects(t *testing.T) {
	const providersPath = "../../../../config/dist/skr/crd/bases/providers"
	entries, err := os.ReadDir(providersPath)
	require.NoError(t, err)

	var dirs int
	for _, en := range entries {
		if !en.IsDir() {
			continue
		}
		dirs++
		provider := en.Name()
		t.Run(provider, func(t *testing.T) {
			ctx := gateCtx(false)
			var defects []featureGateDefect
			inner := newAllOnGate()
			inner.report = func(d featureGateDefect) { defects = append(defects, d) }
			gate := &bindingRecorder{FeatureGate: inner}
			clnt := fake.NewFakeClient()
			status := NewSkrStatus(ctx)
			runner := &skrRunner{gate: gate, skrProvidersPath: providersPath}
			instlr := runner.newInstaller(status, logr.Discard())
			instlr.settleDelay = 0

			require.NoError(t, instlr.Handle(ctx, provider, NewCluster(commonscheme.SkrScheme, clnt, clnt)))

			assert.NotEmpty(t, gate.bindings)
			for _, b := range gate.bindings {
				assert.Equal(t, BindingKindInstallerManifest, b.Kind)
				assert.NotEqual(t, "unknown", b.Feature, b.Subject)
				assert.NoError(t, b.Err, b.Subject)
			}
			for _, h := range status.handles {
				assert.Equal(t, []string{"FeatureEnabled: true", "Creating"}, h.outcomes, h.String())
			}
			assert.Empty(t, defects)
		})
	}
	assert.NotZero(t, dirs)
}
