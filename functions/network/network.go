package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	networkv1beta1 "dev.upbound.io/models/io/upbound/m/azure/network/v1beta1"
	azurev1beta1 "dev.upbound.io/models/io/upbound/m/azure/v1beta1"
)

// resourceGroup is the resource group that holds the whole network.
type resourceGroup struct{ noValidate }

func (resourceGroup) Build(in *input) (built, error) {
	name := in.resourceGroupName()
	resources, err := toComposedResources(map[resource.Name]any{
		name: &azurev1beta1.ResourceGroup{
			APIVersion: ptr.To(azurev1beta1.ResourceGroupAPIVersionazureMUpboundIoV1Beta1),
			Kind:       ptr.To(azurev1beta1.ResourceGroupKindResourceGroup),
			Metadata:   in.metadata(name),
			Spec: &azurev1beta1.ResourceGroupSpec{
				ManagementPolicies: policies[azurev1beta1.ResourceGroupSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[azurev1beta1.ResourceGroupSpecProviderConfigRef](in.parameters),
				ForProvider:        &azurev1beta1.ResourceGroupSpecForProvider{Location: ptr.To(in.region)},
			},
		},
	})
	return built{resources: resources}, err
}

type virtualNetwork struct{ noValidate }

func (virtualNetwork) Build(in *input) (built, error) {
	name := in.virtualNetworkName()
	resources, err := toComposedResources(map[resource.Name]any{
		name: &networkv1beta1.VirtualNetwork{
			APIVersion: ptr.To(networkv1beta1.VirtualNetworkAPIVersionnetworkAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(networkv1beta1.VirtualNetworkKindVirtualNetwork),
			Metadata:   in.metadata(name),
			Spec: &networkv1beta1.VirtualNetworkSpec{
				ManagementPolicies: policies[networkv1beta1.VirtualNetworkSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[networkv1beta1.VirtualNetworkSpecProviderConfigRef](in.parameters),
				ForProvider: &networkv1beta1.VirtualNetworkSpecForProvider{
					Location:                  ptr.To(in.region),
					AddressSpace:              &[]string{in.addressRange},
					ResourceGroupNameSelector: &networkv1beta1.VirtualNetworkSpecForProviderResourceGroupNameSelector{MatchControllerRef: ptr.To(true)},
				},
			},
		},
	})
	return built{resources: resources}, err
}
