package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"time"

	"github.com/3th1nk/cidr"
	gardeneralicloud "github.com/gardener/gardener-extension-provider-alicloud/pkg/apis/alicloud/v1alpha1"
	gardeneraws "github.com/gardener/gardener-extension-provider-aws/pkg/apis/aws/v1alpha1"
	gardenerazure "github.com/gardener/gardener-extension-provider-azure/pkg/apis/azure/v1alpha1"
	gardenergcp "github.com/gardener/gardener-extension-provider-gcp/pkg/apis/gcp/v1alpha1"
	gardeneraopenstack "github.com/gardener/gardener-extension-provider-openstack/pkg/apis/openstack/v1alpha1"
	gardenertypes "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	gardenerconstants "github.com/gardener/gardener/pkg/apis/core/v1beta1/constants"
	"github.com/hashicorp/go-multierror"
	e2econfig "github.com/kyma-project/cloud-manager/e2e/config"
	e2elib "github.com/kyma-project/cloud-manager/e2e/lib"
	"github.com/kyma-project/cloud-manager/pkg/external/infrastructuremanagerv1"
	sapconfig "github.com/kyma-project/cloud-manager/pkg/kcp/provider/sap/config"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
)

type ShootBuilder struct {
	obj gardenertypes.Shoot

	cpr    e2elib.CloudProfileRegistry
	config *e2econfig.ConfigType

	errWithRuntime []error
}

func NewShootBuilder(cpr e2elib.CloudProfileRegistry, config *e2econfig.ConfigType) *ShootBuilder {
	b := &ShootBuilder{
		cpr:    cpr,
		config: config,
		obj: gardenertypes.Shoot{
			TypeMeta: metav1.TypeMeta{
				APIVersion: gardenertypes.SchemeGroupVersion.String(),
				Kind:       "Shoot",
			},
			ObjectMeta: metav1.ObjectMeta{
				Namespace:   config.GardenNamespace,
				Annotations: config.ShootAnnotations,
			},
		},
	}
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err == nil {
		hCron := 19 // normally go to hibernation at 19h
		// but if it's between 18 and 21h, then hibernate at current hour +2h
		// in order to prevent shutdowns two hours after creation
		hCurrent := time.Now().In(loc).Hour()
		if hCurrent > 18 && hCurrent < 21 {
			hCron = hCurrent + 2
		}
		b.obj.Spec.Hibernation = &gardenertypes.Hibernation{
			Schedules: []gardenertypes.HibernationSchedule{
				{
					Start:    new(fmt.Sprintf("00 %d * * 1,2,3,4,5,6,0", hCron)),
					Location: new("Europe/Belgrade"),
				},
			},
		}
	}
	return b
}

