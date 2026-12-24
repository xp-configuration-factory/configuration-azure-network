// Package main generates the E2ETests for the Network composition: apply a Network, wait for Ready, delete
// everything. The ProviderConfig authenticates by workload identity federation; the output holds no secret.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	azurev1beta1 "dev.upbound.io/models/io/upbound/m/azure/v1beta1"
	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

func main() {
	tests := []metav1alpha1.E2ETest{
		// A network without database subnets.
		e2eTest("network-azure", "uptest-azure-network", nil),
		// A network with a subnet for each database service.
		e2eTest("network-azure-with-dbs", "uptest-azure-network-with-dbs",
			&[]platformazurev1alpha1.NetworkSpecParametersDatabaseSubnetsItem{
				{
					AddressRange: ptr.To("10.0.2.0/24"),
					ServiceType:  ptr.To(platformazurev1alpha1.NetworkSpecParametersDatabaseSubnetsItemServiceTypepostgres),
				},
				{
					AddressRange: ptr.To("10.0.3.0/24"),
					ServiceType:  ptr.To(platformazurev1alpha1.NetworkSpecParametersDatabaseSubnetsItemServiceTypemysql),
				},
			}),
	}
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// e2eTest applies a Network. id is its name and its spec.parameters.id, from
// which the names of the Azure resources derive.
func e2eTest(name, id string, databaseSubnets *[]platformazurev1alpha1.NetworkSpecParametersDatabaseSubnetsItem) metav1alpha1.E2ETest {
	manifests := []metav1alpha1.E2ETestSpecManifestsItem{toMap(platformazurev1alpha1.Network{
		APIVersion: ptr.To(platformazurev1alpha1.NetworkAPIVersionazurePlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformazurev1alpha1.NetworkKindNetwork),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(id), Namespace: ptr.To("default")},
		Spec: &platformazurev1alpha1.NetworkSpec{
			Parameters: &platformazurev1alpha1.NetworkSpecParameters{
				ID:                 ptr.To(id),
				Region:             ptr.To("westus2"),
				AddressRange:       ptr.To("10.0.0.0/16"),
				GeneralSubnetRange: ptr.To("10.0.1.0/24"),
				DatabaseSubnets:    databaseSubnets,
				ManagementPolicies: &[]platformazurev1alpha1.NetworkSpecParametersManagementPoliciesItem{
					platformazurev1alpha1.NetworkSpecParametersManagementPoliciesItemNetworkSpecParametersManagementPoliciesItem,
				},
				ProviderConfigName: ptr.To("default"),
			},
		},
	})}
	// The composed resources refer to this ProviderConfig, in the Network's namespace.
	extraResources := []metav1alpha1.E2ETestSpecExtraResourcesItem{toMap(azurev1beta1.ProviderConfig{
		APIVersion: ptr.To(azurev1beta1.ProviderConfigAPIVersionazureMUpboundIoV1Beta1),
		Kind:       ptr.To(azurev1beta1.ProviderConfigKindProviderConfig),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("default"), Namespace: ptr.To("default")},
		Spec: &azurev1beta1.ProviderConfigSpec{
			Credentials: &azurev1beta1.ProviderConfigSpecCredentials{
				Source: ptr.To(azurev1beta1.ProviderConfigSpecCredentialsSourceUpbound),
			},
			ClientID:       ptr.To("bcf40abd-283c-494b-b186-03d6c864be51"),
			TenantID:       ptr.To("b9925bc4-8383-4c37-b9d2-fa456d1bb1c7"),
			SubscriptionID: ptr.To("038f2b7c-3265-43b8-8624-c9ad5da610a8"),
		},
	})}
	return metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{
					Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelNone), // stay on Version
				},
				State:   ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				Version: ptr.To("2.5.0-up.2"),
			},
			DefaultConditions:     &[]string{"Ready"},
			Manifests:             &manifests,
			ExtraResources:        &extraResources,
			SkipDelete:            ptr.To(false),
			SetupTimeoutSeconds:   ptr.To(600),
			TimeoutSeconds:        ptr.To(3600),
			CleanupTimeoutSeconds: ptr.To(600),
		},
	}
}

func toMap(model any) map[string]any {
	var out map[string]any
	bs, err := json.Marshal(model)
	if err == nil {
		err = json.Unmarshal(bs, &out)
	}
	if err != nil {
		panic(fmt.Sprintf("converting %T: %v", model, err))
	}
	return out
}
