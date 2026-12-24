package main

import (
	"fmt"
	"maps"

	"k8s.io/utils/ptr"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	networkv1beta1 "dev.upbound.io/models/io/upbound/m/azure/network/v1beta1"
	azurev1beta1 "dev.upbound.io/models/io/upbound/m/azure/v1beta1"
)

const (
	networkIDLabel         = "azure.platform.upbound.io/network-id"
	subnetServiceTypeLabel = "azure.platform.upbound.io/subnet-service-type"
)

// A network is what the resources of a Network are expected to carry.
type network struct {
	namespace          string
	id                 string
	region             string
	addressRange       string
	generalSubnetRange string
	databaseSubnets    []databaseSubnet
	managementPolicies []string
	providerConfigName string
}

type databaseSubnet struct {
	serviceType      string
	addressRange     string
	delegatedService string
}

func postgres(addressRange string) databaseSubnet {
	return databaseSubnet{"postgres", addressRange, "Microsoft.DBforPostgreSQL/flexibleServers"}
}

func mysql(addressRange string) databaseSubnet {
	return databaseSubnet{"mysql", addressRange, "Microsoft.DBforMySQL/flexibleServers"}
}

// defaultNetwork is a network in westus with the defaults of every other
// parameter.
func defaultNetwork(id string, subnets ...databaseSubnet) network {
	return network{
		namespace:          "default",
		id:                 id,
		region:             "westus",
		addressRange:       defaultAddressRange,
		generalSubnetRange: defaultGeneralSubnetRange,
		databaseSubnets:    subnets,
		managementPolicies: []string{"*"},
		providerConfigName: "default",
	}
}

// resources are all resources the network composes.
func (n network) resources() []map[string]any {
	out := []map[string]any{
		n.composed("rg", nil, azurev1beta1.ResourceGroup{
			APIVersion: ptr.To(azurev1beta1.ResourceGroupAPIVersionazureMUpboundIoV1Beta1),
			Kind:       ptr.To(azurev1beta1.ResourceGroupKindResourceGroup),
			Spec: &azurev1beta1.ResourceGroupSpec{
				ForProvider:        &azurev1beta1.ResourceGroupSpecForProvider{Location: ptr.To(n.region)},
				ManagementPolicies: policies[azurev1beta1.ResourceGroupSpecManagementPoliciesItem](n),
				ProviderConfigRef: &azurev1beta1.ResourceGroupSpecProviderConfigRef{
					Kind: ptr.To("ProviderConfig"), Name: ptr.To(n.providerConfigName),
				},
			},
		}),
		n.composed("vnet", nil, networkv1beta1.VirtualNetwork{
			APIVersion: ptr.To(networkv1beta1.VirtualNetworkAPIVersionnetworkAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(networkv1beta1.VirtualNetworkKindVirtualNetwork),
			Spec: &networkv1beta1.VirtualNetworkSpec{
				ForProvider: &networkv1beta1.VirtualNetworkSpecForProvider{
					Location:     ptr.To(n.region),
					AddressSpace: &[]string{n.addressRange},
					ResourceGroupNameSelector: &networkv1beta1.VirtualNetworkSpecForProviderResourceGroupNameSelector{
						MatchControllerRef: ptr.To(true),
					},
				},
				ManagementPolicies: policies[networkv1beta1.VirtualNetworkSpecManagementPoliciesItem](n),
				ProviderConfigRef: &networkv1beta1.VirtualNetworkSpecProviderConfigRef{
					Kind: ptr.To("ProviderConfig"), Name: ptr.To(n.providerConfigName),
				},
			},
		}),
		n.subnet("sn", "general", n.generalSubnetRange, "Microsoft.Sql", nil),
	}
	for i, s := range n.databaseSubnets {
		out = append(out, n.subnet(fmt.Sprintf("db-sn-%d", i), s.serviceType, s.addressRange, "Microsoft.Storage",
			&[]networkv1beta1.SubnetSpecForProviderDelegationItem{{
				Name: ptr.To("fs"),
				ServiceDelegation: &networkv1beta1.SubnetSpecForProviderDelegationItemServiceDelegation{
					Actions: &[]string{"Microsoft.Network/virtualNetworks/subnets/join/action"},
					Name:    ptr.To(s.delegatedService),
				},
			}}))
	}
	return out
}

func (n network) subnet(suffix, serviceType, addressRange, serviceEndpoint string, delegation *[]networkv1beta1.SubnetSpecForProviderDelegationItem) map[string]any {
	return n.composed(suffix, map[string]string{subnetServiceTypeLabel: serviceType}, networkv1beta1.Subnet{
		APIVersion: ptr.To(networkv1beta1.SubnetAPIVersionnetworkAzureMUpboundIoV1Beta1),
		Kind:       ptr.To(networkv1beta1.SubnetKindSubnet),
		Spec: &networkv1beta1.SubnetSpec{
			ForProvider: &networkv1beta1.SubnetSpecForProvider{
				AddressPrefixes:  &[]string{addressRange},
				Delegation:       delegation,
				ServiceEndpoints: &[]string{serviceEndpoint},
				ResourceGroupNameSelector: &networkv1beta1.SubnetSpecForProviderResourceGroupNameSelector{
					MatchControllerRef: ptr.To(true),
				},
				VirtualNetworkNameSelector: &networkv1beta1.SubnetSpecForProviderVirtualNetworkNameSelector{
					MatchControllerRef: ptr.To(true),
				},
			},
			ManagementPolicies: policies[networkv1beta1.SubnetSpecManagementPoliciesItem](n),
			ProviderConfigRef: &networkv1beta1.SubnetSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"), Name: ptr.To(n.providerConfigName),
			},
		},
	})
}

// composed adds the identity of a composed resource to its model.
//
// The composition resource name equals the name: a change to it makes Crossplane
// replace the resource. No external name is set. The namespace is the XR's:
// Crossplane sets it, whatever the function returns.
func (n network) composed(suffix string, labels map[string]string, model any) map[string]any {
	name := n.id + "-" + suffix
	allLabels := map[string]string{networkIDLabel: n.id}
	maps.Copy(allLabels, labels)
	metadata := toMap(metav1.ObjectMeta{
		Name:        ptr.To(name),
		Namespace:   ptr.To(n.namespace),
		Labels:      &allLabels,
		Annotations: &map[string]string{"crossplane.io/composition-resource-name": name},
	})
	// Not under annotations: an expression there turns off matching by annotation.
	metadata[`(annotations."crossplane.io/external-name" == null)`] = true

	resource := toMap(model)
	resource["metadata"] = metadata
	return resource
}

// policies converts the management policies to a model's enum type. An empty
// list stays an empty list.
func policies[T ~string](n network) *[]T {
	out := make([]T, len(n.managementPolicies))
	for i, p := range n.managementPolicies {
		out[i] = T(p)
	}
	return &out
}
