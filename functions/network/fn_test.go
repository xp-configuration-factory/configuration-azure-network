package main

import (
	"context"
	"encoding/json"
	"maps"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

// requestFor is a request for a Network with this spec, in the namespace team-a.
func requestFor(t *testing.T, spec map[string]any) *fnv1.RunFunctionRequest {
	t.Helper()
	bs, err := json.Marshal(map[string]any{
		"apiVersion": "azure.platform.upbound.io/v1alpha1",
		"kind":       "Network",
		"metadata":   map[string]any{"name": "payments", "namespace": "team-a"},
		"spec":       spec,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: &fnv1.Resource{Resource: resource.MustStructJSON(string(bs))}}}
}

// withParameters is a spec with the required parameters and these.
func withParameters(parameters map[string]any) map[string]any {
	p := map[string]any{"id": "shop", "region": "westus"}
	maps.Copy(p, parameters)
	return map[string]any{"parameters": p}
}

func subnetOf(serviceType string) map[string]any {
	return map[string]any{"addressRange": "10.0.2.0/24", "serviceType": serviceType}
}

func run(t *testing.T, req *fnv1.RunFunctionRequest) *fnv1.RunFunctionResponse {
	t.Helper()
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

// composedResources runs the function and returns what it composed, by
// composition resource name.
func composedResources(t *testing.T, req *fnv1.RunFunctionRequest) map[string]any {
	t.Helper()
	rsp := run(t, req)
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	out := map[string]any{}
	for name, r := range rsp.GetDesired().GetResources() {
		if r.GetReady() != fnv1.Ready_READY_UNSPECIFIED {
			t.Errorf("%s: ready is set, but function-auto-ready judges it", name)
		}
		out[name] = r.GetResource().AsMap()
	}
	return out
}

// want is a composed resource of the Network shop.
func want(apiVersion, kind, name, serviceType string, policies []any, providerConfig string, forProvider map[string]any) map[string]any {
	labels := map[string]any{"azure.platform.upbound.io/network-id": "shop"}
	if serviceType != "" {
		labels["azure.platform.upbound.io/subnet-service-type"] = serviceType
	}
	return map[string]any{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata":   map[string]any{"name": name, "namespace": "team-a", "labels": labels},
		"spec": map[string]any{
			"managementPolicies": policies,
			"providerConfigRef":  map[string]any{"kind": "ProviderConfig", "name": providerConfig},
			"forProvider":        forProvider,
		},
	}
}

// Every resource is compared whole: a default that the function doesn't set, or
// an empty value that is dropped, is a change to a live network.
func TestComposedResources(t *testing.T) {
	const azure, network = "azure.m.upbound.io/v1beta1", "network.azure.m.upbound.io/v1beta1"
	selector := map[string]any{"matchControllerRef": true}
	all := []any{"*"}

	base := func(policies []any, providerConfig, addressRange, generalSubnetRange string) map[string]any {
		return map[string]any{
			"shop-rg": want(azure, "ResourceGroup", "shop-rg", "", policies, providerConfig, map[string]any{"location": "westus"}),
			"shop-vnet": want(network, "VirtualNetwork", "shop-vnet", "", policies, providerConfig, map[string]any{
				"location": "westus", "addressSpace": []any{addressRange}, "resourceGroupNameSelector": selector,
			}),
			"shop-sn": want(network, "Subnet", "shop-sn", "general", policies, providerConfig, map[string]any{
				"addressPrefixes": []any{generalSubnetRange}, "serviceEndpoints": []any{"Microsoft.Sql"},
				"resourceGroupNameSelector": selector, "virtualNetworkNameSelector": selector,
			}),
		}
	}
	database := func(name, serviceType, addressRange, service string) map[string]any {
		return want(network, "Subnet", name, serviceType, all, "default", map[string]any{
			"addressPrefixes": []any{addressRange}, "serviceEndpoints": []any{"Microsoft.Storage"},
			"resourceGroupNameSelector": selector, "virtualNetworkNameSelector": selector,
			"delegation": []any{map[string]any{"name": "fs", "serviceDelegation": map[string]any{
				"name": service, "actions": []any{"Microsoft.Network/virtualNetworks/subnets/join/action"},
			}}},
		})
	}
	withDatabases := base(all, "default", "10.0.0.0/16", "10.0.1.0/24")
	withDatabases["shop-db-sn-0"] = database("shop-db-sn-0", "postgres", "10.0.2.0/24", "Microsoft.DBforPostgreSQL/flexibleServers")
	withDatabases["shop-db-sn-1"] = database("shop-db-sn-1", "mysql", "10.0.3.0/24", "Microsoft.DBforMySQL/flexibleServers")

	cases := map[string]struct {
		parameters map[string]any
		want       map[string]any
	}{
		"Defaults":    {nil, base(all, "default", "10.0.0.0/16", "10.0.1.0/24")},
		"EmptyRanges": {map[string]any{"addressRange": "", "generalSubnetRange": ""}, base(all, "default", "10.0.0.0/16", "10.0.1.0/24")},
		"Ranges": {
			map[string]any{"addressRange": "10.8.0.0/16", "generalSubnetRange": "10.8.1.0/24"},
			base(all, "default", "10.8.0.0/16", "10.8.1.0/24"),
		},
		"EmptyPoliciesAndProviderConfig": {
			map[string]any{"managementPolicies": []any{}, "providerConfigName": ""},
			base([]any{}, "", "10.0.0.0/16", "10.0.1.0/24"),
		},
		"PoliciesAndProviderConfig": {
			map[string]any{"managementPolicies": []any{"Observe"}, "providerConfigName": "other"},
			base([]any{"Observe"}, "other", "10.0.0.0/16", "10.0.1.0/24"),
		},
		"DatabaseSubnets": {
			map[string]any{"databaseSubnets": []any{
				subnetOf("postgres"),
				map[string]any{"addressRange": "10.0.3.0/24", "serviceType": "mysql"},
			}},
			withDatabases,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, composedResources(t, requestFor(t, withParameters(tc.parameters)))); diff != "" {
				t.Errorf("composed resources (-want +got):\n%s", diff)
			}
		})
	}
}

