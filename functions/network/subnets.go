package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource"

	networkv1beta1 "dev.upbound.io/models/io/upbound/m/azure/network/v1beta1"
)

// flexibleServers is the Azure service a database subnet is delegated to, by
// its service type.
var flexibleServers = map[string]string{
	"postgres": "Microsoft.DBforPostgreSQL/flexibleServers",
	"mysql":    "Microsoft.DBforMySQL/flexibleServers",
}

// generalSubnet is the subnet for everything but the databases.
type generalSubnet struct{ noValidate }

func (generalSubnet) Build(in *input) (built, error) {
	name := in.generalSubnetName()
	resources, err := toComposedResources(map[resource.Name]any{
		name: subnet(in, name, "general", in.generalSubnetRange, "Microsoft.Sql"),
	})
	return built{resources: resources}, err
}

// databaseSubnets are the subnets that hold one kind of database server each.
type databaseSubnets struct{}

func (databaseSubnets) Validate(in *input) error {
	var invalid []error
	for i, s := range in.databaseSubnets {
		if _, ok := flexibleServers[s.serviceType]; !ok {
			invalid = append(invalid, errors.Errorf("spec.parameters.databaseSubnets[%d].serviceType is %q, but must be postgres or mysql", i, s.serviceType))
		}
	}
	return errors.Join(invalid...)
}

func (databaseSubnets) Build(in *input) (built, error) {
	models := map[resource.Name]any{}
	for i, s := range in.databaseSubnets {
		name := in.databaseSubnetName(i)
		m := subnet(in, name, s.serviceType, s.addressRange, "Microsoft.Storage")
		m.Spec.ForProvider.Delegation = &[]networkv1beta1.SubnetSpecForProviderDelegationItem{{
			Name: ptr.To("fs"),
			ServiceDelegation: &networkv1beta1.SubnetSpecForProviderDelegationItemServiceDelegation{
				Actions: &[]string{"Microsoft.Network/virtualNetworks/subnets/join/action"},
				Name:    ptr.To(flexibleServers[s.serviceType]),
			},
		}}
		models[name] = m
	}
	resources, err := toComposedResources(models)
	return built{resources: resources}, err
}

// subnet is a subnet of the XR's virtual network.
func subnet(in *input, name resource.Name, serviceType, addressRange, serviceEndpoint string) *networkv1beta1.Subnet {
	return &networkv1beta1.Subnet{
		APIVersion: ptr.To(networkv1beta1.SubnetAPIVersionnetworkAzureMUpboundIoV1Beta1),
		Kind:       ptr.To(networkv1beta1.SubnetKindSubnet),
		Metadata:   in.subnetMetadata(name, serviceType),
		Spec: &networkv1beta1.SubnetSpec{
			ManagementPolicies: policies[networkv1beta1.SubnetSpecManagementPoliciesItem](in.parameters),
			ProviderConfigRef:  providerConfigRef[networkv1beta1.SubnetSpecProviderConfigRef](in.parameters),
			ForProvider: &networkv1beta1.SubnetSpecForProvider{
				AddressPrefixes:            &[]string{addressRange},
				ServiceEndpoints:           &[]string{serviceEndpoint},
				ResourceGroupNameSelector:  &networkv1beta1.SubnetSpecForProviderResourceGroupNameSelector{MatchControllerRef: ptr.To(true)},
				VirtualNetworkNameSelector: &networkv1beta1.SubnetSpecForProviderVirtualNetworkNameSelector{MatchControllerRef: ptr.To(true)},
			},
		},
	}
}