func (b *ShootBuilder) WithRuntime(rt *infrastructuremanagerv1.Runtime) *ShootBuilder {
	b.errWithRuntime = nil
	cloudProfileName, ok := b.config.CloudProfiles[rt.Spec.Shoot.Provider.Type]
	if !ok {
		b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("cloud profile for provider %q not found", rt.Spec.Shoot.Provider.Type))
		return b
	}
	profile := b.cpr.Get(cloudProfileName)
	if profile == nil {
		b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("cloud profile %q not found in the cluster", cloudProfileName))
		return b
	}
	kv := profile.GetKubernetesVersion()
	if kv == "" {
		b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("no kubernetes version found in cloud profile %q", cloudProfileName))
		return b
	}

	b.obj.Name = rt.Spec.Shoot.Name
	b.obj.Namespace = b.config.GardenNamespace

	b.obj.Labels = map[string]string{
		gardenerconstants.LabelExtensionProviderTypePrefix + rt.Spec.Shoot.Provider.Type: "true",
		"extensions.extensions.gardener.cloud/shoot-oidc-service":                        "true",
		"operatingsystemconfig.extensions.gardener.cloud/gardenlinux":                    "true",
	}

	//nolint:staticcheck
	//b.obj.Spec.CloudProfileName = ptr.To(cloudProfileName)
	b.obj.Spec.CloudProfile = &gardenertypes.CloudProfileReference{
		Kind: "CloudProfile",
		Name: cloudProfileName,
	}

	domain := fmt.Sprintf("%s.%s", rt.Spec.Shoot.Name, b.config.DNSBaseDomain)

	isPrimary := true
	b.obj.Spec.DNS = &gardenertypes.DNS{
		Domain: new(domain),
		//nolint:staticcheck
		Providers: []gardenertypes.DNSProvider{
			{
				Domains: &gardenertypes.DNSIncludeExclude{ //nolint:staticcheck
					Include: []string{domain},
				},
				Primary: &isPrimary, //nolint:staticcheck
				Type:    new("google-clouddns"),
				CredentialsRef: &autoscalingv1.CrossVersionObjectReference{
					APIVersion: "v1",
					Kind:       "Secret",
					Name:       b.config.DNSCredential,
				},
			},
		},
	}

	certJSON, err := json.Marshal(&shootCertConfig{
		APIVersion:   "service.cert.extensions.gardener.cloud/v1alpha1",
		Kind:         "CertConfig",
		ShootIssuers: &shootCertIssuers{Enabled: true},
	})
	if err != nil {
		b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("failed to marshal cert config: %w", err))
		return b
	}

	// credentials is a named resource reference — must match an entry in spec.resources
	dnsCredentialRef := "shoot-dns-service-" + b.config.DNSCredential

	dnsJSON, err := json.Marshal(&shootDNSConfig{
		APIVersion:                    "service.dns.extensions.gardener.cloud/v1alpha1",
		Kind:                          "DNSConfig",
		DNSProviderReplication:        &shootDNSProviderReplication{Enabled: true},
		SyncProvidersFromShootSpecDNS: new(true),
		Providers: []shootDNSProvider{
			{
				Domains:     &shootDNSIncludeExclude{Include: []string{domain}},
				Credentials: new(dnsCredentialRef),
				Type:        new("google-clouddns"),
			},
		},
	})
	if err != nil {
		b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("failed to marshal dns config: %w", err))
		return b
	}

	b.obj.Spec.Resources = []gardenertypes.NamedResourceReference{
		{
			Name: dnsCredentialRef,
			ResourceRef: autoscalingv1.CrossVersionObjectReference{
				APIVersion: "v1",
				Kind:       "Secret",
				Name:       b.config.DNSCredential,
			},
		},
	}

	b.obj.Spec.Extensions = []gardenertypes.Extension{
		{
			Type:     "shoot-oidc-service",
			Disabled: new(false),
		},
		{
			Type:           "shoot-cert-service",
			ProviderConfig: &runtime.RawExtension{Raw: certJSON},
		},
		{
			Type:           "shoot-dns-service",
			ProviderConfig: &runtime.RawExtension{Raw: dnsJSON},
		},
	}

	b.obj.Spec.Kubernetes.Version = ptr.Deref(rt.Spec.Shoot.Kubernetes.Version, kv)
	b.obj.Spec.Kubernetes.KubeAPIServer = &gardenertypes.KubeAPIServerConfig{
		Requests: &gardenertypes.APIServerRequests{
			MaxNonMutatingInflight: new(int32(800)),
			MaxMutatingInflight:    new(int32(400)),
		},
		EventTTL: &metav1.Duration{Duration: time.Hour},
		StructuredAuthentication: &gardenertypes.StructuredAuthentication{
			ConfigMapName: structuredAuthConfigMapName(rt.Spec.Shoot.Name),
		},
	}

	b.obj.Spec.Networking = &gardenertypes.Networking{
		Type:       new(ptr.Deref(rt.Spec.Shoot.Networking.Type, "calico")),
		Nodes:      new(rt.Spec.Shoot.Networking.Nodes),
		Pods:       new(rt.Spec.Shoot.Networking.Pods),
		Services:   new(rt.Spec.Shoot.Networking.Services),
		IPFamilies: []gardenertypes.IPFamily{gardenertypes.IPFamilyIPv4},
	}

	b.obj.Spec.Maintenance = &gardenertypes.Maintenance{
		AutoUpdate: &gardenertypes.MaintenanceAutoUpdate{
			KubernetesVersion:   true,
			MachineImageVersion: new(false),
		},
		TimeWindow: &gardenertypes.MaintenanceTimeWindow{
			Begin: "070000+0000",
			End:   "080000+0000",
		},
	}

	b.obj.Spec.Provider.Type = rt.Spec.Shoot.Provider.Type

	controlPlaneConfig := &runtime.RawExtension{}
	infrastructureConfig := &runtime.RawExtension{}

	switch rt.Spec.Shoot.Provider.Type {
	case "gcp":
		ic := &gardenergcp.InfrastructureConfig{
			APIVersion: gardenergcp.SchemeGroupVersion.String(),
			Kind:       "InfrastructureConfig",
		}
		if b.config.NetworkOwner == e2econfig.NetworkOwnerGardener {
			ic.Networks.Workers = rt.Spec.Shoot.Networking.Nodes
		} else {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("network owner %q is not supported for GCP", b.config.NetworkOwner))
			return b
		}
		infrastructureConfig.Object = ic

		controlPlaneConfig.Object = &gardenergcp.ControlPlaneConfig{
			APIVersion: gardenergcp.SchemeGroupVersion.String(),
			Kind:       "ControlPlaneConfig",
			Zone:       rt.Spec.Shoot.Provider.Workers[0].Zones[0],
		}
	case "aws":
		nodesRange, err := cidr.Parse(rt.Spec.Shoot.Networking.Nodes)
		if err != nil {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("failed to parse nodes CIDR %s: %w", rt.Spec.Shoot.Networking.Nodes, err))
			return b
		}
		zoneRanges, err := nodesRange.SubNetting(cidr.MethodSubnetNum, 16)
		if err != nil {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("failed to subnet nodes CIDR %s: %w", rt.Spec.Shoot.Networking.Nodes, err))
			return b
		}
		var zones []gardeneraws.Zone
		for i, zone := range rt.Spec.Shoot.Provider.Workers[0].Zones {
			zones = append(zones, gardeneraws.Zone{
				Name:     zone,
				Internal: new(zoneRanges[i*3+0].CIDR().String()),
				Public:   new(zoneRanges[i*3+1].CIDR().String()),
				Workers:  new(zoneRanges[i*3+2].CIDR().String()),
			})
		}

		ic := &gardeneraws.InfrastructureConfig{
			APIVersion: gardeneraws.SchemeGroupVersion.String(),
			Kind:       "InfrastructureConfig",
			Networks: gardeneraws.Networks{
				Zones: zones,
			},
		}

		if b.config.NetworkOwner == e2econfig.NetworkOwnerGardener {
			ic.Networks.VPC.CIDR = new(rt.Spec.Shoot.Networking.Nodes)
		} else {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("network owner %q is not supported for AWS", b.config.NetworkOwner))
			return b
		}

		infrastructureConfig.Object = ic

		controlPlaneConfig.Object = &gardeneraws.ControlPlaneConfig{
			APIVersion: gardeneraws.SchemeGroupVersion.String(),
			Kind:       "ControlPlaneConfig",
			CloudControllerManager: &gardeneraws.CloudControllerManagerConfig{
				UseCustomRouteController: new(true),
			},
			Storage: &gardeneraws.Storage{
				ManagedDefaultClass: new(true),
			},
			LoadBalancerController: &gardeneraws.LoadBalancerControllerConfig{
				Enabled: true,
			},
		}
	case "azure":
		nodesRange, err := cidr.Parse(rt.Spec.Shoot.Networking.Nodes)
		if err != nil {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("failed to parse nodes CIDR %s: %w", rt.Spec.Shoot.Networking.Nodes, err))
			return b
		}
		zoneRanges, err := nodesRange.SubNetting(cidr.MethodSubnetNum, 4)
		if err != nil {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("failed to subnet nodes CIDR %s: %w", rt.Spec.Shoot.Networking.Nodes, err))
			return b
		}
		var zones []gardenerazure.Zone
		for i := range rt.Spec.Shoot.Provider.Workers[0].Zones {
			zones = append(zones, gardenerazure.Zone{
				Name: int32(i + 1),
				CIDR: zoneRanges[i].CIDR().String(),
				NatGateway: &gardenerazure.ZonedNatGatewayConfig{
					Enabled:                      true,
					IdleConnectionTimeoutMinutes: new(int32(4)),
				},
			})
		}

		ic := &gardenerazure.InfrastructureConfig{
			APIVersion: gardenerazure.SchemeGroupVersion.String(),
			Kind:       "InfrastructureConfig",
			Networks: gardenerazure.NetworkConfig{
				Zones: zones,
			},
			Zoned: true,
		}

		if b.config.NetworkOwner == e2econfig.NetworkOwnerGardener {
			ic.Networks.VNet.CIDR = new(rt.Spec.Shoot.Networking.Nodes)
		} else {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("network owner %q is not supported for Azure", b.config.NetworkOwner))
			return b
		}

		infrastructureConfig.Object = ic

		controlPlaneConfig.Object = &gardenerazure.ControlPlaneConfig{
			APIVersion: gardenerazure.SchemeGroupVersion.String(),
			Kind:       "ControlPlaneConfig",
		}
	case "openstack":
		ic := &gardeneraopenstack.InfrastructureConfig{
			APIVersion:             gardeneraopenstack.SchemeGroupVersion.String(),
			Kind:                   "InfrastructureConfig",
			FloatingPoolName:       sapconfig.SapConfig.FloatingPoolNetwork, // "FloatingIP-external-kyma-01",
			FloatingPoolSubnetName: new(sapconfig.SapConfig.FloatingPoolSubnet),
		}
		if len(sapconfig.SapConfig.FloatingPoolSubnet) < 1 {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("no FloatingPoolSubnet specified in config"))
		}

		if b.config.NetworkOwner == e2econfig.NetworkOwnerGardener {
			ic.Networks.Workers = rt.Spec.Shoot.Networking.Nodes
		} else {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("network owner %q is not supported for OpenStack", b.config.NetworkOwner))
			return b
		}

		infrastructureConfig.Object = ic

		controlPlaneConfig.Object = &gardeneraopenstack.ControlPlaneConfig{
			APIVersion:           gardeneraopenstack.SchemeGroupVersion.String(),
			Kind:                 "ControlPlaneConfig",
			LoadBalancerProvider: "f5",
		}

	case "alicloud":
		if b.config.NetworkOwner == e2econfig.NetworkOwnerGardener {
			nodesRange, err := cidr.Parse(rt.Spec.Shoot.Networking.Nodes)
			if err != nil {
				b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("failed to parse nodes CIDR %s: %w", rt.Spec.Shoot.Networking.Nodes, err))
				return b
			}
			zoneRanges, err := nodesRange.SubNetting(cidr.MethodSubnetNum, 16)
			if err != nil {
				b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("failed to subnet nodes CIDR %s: %w", rt.Spec.Shoot.Networking.Nodes, err))
				return b
			}
			var aliZones []gardeneralicloud.Zone
			for i, zone := range rt.Spec.Shoot.Provider.Workers[0].Zones {
				aliZones = append(aliZones, gardeneralicloud.Zone{
					Name:    zone,
					Workers: zoneRanges[i].CIDR().String(),
				})
			}

			ic := &gardeneralicloud.InfrastructureConfig{
				APIVersion: gardeneralicloud.SchemeGroupVersion.String(),
				Kind:       "InfrastructureConfig",
				Networks: gardeneralicloud.Networks{
					VPC:   gardeneralicloud.VPC{CIDR: new(rt.Spec.Shoot.Networking.Nodes)},
					Zones: aliZones,
				},
			}
			infrastructureConfig.Object = ic

			controlPlaneConfig.Object = &gardeneralicloud.ControlPlaneConfig{
				APIVersion: gardeneralicloud.SchemeGroupVersion.String(),
				Kind:       "ControlPlaneConfig",
			}
		} else {
			b.errWithRuntime = append(b.errWithRuntime, fmt.Errorf("network owner %q is not supported for AliCloud", b.config.NetworkOwner))
			return b
		}
	}

	b.obj.Spec.Provider.ControlPlaneConfig = controlPlaneConfig
	b.obj.Spec.Provider.InfrastructureConfig = infrastructureConfig
	b.obj.Spec.Provider.Workers = rt.Spec.Shoot.Provider.Workers

	b.obj.Spec.Region = rt.Spec.Shoot.Region
	b.obj.Spec.CredentialsBindingName = new(rt.Spec.Shoot.SecretBindingName)

	return b
}

func (b *ShootBuilder) WithAnnotations(annotations map[string]string) *ShootBuilder {
	if len(annotations) > 0 {
		if b.obj.Annotations == nil {
			b.obj.Annotations = make(map[string]string)
		}
		maps.Copy(b.obj.Annotations, annotations)
	}
	return b
}

func (b *ShootBuilder) Validate() error {
	var result error
	if b.errWithRuntime != nil {
		result = multierror.Append(result, b.errWithRuntime...)
	}
	if b.obj.Namespace == "" {
		result = multierror.Append(result, fmt.Errorf("namespace must be set"))
	}
	if b.obj.Name == "" {
		result = multierror.Append(result, fmt.Errorf("name must be set"))
	}
	return result
}

func (b *ShootBuilder) Build() *gardenertypes.Shoot {
	return &b.obj
}
