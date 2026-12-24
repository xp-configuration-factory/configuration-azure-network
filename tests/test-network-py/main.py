from .model.io.upbound.dev.meta.compositiontest import v1alpha1 as compositiontest
from .model.io.k8s.apimachinery.pkg.apis.meta import v1 as k8s
from .model.io.upbound.platform.azure.network import v1alpha1 as networkxr
from .model.io.upbound.m.azure.resourcegroup import v1beta1 as rgv1beta1
from .model.io.upbound.m.azure.network.virtualnetwork import v1beta1 as vnetv1beta1
from .model.io.upbound.m.azure.network.subnet import v1beta1 as subnetv1beta1

DEFAULT_ADDRESS_RANGE = "10.0.0.0/16"
DEFAULT_GENERAL_SUBNET_RANGE = "10.0.1.0/24"


def composed(expected, namespace="default"):
    """
    Dump an expected composed resource and pin its identity.

    The composition resource name equals the name: a change to it makes Crossplane replace the
    resource. No external name is set. The namespace is the XR's: Crossplane sets it, whatever
    the function returns.
    """
    manifest = expected.model_dump(exclude_unset=True, by_alias=True)
    metadata = manifest["metadata"]
    metadata["namespace"] = namespace
    metadata["annotations"] = {"crossplane.io/composition-resource-name": metadata["name"]}
    # Not under annotations: an expression there turns off matching by annotation.
    metadata['(annotations."crossplane.io/external-name" == null)'] = True
    return manifest


def composite(expected, resources):
    """Dump the expected Network and pin how many resources it composes: a surplus one fails."""
    manifest = expected.model_dump(exclude_unset=True, by_alias=True)
    manifest["spec"]["crossplane"] = {"(length(resourceRefs))": resources}
    return manifest


