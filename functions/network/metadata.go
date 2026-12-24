package main

import (
	"fmt"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

// Other configurations select the network's resources by these labels.
const (
	networkIDLabel         = "azure.platform.upbound.io/network-id"
	subnetServiceTypeLabel = "azure.platform.upbound.io/subnet-service-type"
)

// The composition resource names, which are also the resources' names and so
// their names in Azure. Changing one deletes the live resource and creates
// another.
func (p *parameters) resourceGroupName() resource.Name  { return resource.Name(p.id + "-rg") }
func (p *parameters) virtualNetworkName() resource.Name { return resource.Name(p.id + "-vnet") }
func (p *parameters) generalSubnetName() resource.Name  { return resource.Name(p.id + "-sn") }

// databaseSubnetName names a database subnet by its position in
// spec.parameters.databaseSubnets.
func (p *parameters) databaseSubnetName(index int) resource.Name {
	return resource.Name(fmt.Sprintf("%s-db-sn-%d", p.id, index))
}

func (in *input) metadata(name resource.Name) *metav1.ObjectMeta {
	return &metav1.ObjectMeta{
		Name:      ptr.To(string(name)),
		Namespace: ptr.To(in.namespace),
		Labels:    &map[string]string{networkIDLabel: in.id},
	}
}

func (in *input) subnetMetadata(name resource.Name, serviceType string) *metav1.ObjectMeta {
	m := in.metadata(name)
	(*m.Labels)[subnetServiceTypeLabel] = serviceType
	return m
}

// policies converts the management policies to a model's enum type. An empty
// list stays an empty list: left out, the provider would manage everything.
func policies[T ~string](p *parameters) *[]T {
	out := make([]T, len(p.managementPolicies))
	for i, m := range p.managementPolicies {
		out[i] = T(m)
	}
	return &out
}

// providerConfigRef refers to the XR's ProviderConfig, in the type of the model
// it is used in.
func providerConfigRef[T ~struct {
	Kind *string `json:"kind,omitempty"`
	Name *string `json:"name,omitempty"`
}](p *parameters) *T {
	return &T{Kind: ptr.To("ProviderConfig"), Name: ptr.To(p.providerConfigName)}
}
