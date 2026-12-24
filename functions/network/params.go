package main

import (
	"fmt"
	"strings"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"

	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

// The address ranges of an XR that sets none, or an empty one.
const (
	defaultAddressRange       = "10.0.0.0/16"
	defaultGeneralSubnetRange = "10.0.1.0/24"
)

// parameters are the XR's spec.parameters, defaulted.
type parameters struct {
	id                 string
	region             string
	addressRange       string
	generalSubnetRange string
	databaseSubnets    []databaseSubnet
	managementPolicies []string // may be empty: the provider then does nothing
	providerConfigName string
}

type databaseSubnet struct {
	addressRange string
	serviceType  string
}

func parseParameters(xr *platformazurev1alpha1.Network) (*parameters, error) {
	var in platformazurev1alpha1.NetworkSpecParameters
	if xr.Spec != nil && xr.Spec.Parameters != nil {
		in = *xr.Spec.Parameters
	}
	var missing []string
	if in.ID == nil {
		missing = append(missing, "spec.parameters.id")
	}
	if in.Region == nil {
		missing = append(missing, "spec.parameters.region")
	}
	subnets := ptr.Deref(in.DatabaseSubnets, nil)
	for i, s := range subnets {
		if s.AddressRange == nil {
			missing = append(missing, fmt.Sprintf("spec.parameters.databaseSubnets[%d].addressRange", i))
		}
	}
	if len(missing) > 0 {
		return nil, errors.Errorf("required but not set: %s", strings.Join(missing, ", "))
	}

	p := &parameters{
		id:                 *in.ID,
		region:             *in.Region,
		addressRange:       ptr.Deref(in.AddressRange, ""),
		generalSubnetRange: ptr.Deref(in.GeneralSubnetRange, ""),
		managementPolicies: []string{"*"},
		providerConfigName: ptr.Deref(in.ProviderConfigName, "default"),
	}
	if p.addressRange == "" {
		p.addressRange = defaultAddressRange
	}
	if p.generalSubnetRange == "" {
		p.generalSubnetRange = defaultGeneralSubnetRange
	}
	if in.ManagementPolicies != nil {
		p.managementPolicies = nil
		for _, m := range *in.ManagementPolicies {
			p.managementPolicies = append(p.managementPolicies, string(m))
		}
	}
	for _, s := range subnets {
		p.databaseSubnets = append(p.databaseSubnets, databaseSubnet{
			addressRange: *s.AddressRange,
			serviceType:  string(ptr.Deref(s.ServiceType, "")),
		})
	}
	return p, nil
}