// The API server accepts an XR without spec.parameters, so the function has to
// reject it.
func TestInvalidParameters(t *testing.T) {
	cases := map[string]struct {
		spec map[string]any
		want string
	}{
		"NoParameters": {map[string]any{}, "required but not set: spec.parameters.id, spec.parameters.region"},
		"NoSubnetRange": {
			withParameters(map[string]any{"databaseSubnets": []any{subnetOf("mysql"), map[string]any{"serviceType": "mysql"}}}),
			"required but not set: spec.parameters.databaseSubnets[1].addressRange",
		},
		"UnknownServiceType": {
			withParameters(map[string]any{"databaseSubnets": []any{subnetOf("redis")}}),
			`spec.parameters.databaseSubnets[0].serviceType is "redis", but must be postgres or mysql`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, requestFor(t, tc.spec))
			if diff := cmp.Diff([]string{tc.want}, fatals(rsp)); diff != "" {
				t.Errorf("fatal results (-want +got):\n%s", diff)
			}
			if n := len(rsp.GetDesired().GetResources()); n != 0 {
				t.Errorf("desired resources: want none, got %d", n)
			}
		})
	}
}

// What earlier pipeline steps desire stays.
func TestKeepsTheDesiredStateOfEarlierSteps(t *testing.T) {
	req := requestFor(t, withParameters(nil))
	req.Desired = &fnv1.State{
		Composite: &fnv1.Resource{Resource: resource.MustStructJSON(`{"status":{"earlier":"step"}}`)},
		Resources: map[string]*fnv1.Resource{"earlier": {Resource: resource.MustStructJSON(`{"apiVersion":"v1","kind":"ConfigMap"}`)}},
	}
	rsp := run(t, req)
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	if n := len(rsp.GetDesired().GetResources()); rsp.GetDesired().GetResources()["earlier"] == nil || n != 4 {
		t.Errorf("desired resources: want the earlier one and 3 more, got %d", n)
	}
	status := rsp.GetDesired().GetComposite().GetResource().AsMap()["status"]
	if diff := cmp.Diff(map[string]any{"earlier": "step"}, status); diff != "" {
		t.Errorf("status (-want +got):\n%s", diff)
	}
}

func TestTwoComponentsBuildTheSameResource(t *testing.T) {
	in, err := newInput(requestFor(t, withParameters(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compose(in, []component{resourceGroup{}, resourceGroup{}}, nil); err == nil {
		t.Error("want an error, got none")
	}
}