# Test 1: Network with PostgreSQL database subnet
test_network_with_postgresql_db = compositiontest.CompositionTest(
    metadata=k8s.ObjectMeta(
        name="test-network-with-postgresql-db",
    ),
    spec=compositiontest.Spec(
        assertResources=[
            # The Network composite resource
            composite(networkxr.Network(
                apiVersion="azure.platform.upbound.io/v1alpha1",
                kind="Network",
                metadata=k8s.ObjectMeta(name="ref-azure-network"),
                spec=networkxr.Spec(
                    parameters=networkxr.Parameters(
                        id="ref-azure-network-from-xr",
                        region="westus",
                        addressRange="10.0.0.0/16",
                        generalSubnetRange="10.0.1.0/24",
                        databaseSubnets=[
                            networkxr.DatabaseSubnet(
                                addressRange="10.0.2.0/24",
                                serviceType="postgres"
                            )
                        ],
                        managementPolicies=["*"],
                        providerConfigName="default"
                    )
                )
            ), resources=4),

            # Resource Group
            composed(rgv1beta1.ResourceGroup(
                apiVersion="azure.m.upbound.io/v1beta1",
                kind="ResourceGroup",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-rg",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr"
                    }
                ),
                spec=rgv1beta1.Spec(
                    forProvider=rgv1beta1.ForProvider(
                        location="westus"
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=rgv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # Virtual Network
            composed(vnetv1beta1.VirtualNetwork(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="VirtualNetwork",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-vnet",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr"
                    }
                ),
                spec=vnetv1beta1.Spec(
                    forProvider=vnetv1beta1.ForProvider(
                        location="westus",
                        addressSpace=["10.0.0.0/16"],
                        resourceGroupNameSelector=vnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=vnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # General Subnet
            composed(subnetv1beta1.Subnet(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="Subnet",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-sn",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr",
                        "azure.platform.upbound.io/subnet-service-type": "general"
                    }
                ),
                spec=subnetv1beta1.Spec(
                    forProvider=subnetv1beta1.ForProvider(
                        addressPrefixes=["10.0.1.0/24"],
                        resourceGroupNameSelector=subnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        ),
                        serviceEndpoints=["Microsoft.Sql"],
                        virtualNetworkNameSelector=subnetv1beta1.VirtualNetworkNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=subnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # Database Subnet with PostgreSQL delegation
            composed(subnetv1beta1.Subnet(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="Subnet",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-db-sn-0",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr",
                        "azure.platform.upbound.io/subnet-service-type": "postgres"
                    }
                ),
                spec=subnetv1beta1.Spec(
                    forProvider=subnetv1beta1.ForProvider(
                        addressPrefixes=["10.0.2.0/24"],
                        delegation=[
                            subnetv1beta1.DelegationItem(
                                name="fs",
                                serviceDelegation=subnetv1beta1.ServiceDelegation(
                                    actions=["Microsoft.Network/virtualNetworks/subnets/join/action"],
                                    name="Microsoft.DBforPostgreSQL/flexibleServers"
                                )
                            )
                        ],
                        resourceGroupNameSelector=subnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        ),
                        serviceEndpoints=["Microsoft.Storage"],
                        virtualNetworkNameSelector=subnetv1beta1.VirtualNetworkNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=subnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            ))
        ],
        compositionPath="apis/networks/composition.yaml",
        xrPath="examples/network-xr-with-pg-db.yaml",
        xrdPath="apis/networks/definition.yaml",
        timeoutSeconds=120,
        validate=False
    )
)

# Test 2: Network with MySQL database subnet
test_network_with_mysql_db = compositiontest.CompositionTest(
    metadata=k8s.ObjectMeta(
        name="test-network-with-mysql-db",
    ),
    spec=compositiontest.Spec(
        assertResources=[
            # The Network composite resource
            composite(networkxr.Network(
                apiVersion="azure.platform.upbound.io/v1alpha1",
                kind="Network",
                metadata=k8s.ObjectMeta(name="ref-azure-network"),
                spec=networkxr.Spec(
                    parameters=networkxr.Parameters(
                        id="ref-azure-network-from-xr",
                        region="westus",
                        addressRange="10.0.0.0/16",
                        generalSubnetRange="10.0.1.0/24",
                        databaseSubnets=[
                            networkxr.DatabaseSubnet(
                                addressRange="10.0.2.0/24",
                                serviceType="mysql"
                            )
                        ],
                        managementPolicies=["*"],
                        providerConfigName="default"
                    )
                )
            ), resources=4),

            # Resource Group
            composed(rgv1beta1.ResourceGroup(
                apiVersion="azure.m.upbound.io/v1beta1",
                kind="ResourceGroup",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-rg",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr"
                    }
                ),
                spec=rgv1beta1.Spec(
                    forProvider=rgv1beta1.ForProvider(
                        location="westus"
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=rgv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # Virtual Network
            composed(vnetv1beta1.VirtualNetwork(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="VirtualNetwork",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-vnet",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr"
                    }
                ),
                spec=vnetv1beta1.Spec(
                    forProvider=vnetv1beta1.ForProvider(
                        location="westus",
                        addressSpace=["10.0.0.0/16"],
                        resourceGroupNameSelector=vnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=vnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # General Subnet
            composed(subnetv1beta1.Subnet(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="Subnet",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-sn",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr",
                        "azure.platform.upbound.io/subnet-service-type": "general"
                    }
                ),
                spec=subnetv1beta1.Spec(
                    forProvider=subnetv1beta1.ForProvider(
                        addressPrefixes=["10.0.1.0/24"],
                        resourceGroupNameSelector=subnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        ),
                        serviceEndpoints=["Microsoft.Sql"],
                        virtualNetworkNameSelector=subnetv1beta1.VirtualNetworkNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=subnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # Database Subnet with MySQL delegation
            composed(subnetv1beta1.Subnet(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="Subnet",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-db-sn-0",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr",
                        "azure.platform.upbound.io/subnet-service-type": "mysql"
                    }
                ),
                spec=subnetv1beta1.Spec(
                    forProvider=subnetv1beta1.ForProvider(
                        addressPrefixes=["10.0.2.0/24"],
                        delegation=[
                            subnetv1beta1.DelegationItem(
                                name="fs",
                                serviceDelegation=subnetv1beta1.ServiceDelegation(
                                    actions=["Microsoft.Network/virtualNetworks/subnets/join/action"],
                                    name="Microsoft.DBforMySQL/flexibleServers"
                                )
                            )
                        ],
                        resourceGroupNameSelector=subnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        ),
                        serviceEndpoints=["Microsoft.Storage"],
                        virtualNetworkNameSelector=subnetv1beta1.VirtualNetworkNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=subnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            ))
        ],
        compositionPath="apis/networks/composition.yaml",
        xrPath="examples/network-xr-with-mysql-db.yaml",
        xrdPath="apis/networks/definition.yaml",
        timeoutSeconds=120,
        validate=False
    )
)

# Test 3: Network without database subnets
test_network_without_db = compositiontest.CompositionTest(
    metadata=k8s.ObjectMeta(
        name="test-network-without-db",
    ),
    spec=compositiontest.Spec(
        assertResources=[
            # The Network composite resource
            composite(networkxr.Network(
                apiVersion="azure.platform.upbound.io/v1alpha1",
                kind="Network",
                metadata=k8s.ObjectMeta(name="ref-azure-network"),
                spec=networkxr.Spec(
                    parameters=networkxr.Parameters(
                        id="ref-azure-network-from-xr",
                        region="westus",
                        addressRange="10.0.0.0/16",
                        generalSubnetRange="10.0.1.0/24",
                        managementPolicies=["*"],
                        providerConfigName="default"
                    )
                )
            ), resources=3),

            # Resource Group
            composed(rgv1beta1.ResourceGroup(
                apiVersion="azure.m.upbound.io/v1beta1",
                kind="ResourceGroup",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-rg",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr"
                    }
                ),
                spec=rgv1beta1.Spec(
                    forProvider=rgv1beta1.ForProvider(
                        location="westus"
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=rgv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # Virtual Network
            composed(vnetv1beta1.VirtualNetwork(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="VirtualNetwork",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-vnet",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr"
                    }
                ),
                spec=vnetv1beta1.Spec(
                    forProvider=vnetv1beta1.ForProvider(
                        location="westus",
                        addressSpace=["10.0.0.0/16"],
                        resourceGroupNameSelector=vnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=vnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # General Subnet
            composed(subnetv1beta1.Subnet(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="Subnet",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-sn",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr",
                        "azure.platform.upbound.io/subnet-service-type": "general"
                    }
                ),
                spec=subnetv1beta1.Spec(
                    forProvider=subnetv1beta1.ForProvider(
                        addressPrefixes=["10.0.1.0/24"],
                        resourceGroupNameSelector=subnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        ),
                        serviceEndpoints=["Microsoft.Sql"],
                        virtualNetworkNameSelector=subnetv1beta1.VirtualNetworkNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=subnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            ))
        ],
        compositionPath="apis/networks/composition.yaml",
        xrPath="examples/network-xr.yaml",
        xrdPath="apis/networks/definition.yaml",
        timeoutSeconds=120,
        validate=False
    )
)

# Test 4: Network with multiple database subnets
test_network_with_multiple_dbs = compositiontest.CompositionTest(
    metadata=k8s.ObjectMeta(
        name="test-network-with-multiple-dbs",
    ),
    spec=compositiontest.Spec(
        assertResources=[
            # The Network composite resource
            composite(networkxr.Network(
                apiVersion="azure.platform.upbound.io/v1alpha1",
                kind="Network",
                metadata=k8s.ObjectMeta(name="ref-azure-network"),
                spec=networkxr.Spec(
                    parameters=networkxr.Parameters(
                        id="ref-azure-network-from-xr",
                        region="westus",
                        addressRange="10.0.0.0/16",
                        generalSubnetRange="10.0.1.0/24",
                        databaseSubnets=[
                            networkxr.DatabaseSubnet(
                                addressRange="10.0.2.0/24",
                                serviceType="postgres"
                            ),
                            networkxr.DatabaseSubnet(
                                addressRange="10.0.3.0/24",
                                serviceType="mysql"
                            )
                        ],
                        managementPolicies=["*"],
                        providerConfigName="default"
                    )
                )
            ), resources=5),

            # Resource Group
            composed(rgv1beta1.ResourceGroup(
                apiVersion="azure.m.upbound.io/v1beta1",
                kind="ResourceGroup",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-rg",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr"
                    }
                ),
                spec=rgv1beta1.Spec(
                    forProvider=rgv1beta1.ForProvider(
                        location="westus"
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=rgv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # Virtual Network
            composed(vnetv1beta1.VirtualNetwork(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="VirtualNetwork",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-vnet",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr"
                    }
                ),
                spec=vnetv1beta1.Spec(
                    forProvider=vnetv1beta1.ForProvider(
                        location="westus",
                        addressSpace=["10.0.0.0/16"],
                        resourceGroupNameSelector=vnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=vnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # General Subnet
            composed(subnetv1beta1.Subnet(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="Subnet",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-sn",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr",
                        "azure.platform.upbound.io/subnet-service-type": "general"
                    }
                ),
                spec=subnetv1beta1.Spec(
                    forProvider=subnetv1beta1.ForProvider(
                        addressPrefixes=["10.0.1.0/24"],
                        resourceGroupNameSelector=subnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        ),
                        serviceEndpoints=["Microsoft.Sql"],
                        virtualNetworkNameSelector=subnetv1beta1.VirtualNetworkNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=subnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # Database Subnet with PostgreSQL delegation
            composed(subnetv1beta1.Subnet(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="Subnet",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-db-sn-0",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr",
                        "azure.platform.upbound.io/subnet-service-type": "postgres"
                    }
                ),
                spec=subnetv1beta1.Spec(
                    forProvider=subnetv1beta1.ForProvider(
                        addressPrefixes=["10.0.2.0/24"],
                        delegation=[
                            subnetv1beta1.DelegationItem(
                                name="fs",
                                serviceDelegation=subnetv1beta1.ServiceDelegation(
                                    actions=["Microsoft.Network/virtualNetworks/subnets/join/action"],
                                    name="Microsoft.DBforPostgreSQL/flexibleServers"
                                )
                            )
                        ],
                        resourceGroupNameSelector=subnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        ),
                        serviceEndpoints=["Microsoft.Storage"],
                        virtualNetworkNameSelector=subnetv1beta1.VirtualNetworkNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=subnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            )),

            # Database Subnet with MySQL delegation
            composed(subnetv1beta1.Subnet(
                apiVersion="network.azure.m.upbound.io/v1beta1",
                kind="Subnet",
                metadata=k8s.ObjectMeta(
                    name="ref-azure-network-from-xr-db-sn-1",
                    labels={
                        "azure.platform.upbound.io/network-id": "ref-azure-network-from-xr",
                        "azure.platform.upbound.io/subnet-service-type": "mysql"
                    }
                ),
                spec=subnetv1beta1.Spec(
                    forProvider=subnetv1beta1.ForProvider(
                        addressPrefixes=["10.0.3.0/24"],
                        delegation=[
                            subnetv1beta1.DelegationItem(
                                name="fs",
                                serviceDelegation=subnetv1beta1.ServiceDelegation(
                                    actions=["Microsoft.Network/virtualNetworks/subnets/join/action"],
                                    name="Microsoft.DBforMySQL/flexibleServers"
                                )
                            )
                        ],
                        resourceGroupNameSelector=subnetv1beta1.ResourceGroupNameSelector(
                            matchControllerRef=True
                        ),
                        serviceEndpoints=["Microsoft.Storage"],
                        virtualNetworkNameSelector=subnetv1beta1.VirtualNetworkNameSelector(
                            matchControllerRef=True
                        )
                    ),
                    managementPolicies=["*"],
                    providerConfigRef=subnetv1beta1.ProviderConfigRef(
                        kind="ProviderConfig",
                        name="default"
                    )
                )
            ))
        ],
        compositionPath="apis/networks/composition.yaml",
        xrPath="examples/network-xr-with-multiple-dbs.yaml",
        xrdPath="apis/networks/definition.yaml",
        timeoutSeconds=120,
        validate=False
    )
)


def expected_resources(id, region, address_range, general_subnet_range, database_subnets=(),
                       management_policies=("*",), provider_config_name="default",
                       namespace="default"):
    """
    The resources a Network composes. database_subnets is a list of
    (service type, address range, delegated service).
    """
    management_policies = list(management_policies)
    provider_config_ref = {"kind": "ProviderConfig", "name": provider_config_name}
    selector = {"matchControllerRef": True}

    def metadata(suffix, **labels):
        return k8s.ObjectMeta(
            name=f"{id}-{suffix}",
            labels={"azure.platform.upbound.io/network-id": id} | labels
        )

    def subnet(suffix, service_type, **for_provider):
        return subnetv1beta1.Subnet(
            apiVersion="network.azure.m.upbound.io/v1beta1",
            kind="Subnet",
            metadata=metadata(
                suffix, **{"azure.platform.upbound.io/subnet-service-type": service_type}
            ),
            spec=subnetv1beta1.Spec(
                forProvider=subnetv1beta1.ForProvider(
                    resourceGroupNameSelector=selector,
                    virtualNetworkNameSelector=selector,
                    **for_provider
                ),
                managementPolicies=management_policies,
                providerConfigRef=provider_config_ref
            )
        )

    expected = [
        rgv1beta1.ResourceGroup(
            apiVersion="azure.m.upbound.io/v1beta1",
            kind="ResourceGroup",
            metadata=metadata("rg"),
            spec=rgv1beta1.Spec(
                forProvider=rgv1beta1.ForProvider(location=region),
                managementPolicies=management_policies,
                providerConfigRef=provider_config_ref
            )
        ),
        vnetv1beta1.VirtualNetwork(
            apiVersion="network.azure.m.upbound.io/v1beta1",
            kind="VirtualNetwork",
            metadata=metadata("vnet"),
            spec=vnetv1beta1.Spec(
                forProvider=vnetv1beta1.ForProvider(
                    location=region,
                    addressSpace=[address_range],
                    resourceGroupNameSelector=selector
                ),
                managementPolicies=management_policies,
                providerConfigRef=provider_config_ref
            )
        ),
        subnet(
            "sn", "general",
            addressPrefixes=[general_subnet_range],
            serviceEndpoints=["Microsoft.Sql"]
        ),
    ]
    for index, (service_type, subnet_range, delegated_service) in enumerate(database_subnets):
        expected.append(subnet(
            f"db-sn-{index}", service_type,
            addressPrefixes=[subnet_range],
            delegation=[{
                "name": "fs",
                "serviceDelegation": {
                    "actions": ["Microsoft.Network/virtualNetworks/subnets/join/action"],
                    "name": delegated_service
                }
            }],
            serviceEndpoints=["Microsoft.Storage"]
        ))
    return [composed(manifest, namespace) for manifest in expected]


def network_test(name, parameters, resources, defaulted=None, xr_name="example",
                 namespace="default"):
    """
    Render an inline Network with these parameters and nothing else set. defaulted are the
    parameters the XRD adds to them.
    """
    network = {
        "apiVersion": "azure.platform.upbound.io/v1alpha1",
        "kind": "Network",
        "metadata": {"name": xr_name, "namespace": namespace},
    }
    return compositiontest.CompositionTest(
        metadata=k8s.ObjectMeta(name=name),
        spec=compositiontest.Spec(
            assertResources=[
                network | {"spec": {
                    "parameters": parameters | (defaulted or {}),
                    "crossplane": {"(length(resourceRefs))": len(resources)}
                }},
                *resources
            ],
            compositionPath="apis/networks/composition.yaml",
            xr=network | {"spec": {"parameters": parameters}},
            xrdPath="apis/networks/definition.yaml",
            timeoutSeconds=120,
            validate=False
        )
    )


# Test 5: Only the parameters without a default
test_network_defaults = network_test(
    "test-network-defaults",
    parameters={"id": "minimal", "region": "westus"},
    defaulted={
        "addressRange": DEFAULT_ADDRESS_RANGE,
        "generalSubnetRange": DEFAULT_GENERAL_SUBNET_RANGE,
        "managementPolicies": ["*"],
        "providerConfigName": "default"
    },
    resources=expected_resources(
        "minimal", "westus", DEFAULT_ADDRESS_RANGE, DEFAULT_GENERAL_SUBNET_RANGE
    )
)

# Test 6: Every parameter at a value that is neither its default nor in an example
test_network_custom_values = network_test(
    "test-network-custom-values",
    xr_name="custom-xr",
    namespace="network-team",
    parameters={
        "id": "custom-id",
        "region": "northeurope",
        "addressRange": "10.20.0.0/16",
        "generalSubnetRange": "10.20.1.0/24",
        "databaseSubnets": [
            {"serviceType": "mysql", "addressRange": "10.20.2.0/24"},
            {"serviceType": "postgres", "addressRange": "10.20.3.0/24"}
        ],
        "managementPolicies": ["Observe"],
        "providerConfigName": "other"
    },
    resources=expected_resources(
        "custom-id", "northeurope", "10.20.0.0/16", "10.20.1.0/24",
        database_subnets=[
            ("mysql", "10.20.2.0/24", "Microsoft.DBforMySQL/flexibleServers"),
            ("postgres", "10.20.3.0/24", "Microsoft.DBforPostgreSQL/flexibleServers")
        ],
        management_policies=["Observe"],
        provider_config_name="other",
        namespace="network-team"
    )
)

# Test 7: Empty ranges fall back to the default ranges
test_network_empty_ranges = network_test(
    "test-network-empty-ranges",
    parameters={
        "id": "empty-ranges",
        "region": "westus",
        "addressRange": "",
        "generalSubnetRange": ""
    },
    resources=expected_resources(
        "empty-ranges", "westus", DEFAULT_ADDRESS_RANGE, DEFAULT_GENERAL_SUBNET_RANGE
    )
)

# Test 8: Empty management policies and an empty provider config name are passed on as they are
test_network_empty_policies_and_provider_config = network_test(
    "test-network-empty-policies-and-provider-config",
    parameters={
        "id": "empty-config",
        "region": "westus",
        "databaseSubnets": [{"serviceType": "postgres", "addressRange": "10.0.2.0/24"}],
        "managementPolicies": [],
        "providerConfigName": ""
    },
    resources=expected_resources(
        "empty-config", "westus", DEFAULT_ADDRESS_RANGE, DEFAULT_GENERAL_SUBNET_RANGE,
        database_subnets=[
            ("postgres", "10.0.2.0/24", "Microsoft.DBforPostgreSQL/flexibleServers")
        ],
        management_policies=[],
        provider_config_name=""
    )
)

# Test 9: An empty list of database subnets renders like its absence
test_network_empty_database_subnets = network_test(
    "test-network-empty-database-subnets",
    parameters={"id": "empty-dbs", "region": "westus", "databaseSubnets": []},
    resources=expected_resources(
        "empty-dbs", "westus", DEFAULT_ADDRESS_RANGE, DEFAULT_GENERAL_SUBNET_RANGE
    )
)

# Test 10: The position in databaseSubnets names the subnet, not its service type or range
test_network_database_subnet_order = network_test(
    "test-network-database-subnet-order",
    parameters={
        "id": "ordered",
        "region": "westus",
        "databaseSubnets": [
            {"serviceType": "postgres", "addressRange": "10.0.9.0/24"},
            {"serviceType": "postgres", "addressRange": "10.0.4.0/24"}
        ]
    },
    resources=expected_resources(
        "ordered", "westus", DEFAULT_ADDRESS_RANGE, DEFAULT_GENERAL_SUBNET_RANGE,
        database_subnets=[
            ("postgres", "10.0.9.0/24", "Microsoft.DBforPostgreSQL/flexibleServers"),
            ("postgres", "10.0.4.0/24", "Microsoft.DBforPostgreSQL/flexibleServers")
        ]
    )
)
