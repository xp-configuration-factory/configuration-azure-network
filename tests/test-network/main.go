// Package main generates the composition tests for the Network composition.
package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

const (
	compositionPath = "apis/networks/composition.yaml"
	xrdPath         = "apis/networks/definition.yaml"

	// What the XRD and the function default the ranges to.
	defaultAddressRange       = "10.0.0.0/16"
	defaultGeneralSubnetRange = "10.0.1.0/24"
)

func main() {
	tests := []metav1alpha1.CompositionTest{
		// The shipped examples.
		exampleTest("test-network-with-postgresql-db", "examples/network-xr-with-pg-db.yaml", postgres("10.0.2.0/24")),
		exampleTest("test-network-with-mysql-db", "examples/network-xr-with-mysql-db.yaml", mysql("10.0.2.0/24")),
		exampleTest("test-network-without-db", "examples/network-xr.yaml"),
		exampleTest("test-network-with-multiple-dbs", "examples/network-xr-with-multiple-dbs.yaml",
			postgres("10.0.2.0/24"), mysql("10.0.3.0/24")),

		// Only the parameters without a default: the XRD adds the others.
		inlineTest("test-network-defaults", xr("example", "default", map[string]any{"id": "minimal", "region": "westus"}),
			map[string]any{
				"addressRange":       defaultAddressRange,
				"generalSubnetRange": defaultGeneralSubnetRange,
				"managementPolicies": []any{"*"},
				"providerConfigName": "default",
			},
			defaultNetwork("minimal")),

		// Every parameter at a value that is neither its default nor in an example.
		inlineTest("test-network-custom-values",
			xr("custom-xr", "network-team", map[string]any{
				"id":                 "custom-id",
				"region":             "northeurope",
				"addressRange":       "10.20.0.0/16",
				"generalSubnetRange": "10.20.1.0/24",
				"databaseSubnets": []any{
					map[string]any{"serviceType": "mysql", "addressRange": "10.20.2.0/24"},
					map[string]any{"serviceType": "postgres", "addressRange": "10.20.3.0/24"},
				},
				"managementPolicies": []any{"Observe"},
				"providerConfigName": "other",
			}), nil,
			network{
				namespace:          "network-team",
				id:                 "custom-id",
				region:             "northeurope",
				addressRange:       "10.20.0.0/16",
				generalSubnetRange: "10.20.1.0/24",
				databaseSubnets:    []databaseSubnet{mysql("10.20.2.0/24"), postgres("10.20.3.0/24")},
				managementPolicies: []string{"Observe"},
				providerConfigName: "other",
			}),

		// Empty ranges fall back to the default ranges.
		inlineTest("test-network-empty-ranges",
			xr("example", "default", map[string]any{
				"id": "empty-ranges", "region": "westus", "addressRange": "", "generalSubnetRange": "",
			}), nil,
			defaultNetwork("empty-ranges")),

		// Empty management policies and an empty provider config name are passed on as they are.
		inlineTest("test-network-empty-policies-and-provider-config",
			xr("example", "default", map[string]any{
				"id":                 "empty-config",
				"region":             "westus",
				"databaseSubnets":    []any{map[string]any{"serviceType": "postgres", "addressRange": "10.0.2.0/24"}},
				"managementPolicies": []any{},
				"providerConfigName": "",
			}), nil,
			network{
				namespace:          "default",
				id:                 "empty-config",
				region:             "westus",
				addressRange:       defaultAddressRange,
				generalSubnetRange: defaultGeneralSubnetRange,
				databaseSubnets:    []databaseSubnet{postgres("10.0.2.0/24")},
				managementPolicies: []string{},
				providerConfigName: "",
			}),

		// An empty list of database subnets renders like its absence.
		inlineTest("test-network-empty-database-subnets",
			xr("example", "default", map[string]any{"id": "empty-dbs", "region": "westus", "databaseSubnets": []any{}}), nil,
			defaultNetwork("empty-dbs")),

		// The position in databaseSubnets names the subnet, not its service type or range.
		inlineTest("test-network-database-subnet-order",
			xr("example", "default", map[string]any{
				"id":     "ordered",
				"region": "westus",
				"databaseSubnets": []any{
					map[string]any{"serviceType": "postgres", "addressRange": "10.0.9.0/24"},
					map[string]any{"serviceType": "postgres", "addressRange": "10.0.4.0/24"},
				},
			}), nil,
			defaultNetwork("ordered", postgres("10.0.9.0/24"), postgres("10.0.4.0/24"))),
	}
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// exampleTest renders a shipped example. The examples differ only in their
// database subnets.
func exampleTest(name, xrPath string, subnets ...databaseSubnet) metav1alpha1.CompositionTest {
	parameters := map[string]any{
		"id":                 "ref-azure-network-from-xr",
		"region":             "westus",
		"addressRange":       "10.0.0.0/16",
		"generalSubnetRange": "10.0.1.0/24",
		"managementPolicies": []any{"*"},
		"providerConfigName": "default",
	}
	if len(subnets) > 0 {
		var list []any
		for _, s := range subnets {
			list = append(list, map[string]any{"serviceType": s.serviceType, "addressRange": s.addressRange})
		}
		parameters["databaseSubnets"] = list
	}
	test := compositionTest(name, xr("ref-azure-network", "default", parameters), defaultNetwork("ref-azure-network-from-xr", subnets...))
	test.Spec.XrPath = ptr.To(xrPath)
	return test
}

// inlineTest renders xr with nothing else set. defaulted are the parameters the
// XRD adds to it.
func inlineTest(name string, xr, defaulted map[string]any, want network) metav1alpha1.CompositionTest {
	parameters := maps.Clone(parametersOf(xr))
	maps.Copy(parameters, defaulted)
	rendered := maps.Clone(xr)
	rendered["spec"] = map[string]any{"parameters": parameters}
	test := compositionTest(name, rendered, want)
	test.Spec.Xr = ptr.To(metav1alpha1.CompositionTestSpecXr(xr))
	return test
}

// compositionTest expects the XR as rendered and exactly the resources of want.
// The caller sets the XR that is rendered.
func compositionTest(name string, rendered map[string]any, want network) metav1alpha1.CompositionTest {
	resources := want.resources()
	// An expectation ignores resources it doesn't name, so the count catches a surplus one.
	composite := maps.Clone(rendered)
	composite["spec"] = map[string]any{
		"parameters": parametersOf(rendered),
		"crossplane": map[string]any{"(length(resourceRefs))": len(resources)},
	}
	assert := []metav1alpha1.CompositionTestSpecAssertResourcesItem{composite}
	for _, r := range resources {
		assert = append(assert, r)
	}
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			AssertResources: &assert,
			CompositionPath: ptr.To(compositionPath),
			XrdPath:         ptr.To(xrdPath),
			TimeoutSeconds:  ptr.To(120),
			Validate:        ptr.To(false),
		},
	}
}

func xr(name, namespace string, parameters map[string]any) map[string]any {
	return map[string]any{
		"apiVersion": "azure.platform.upbound.io/v1alpha1",
		"kind":       "Network",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"spec":       map[string]any{"parameters": parameters},
	}
}

func parametersOf(xr map[string]any) map[string]any {
	return xr["spec"].(map[string]any)["parameters"].(map[string]any)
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
