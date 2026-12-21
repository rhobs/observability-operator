# API Reference

Packages:

- [monitoring.rhobs/v1alpha1](#monitoringrhobsv1alpha1)
- [observability.openshift.io/v1alpha1](#observabilityopenshiftiov1alpha1)

# monitoring.rhobs/v1alpha1

Resource Types:

- [MonitoringStack](#monitoringstack)

- [ThanosQuerier](#thanosquerier)




## MonitoringStack
<sup><sup>[↩ Parent](#monitoringrhobsv1alpha1 )</sup></sup>






MonitoringStack is the Schema for the monitoringstacks API

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
      <td><b>apiVersion</b></td>
      <td>string</td>
      <td>monitoring.rhobs/v1alpha1</td>
      <td>true</td>
      </tr>
      <tr>
      <td><b>kind</b></td>
      <td>string</td>
      <td>MonitoringStack</td>
      <td>true</td>
      </tr>
      <tr>
      <td><b><a href="https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.20/#objectmeta-v1-meta">metadata</a></b></td>
      <td>object</td>
      <td>Refer to the Kubernetes API documentation for the fields of the `metadata` field.</td>
      <td>true</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspec">spec</a></b></td>
        <td>object</td>
        <td>
          MonitoringStackSpec is the specification for desired Monitoring Stack<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackstatus">status</a></b></td>
        <td>object</td>
        <td>
          MonitoringStackStatus defines the observed state of MonitoringStack.
It should always be reconstructable from the state of the cluster and/or outside world.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec
<sup><sup>[↩ Parent](#monitoringstack)</sup></sup>



MonitoringStackSpec is the specification for desired Monitoring Stack

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecalertmanagerconfig">alertmanagerConfig</a></b></td>
        <td>object</td>
        <td>
          Define Alertmanager config<br/>
          <br/>
            <i>Default</i>: map[disabled:false]<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>createClusterRoleBindings</b></td>
        <td>enum</td>
        <td>
          CreateClusterRoleBindings for a Monitoring Stack Resource
If a NamespaceSelector is given, the controller can create a
ClusterRoleBinding for the Prometheus and Alertmanager
ServiceAccounts. This allows the
ServiceAccount access to all namespaces, allowing the
ServiceDiscovery to work across namespaces out of the
box. However by impersonating this ServiceAccount a user could elevate
their access in unintended ways.
To avoid this set CreateClusterRoleBindings to NoClusterRoleBindings. Note
that admins must create the needed namespaced RoleBindings manually
so that endpoint discovery works as expected.<br/>
          <br/>
            <i>Enum</i>: CreateClusterRoleBindings, NoClusterRoleBindings<br/>
            <i>Default</i>: CreateClusterRoleBindings<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>logLevel</b></td>
        <td>enum</td>
        <td>
          Loglevel set log levels of configured components<br/>
          <br/>
            <i>Enum</i>: debug, info, warn, error<br/>
            <i>Default</i>: info<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecnamespaceselector">namespaceSelector</a></b></td>
        <td>object</td>
        <td>
          Namespace selector for Monitoring Stack Resources.
To monitor everything, set to empty map selector. E.g. namespaceSelector: {}.
To monitor resources in the namespace where Monitoring Stack was created in, set to null. E.g. namespaceSelector:.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>nodeSelector</b></td>
        <td>map[string]string</td>
        <td>
          Define node selector for Monitoring Stack Pods.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfig">prometheusConfig</a></b></td>
        <td>object</td>
        <td>
          Define prometheus config<br/>
          <br/>
            <i>Default</i>: map[replicas:2]<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecresourceselector">resourceSelector</a></b></td>
        <td>object</td>
        <td>
          Label selector for Monitoring Stack Resources.
To monitor everything, set to empty map selector. E.g. resourceSelector: {}.
To disable service discovery, set to null. E.g. resourceSelector:.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecresources">resources</a></b></td>
        <td>object</td>
        <td>
          Define resources requests and limits for the Prometheus container.<br/>
          <br/>
            <i>Default</i>: map[limits:map[cpu:500m memory:512Mi] requests:map[cpu:100m memory:256Mi]]<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>retention</b></td>
        <td>string</td>
        <td>
          Time duration to retain data for. Default is '120h', and the value must
match the regular expression `[0-9]+(ms|s|m|h|d|w|y)` (milliseconds
seconds minutes hours days weeks years).

When both retention and retentionSize are defined, whichever triggers
first will be applied.<br/>
          <br/>
            <i>Default</i>: 120h<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>retentionSize</b></td>
        <td>string</td>
        <td>
          retentionSize defines the maximum number of bytes used by the Prometheus
data. By default the size is unlimited.

When both retention and retentionSize are defined, whichever triggers
first will be applied.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspectolerationsindex">tolerations</a></b></td>
        <td>[]object</td>
        <td>
          Define tolerations for Monitoring Stack Pods.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.alertmanagerConfig
<sup><sup>[↩ Parent](#monitoringstackspec)</sup></sup>



Define Alertmanager config

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>disabled</b></td>
        <td>boolean</td>
        <td>
          Disables the deployment of Alertmanager.<br/>
          <br/>
            <i>Default</i>: false<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecalertmanagerconfigmatcherstrategy">matcherStrategy</a></b></td>
        <td>object</td>
        <td>
          Define how AlertmanagerConfig objects process incoming alerts.<br/>
          <br/>
            <i>Default</i>: map[type:None]<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>replicas</b></td>
        <td>integer</td>
        <td>
          Number of replicas/pods to deploy for Alertmanager.<br/>
          <br/>
            <i>Format</i>: int32<br/>
            <i>Default</i>: 2<br/>
            <i>Minimum</i>: 0<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecalertmanagerconfigresources">resources</a></b></td>
        <td>object</td>
        <td>
          Define resources requests and limits for the Alertmanager container.<br/>
          <br/>
            <i>Default</i>: map[limits:map[cpu:250m memory:256Mi] requests:map[cpu:50m memory:128Mi]]<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecalertmanagerconfigwebtlsconfig">webTLSConfig</a></b></td>
        <td>object</td>
        <td>
          Configure TLS options for the Alertmanager web server.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.alertmanagerConfig.matcherStrategy
<sup><sup>[↩ Parent](#monitoringstackspecalertmanagerconfig)</sup></sup>



Define how AlertmanagerConfig objects process incoming alerts.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>type</b></td>
        <td>enum</td>
        <td>
          Type defines the strategy used by AlertmanagerConfig objects to match
alerts in the routes and inhibition rules.
With OnNamespace, routes only match alerts with a namespace label
equal to the namespace of the AlertmanagerConfig.
With OnNamespaceExceptForAlertmanagerNamespace, routes behave like
OnNamespace but AlertmanagerConfig resources in the Alertmanager's
own namespace match all alerts.
With None, routes match all incoming alerts regardless of namespace.<br/>
          <br/>
            <i>Enum</i>: OnNamespace, OnNamespaceExceptForAlertmanagerNamespace, None<br/>
            <i>Default</i>: None<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.alertmanagerConfig.resources
<sup><sup>[↩ Parent](#monitoringstackspecalertmanagerconfig)</sup></sup>



Define resources requests and limits for the Alertmanager container.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecalertmanagerconfigresourcesclaimsindex">claims</a></b></td>
        <td>[]object</td>
        <td>
          Claims lists the names of resources, defined in spec.resourceClaims,
that are used by this container.

This is an alpha field and requires enabling the
DynamicResourceAllocation feature gate.

This field is immutable. It can only be set for containers.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>limits</b></td>
        <td>map[string]int or string</td>
        <td>
          Limits describes the maximum amount of compute resources allowed.
More info: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>requests</b></td>
        <td>map[string]int or string</td>
        <td>
          Requests describes the minimum amount of compute resources required.
If Requests is omitted for a container, it defaults to Limits if that is explicitly specified,
otherwise to an implementation-defined value. Requests cannot exceed Limits.
More info: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.alertmanagerConfig.resources.claims[index]
<sup><sup>[↩ Parent](#monitoringstackspecalertmanagerconfigresources)</sup></sup>



ResourceClaim references one entry in PodSpec.ResourceClaims.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name must match the name of one entry in pod.spec.resourceClaims of
the Pod where this field is used. It makes that resource available
inside a container.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>request</b></td>
        <td>string</td>
        <td>
          Request is the name chosen for a request in the referenced claim.
If empty, everything from the claim is made available, otherwise
only the result of this request.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.alertmanagerConfig.webTLSConfig
<sup><sup>[↩ Parent](#monitoringstackspecalertmanagerconfig)</sup></sup>



Configure TLS options for the Alertmanager web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecalertmanagerconfigwebtlsconfigcertificate">certificate</a></b></td>
        <td>object</td>
        <td>
          Reference to the TLS public certificate for the web server.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecalertmanagerconfigwebtlsconfigcertificateauthority">certificateAuthority</a></b></td>
        <td>object</td>
        <td>
          Reference to the root Certificate Authority used to verify the web server's certificate.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecalertmanagerconfigwebtlsconfigprivatekey">privateKey</a></b></td>
        <td>object</td>
        <td>
          Reference to the TLS private key for the web server.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.alertmanagerConfig.webTLSConfig.certificate
<sup><sup>[↩ Parent](#monitoringstackspecalertmanagerconfigwebtlsconfig)</sup></sup>



Reference to the TLS public certificate for the web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.alertmanagerConfig.webTLSConfig.certificateAuthority
<sup><sup>[↩ Parent](#monitoringstackspecalertmanagerconfigwebtlsconfig)</sup></sup>



Reference to the root Certificate Authority used to verify the web server's certificate.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.alertmanagerConfig.webTLSConfig.privateKey
<sup><sup>[↩ Parent](#monitoringstackspecalertmanagerconfigwebtlsconfig)</sup></sup>



Reference to the TLS private key for the web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.namespaceSelector
<sup><sup>[↩ Parent](#monitoringstackspec)</sup></sup>



Namespace selector for Monitoring Stack Resources.
To monitor everything, set to empty map selector. E.g. namespaceSelector: {}.
To monitor resources in the namespace where Monitoring Stack was created in, set to null. E.g. namespaceSelector:.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecnamespaceselectormatchexpressionsindex">matchExpressions</a></b></td>
        <td>[]object</td>
        <td>
          matchExpressions is a list of label selector requirements. The requirements are ANDed.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>matchLabels</b></td>
        <td>map[string]string</td>
        <td>
          matchLabels is a map of {key,value} pairs. A single {key,value} in the matchLabels
map is equivalent to an element of matchExpressions, whose key field is "key", the
operator is "In", and the values array contains only "value". The requirements are ANDed.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.namespaceSelector.matchExpressions[index]
<sup><sup>[↩ Parent](#monitoringstackspecnamespaceselector)</sup></sup>



A label selector requirement is a selector that contains values, a key, and an operator that
relates the key and values.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          key is the label key that the selector applies to.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>operator</b></td>
        <td>string</td>
        <td>
          operator represents a key's relationship to a set of values.
Valid operators are In, NotIn, Exists and DoesNotExist.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>values</b></td>
        <td>[]string</td>
        <td>
          values is an array of string values. If the operator is In or NotIn,
the values array must be non-empty. If the operator is Exists or DoesNotExist,
the values array must be empty. This array is replaced during a strategic
merge patch.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig
<sup><sup>[↩ Parent](#monitoringstackspec)</sup></sup>



Define prometheus config

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>enableOtlpHttpReceiver</b></td>
        <td>boolean</td>
        <td>
          Enable Prometheus to accept OpenTelemetry Metrics via the otlp/http protocol.
Defaults to the value of `false`.
The resulting endpoint is /api/v1/otlp/v1/metrics.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>enableRemoteWriteReceiver</b></td>
        <td>boolean</td>
        <td>
          Enable Prometheus to be used as a receiver for the Prometheus remote write protocol. Defaults to the value of `false`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>externalLabels</b></td>
        <td>map[string]string</td>
        <td>
          Define ExternalLabels for prometheus<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigpersistentvolumeclaim">persistentVolumeClaim</a></b></td>
        <td>object</td>
        <td>
          Define persistent volume claim for prometheus<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindex">remoteWrite</a></b></td>
        <td>[]object</td>
        <td>
          Define remote write for prometheus<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>replicas</b></td>
        <td>integer</td>
        <td>
          Number of replicas/pods to deploy for a Prometheus deployment.<br/>
          <br/>
            <i>Format</i>: int32<br/>
            <i>Default</i>: 2<br/>
            <i>Minimum</i>: 0<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>scrapeInterval</b></td>
        <td>string</td>
        <td>
          Default interval between scrapes.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigthanosresources">thanosResources</a></b></td>
        <td>object</td>
        <td>
          Define resources requests and limits for the Thanos sidecar container.<br/>
          <br/>
            <i>Default</i>: map[limits:map[cpu:250m memory:256Mi] requests:map[cpu:50m memory:128Mi]]<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigwebtlsconfig">webTLSConfig</a></b></td>
        <td>object</td>
        <td>
          Configure TLS options for the Prometheus web server.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.persistentVolumeClaim
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfig)</sup></sup>



Define persistent volume claim for prometheus

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>accessModes</b></td>
        <td>[]string</td>
        <td>
          accessModes contains the desired access modes the volume should have.
More info: https://kubernetes.io/docs/concepts/storage/persistent-volumes#access-modes-1<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigpersistentvolumeclaimdatasource">dataSource</a></b></td>
        <td>object</td>
        <td>
          dataSource field can be used to specify either:
* An existing VolumeSnapshot object (snapshot.storage.k8s.io/VolumeSnapshot)
* An existing PVC (PersistentVolumeClaim)
If the provisioner or an external controller can support the specified data source,
it will create a new volume based on the contents of the specified data source.
When the AnyVolumeDataSource feature gate is enabled, dataSource contents will be copied to dataSourceRef,
and dataSourceRef contents will be copied to dataSource when dataSourceRef.namespace is not specified.
If the namespace is specified, then dataSourceRef will not be copied to dataSource.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigpersistentvolumeclaimdatasourceref">dataSourceRef</a></b></td>
        <td>object</td>
        <td>
          dataSourceRef specifies the object from which to populate the volume with data, if a non-empty
volume is desired. This may be any object from a non-empty API group (non
core object) or a PersistentVolumeClaim object.
When this field is specified, volume binding will only succeed if the type of
the specified object matches some installed volume populator or dynamic
provisioner.
This field will replace the functionality of the dataSource field and as such
if both fields are non-empty, they must have the same value. For backwards
compatibility, when namespace isn't specified in dataSourceRef,
both fields (dataSource and dataSourceRef) will be set to the same
value automatically if one of them is empty and the other is non-empty.
When namespace is specified in dataSourceRef,
dataSource isn't set to the same value and must be empty.
There are three important differences between dataSource and dataSourceRef:
* While dataSource only allows two specific types of objects, dataSourceRef
  allows any non-core object, as well as PersistentVolumeClaim objects.
* While dataSource ignores disallowed values (dropping them), dataSourceRef
  preserves all values, and generates an error if a disallowed value is
  specified.
* While dataSource only allows local objects, dataSourceRef allows objects
  in any namespaces.
(Beta) Using this field requires the AnyVolumeDataSource feature gate to be enabled.
(Alpha) Using the namespace field of dataSourceRef requires the CrossNamespaceVolumeDataSource feature gate to be enabled.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigpersistentvolumeclaimresources">resources</a></b></td>
        <td>object</td>
        <td>
          resources represents the minimum resources the volume should have.
If RecoverVolumeExpansionFailure feature is enabled users are allowed to specify resource requirements
that are lower than previous value but must still be higher than capacity recorded in the
status field of the claim.
More info: https://kubernetes.io/docs/concepts/storage/persistent-volumes#resources<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigpersistentvolumeclaimselector">selector</a></b></td>
        <td>object</td>
        <td>
          selector is a label query over volumes to consider for binding.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>storageClassName</b></td>
        <td>string</td>
        <td>
          storageClassName is the name of the StorageClass required by the claim.
More info: https://kubernetes.io/docs/concepts/storage/persistent-volumes#class-1<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>volumeAttributesClassName</b></td>
        <td>string</td>
        <td>
          volumeAttributesClassName may be used to set the VolumeAttributesClass used by this claim.
If specified, the CSI driver will create or update the volume with the attributes defined
in the corresponding VolumeAttributesClass. This has a different purpose than storageClassName,
it can be changed after the claim is created. An empty string value means that no VolumeAttributesClass
will be applied to the claim but it's not allowed to reset this field to empty string once it is set.
If unspecified and the PersistentVolumeClaim is unbound, the default VolumeAttributesClass
will be set by the persistentvolume controller if it exists.
If the resource referred to by volumeAttributesClass does not exist, this PersistentVolumeClaim will be
set to a Pending state, as reflected by the modifyVolumeStatus field, until such as a resource
exists.
More info: https://kubernetes.io/docs/concepts/storage/volume-attributes-classes/
(Beta) Using this field requires the VolumeAttributesClass feature gate to be enabled (off by default).<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>volumeMode</b></td>
        <td>string</td>
        <td>
          volumeMode defines what type of volume is required by the claim.
Value of Filesystem is implied when not included in claim spec.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>volumeName</b></td>
        <td>string</td>
        <td>
          volumeName is the binding reference to the PersistentVolume backing this claim.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.persistentVolumeClaim.dataSource
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigpersistentvolumeclaim)</sup></sup>



dataSource field can be used to specify either:
* An existing VolumeSnapshot object (snapshot.storage.k8s.io/VolumeSnapshot)
* An existing PVC (PersistentVolumeClaim)
If the provisioner or an external controller can support the specified data source,
it will create a new volume based on the contents of the specified data source.
When the AnyVolumeDataSource feature gate is enabled, dataSource contents will be copied to dataSourceRef,
and dataSourceRef contents will be copied to dataSource when dataSourceRef.namespace is not specified.
If the namespace is specified, then dataSourceRef will not be copied to dataSource.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>kind</b></td>
        <td>string</td>
        <td>
          Kind is the type of resource being referenced<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name is the name of resource being referenced<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>apiGroup</b></td>
        <td>string</td>
        <td>
          APIGroup is the group for the resource being referenced.
If APIGroup is not specified, the specified Kind must be in the core API group.
For any other third-party types, APIGroup is required.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.persistentVolumeClaim.dataSourceRef
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigpersistentvolumeclaim)</sup></sup>



dataSourceRef specifies the object from which to populate the volume with data, if a non-empty
volume is desired. This may be any object from a non-empty API group (non
core object) or a PersistentVolumeClaim object.
When this field is specified, volume binding will only succeed if the type of
the specified object matches some installed volume populator or dynamic
provisioner.
This field will replace the functionality of the dataSource field and as such
if both fields are non-empty, they must have the same value. For backwards
compatibility, when namespace isn't specified in dataSourceRef,
both fields (dataSource and dataSourceRef) will be set to the same
value automatically if one of them is empty and the other is non-empty.
When namespace is specified in dataSourceRef,
dataSource isn't set to the same value and must be empty.
There are three important differences between dataSource and dataSourceRef:
* While dataSource only allows two specific types of objects, dataSourceRef
  allows any non-core object, as well as PersistentVolumeClaim objects.
* While dataSource ignores disallowed values (dropping them), dataSourceRef
  preserves all values, and generates an error if a disallowed value is
  specified.
* While dataSource only allows local objects, dataSourceRef allows objects
  in any namespaces.
(Beta) Using this field requires the AnyVolumeDataSource feature gate to be enabled.
(Alpha) Using the namespace field of dataSourceRef requires the CrossNamespaceVolumeDataSource feature gate to be enabled.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>kind</b></td>
        <td>string</td>
        <td>
          Kind is the type of resource being referenced<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name is the name of resource being referenced<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>apiGroup</b></td>
        <td>string</td>
        <td>
          APIGroup is the group for the resource being referenced.
If APIGroup is not specified, the specified Kind must be in the core API group.
For any other third-party types, APIGroup is required.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>namespace</b></td>
        <td>string</td>
        <td>
          Namespace is the namespace of resource being referenced
Note that when a namespace is specified, a gateway.networking.k8s.io/ReferenceGrant object is required in the referent namespace to allow that namespace's owner to accept the reference. See the ReferenceGrant documentation for details.
(Alpha) This field requires the CrossNamespaceVolumeDataSource feature gate to be enabled.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.persistentVolumeClaim.resources
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigpersistentvolumeclaim)</sup></sup>



resources represents the minimum resources the volume should have.
If RecoverVolumeExpansionFailure feature is enabled users are allowed to specify resource requirements
that are lower than previous value but must still be higher than capacity recorded in the
status field of the claim.
More info: https://kubernetes.io/docs/concepts/storage/persistent-volumes#resources

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>limits</b></td>
        <td>map[string]int or string</td>
        <td>
          Limits describes the maximum amount of compute resources allowed.
More info: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>requests</b></td>
        <td>map[string]int or string</td>
        <td>
          Requests describes the minimum amount of compute resources required.
If Requests is omitted for a container, it defaults to Limits if that is explicitly specified,
otherwise to an implementation-defined value. Requests cannot exceed Limits.
More info: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.persistentVolumeClaim.selector
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigpersistentvolumeclaim)</sup></sup>



selector is a label query over volumes to consider for binding.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigpersistentvolumeclaimselectormatchexpressionsindex">matchExpressions</a></b></td>
        <td>[]object</td>
        <td>
          matchExpressions is a list of label selector requirements. The requirements are ANDed.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>matchLabels</b></td>
        <td>map[string]string</td>
        <td>
          matchLabels is a map of {key,value} pairs. A single {key,value} in the matchLabels
map is equivalent to an element of matchExpressions, whose key field is "key", the
operator is "In", and the values array contains only "value". The requirements are ANDed.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.persistentVolumeClaim.selector.matchExpressions[index]
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigpersistentvolumeclaimselector)</sup></sup>



A label selector requirement is a selector that contains values, a key, and an operator that
relates the key and values.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          key is the label key that the selector applies to.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>operator</b></td>
        <td>string</td>
        <td>
          operator represents a key's relationship to a set of values.
Valid operators are In, NotIn, Exists and DoesNotExist.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>values</b></td>
        <td>[]string</td>
        <td>
          values is an array of string values. If the operator is In or NotIn,
the values array must be non-empty. If the operator is Exists or DoesNotExist,
the values array must be empty. This array is replaced during a strategic
merge patch.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index]
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfig)</sup></sup>



RemoteWriteSpec defines the configuration to write samples from Prometheus
to a remote endpoint.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>url</b></td>
        <td>string</td>
        <td>
          The URL of the endpoint to send samples to.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexauthorization">authorization</a></b></td>
        <td>object</td>
        <td>
          Authorization section for the URL.

It requires Prometheus >= v2.26.0 or Thanos >= v0.24.0.

Cannot be set at the same time as `sigv4`, `basicAuth`, `oauth2`, or `azureAd`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexazuread">azureAd</a></b></td>
        <td>object</td>
        <td>
          AzureAD for the URL.

It requires Prometheus >= v2.45.0 or Thanos >= v0.31.0.

Cannot be set at the same time as `authorization`, `basicAuth`, `oauth2`, or `sigv4`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexbasicauth">basicAuth</a></b></td>
        <td>object</td>
        <td>
          BasicAuth configuration for the URL.

Cannot be set at the same time as `sigv4`, `authorization`, `oauth2`, or `azureAd`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>bearerToken</b></td>
        <td>string</td>
        <td>
          *Warning: this field shouldn't be used because the token value appears
in clear-text. Prefer using `authorization`.*

Deprecated: this will be removed in a future release.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>bearerTokenFile</b></td>
        <td>string</td>
        <td>
          File from which to read bearer token for the URL.

Deprecated: this will be removed in a future release. Prefer using `authorization`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>enableHTTP2</b></td>
        <td>boolean</td>
        <td>
          Whether to enable HTTP2.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>followRedirects</b></td>
        <td>boolean</td>
        <td>
          Configure whether HTTP requests follow HTTP 3xx redirects.

It requires Prometheus >= v2.26.0 or Thanos >= v0.24.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>headers</b></td>
        <td>map[string]string</td>
        <td>
          Custom HTTP headers to be sent along with each remote write request.
Be aware that headers that are set by Prometheus itself can't be overwritten.

It requires Prometheus >= v2.25.0 or Thanos >= v0.24.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>messageVersion</b></td>
        <td>enum</td>
        <td>
          The Remote Write message's version to use when writing to the endpoint.

`Version1.0` corresponds to the `prometheus.WriteRequest` protobuf message introduced in Remote Write 1.0.
`Version2.0` corresponds to the `io.prometheus.write.v2.Request` protobuf message introduced in Remote Write 2.0.

When `Version2.0` is selected, Prometheus will automatically be
configured to append the metadata of scraped metrics to the WAL.

Before setting this field, consult with your remote storage provider
what message version it supports.

It requires Prometheus >= v2.54.0 or Thanos >= v0.37.0.<br/>
          <br/>
            <i>Enum</i>: V1.0, V2.0<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexmetadataconfig">metadataConfig</a></b></td>
        <td>object</td>
        <td>
          MetadataConfig configures the sending of series metadata to the remote storage.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the remote write queue, it must be unique if specified. The
name is used in metrics and logging in order to differentiate queues.

It requires Prometheus >= v2.15.0 or Thanos >= 0.24.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>noProxy</b></td>
        <td>string</td>
        <td>
          `noProxy` is a comma-separated string that can contain IPs, CIDR notation, domain names
that should be excluded from proxying. IP and domain names can
contain port numbers.

It requires Prometheus >= v2.43.0, Alertmanager >= v0.25.0 or Thanos >= v0.32.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2">oauth2</a></b></td>
        <td>object</td>
        <td>
          OAuth2 configuration for the URL.

It requires Prometheus >= v2.27.0 or Thanos >= v0.24.0.

Cannot be set at the same time as `sigv4`, `authorization`, `basicAuth`, or `azureAd`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexproxyconnectheaderkeyindex">proxyConnectHeader</a></b></td>
        <td>map[string][]object</td>
        <td>
          ProxyConnectHeader optionally specifies headers to send to
proxies during CONNECT requests.

It requires Prometheus >= v2.43.0, Alertmanager >= v0.25.0 or Thanos >= v0.32.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>proxyFromEnvironment</b></td>
        <td>boolean</td>
        <td>
          Whether to use the proxy configuration defined by environment variables (HTTP_PROXY, HTTPS_PROXY, and NO_PROXY).

It requires Prometheus >= v2.43.0, Alertmanager >= v0.25.0 or Thanos >= v0.32.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>proxyUrl</b></td>
        <td>string</td>
        <td>
          `proxyURL` defines the HTTP proxy server to use.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexqueueconfig">queueConfig</a></b></td>
        <td>object</td>
        <td>
          QueueConfig allows tuning of the remote write queue parameters.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>remoteTimeout</b></td>
        <td>string</td>
        <td>
          Timeout for requests to the remote write endpoint.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>roundRobinDNS</b></td>
        <td>boolean</td>
        <td>
          When enabled:
    - The remote-write mechanism will resolve the hostname via DNS.
    - It will randomly select one of the resolved IP addresses and connect to it.

When disabled (default behavior):
    - The Go standard library will handle hostname resolution.
    - It will attempt connections to each resolved IP address sequentially.

Note: The connection timeout applies to the entire resolution and connection process.
      If disabled, the timeout is distributed across all connection attempts.

It requires Prometheus >= v3.1.0 or Thanos >= v0.38.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>sendExemplars</b></td>
        <td>boolean</td>
        <td>
          Enables sending of exemplars over remote write. Note that
exemplar-storage itself must be enabled using the `spec.enableFeatures`
option for exemplars to be scraped in the first place.

It requires Prometheus >= v2.27.0 or Thanos >= v0.24.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>sendNativeHistograms</b></td>
        <td>boolean</td>
        <td>
          Enables sending of native histograms, also known as sparse histograms
over remote write.

It requires Prometheus >= v2.40.0 or Thanos >= v0.30.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexsigv4">sigv4</a></b></td>
        <td>object</td>
        <td>
          Sigv4 allows to configures AWS's Signature Verification 4 for the URL.

It requires Prometheus >= v2.26.0 or Thanos >= v0.24.0.

Cannot be set at the same time as `authorization`, `basicAuth`, `oauth2`, or `azureAd`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindextlsconfig">tlsConfig</a></b></td>
        <td>object</td>
        <td>
          TLS Config to use for the URL.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexwriterelabelconfigsindex">writeRelabelConfigs</a></b></td>
        <td>[]object</td>
        <td>
          The list of remote write relabel configurations.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].authorization
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



Authorization section for the URL.

It requires Prometheus >= v2.26.0 or Thanos >= v0.24.0.

Cannot be set at the same time as `sigv4`, `basicAuth`, `oauth2`, or `azureAd`.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexauthorizationcredentials">credentials</a></b></td>
        <td>object</td>
        <td>
          Selects a key of a Secret in the namespace that contains the credentials for authentication.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>credentialsFile</b></td>
        <td>string</td>
        <td>
          File to read a secret from, mutually exclusive with `credentials`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>type</b></td>
        <td>string</td>
        <td>
          Defines the authentication type. The value is case-insensitive.

"Basic" is not a supported value.

Default: "Bearer"<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].authorization.credentials
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexauthorization)</sup></sup>



Selects a key of a Secret in the namespace that contains the credentials for authentication.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].azureAd
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



AzureAD for the URL.

It requires Prometheus >= v2.45.0 or Thanos >= v0.31.0.

Cannot be set at the same time as `authorization`, `basicAuth`, `oauth2`, or `sigv4`.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>cloud</b></td>
        <td>enum</td>
        <td>
          The Azure Cloud. Options are 'AzurePublic', 'AzureChina', or 'AzureGovernment'.<br/>
          <br/>
            <i>Enum</i>: AzureChina, AzureGovernment, AzurePublic<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexazureadmanagedidentity">managedIdentity</a></b></td>
        <td>object</td>
        <td>
          ManagedIdentity defines the Azure User-assigned Managed identity.
Cannot be set at the same time as `oauth` or `sdk`.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexazureadoauth">oauth</a></b></td>
        <td>object</td>
        <td>
          OAuth defines the oauth config that is being used to authenticate.
Cannot be set at the same time as `managedIdentity` or `sdk`.

It requires Prometheus >= v2.48.0 or Thanos >= v0.31.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexazureadsdk">sdk</a></b></td>
        <td>object</td>
        <td>
          SDK defines the Azure SDK config that is being used to authenticate.
See https://learn.microsoft.com/en-us/azure/developer/go/azure-sdk-authentication
Cannot be set at the same time as `oauth` or `managedIdentity`.

It requires Prometheus >= v2.52.0 or Thanos >= v0.36.0.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].azureAd.managedIdentity
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexazuread)</sup></sup>



ManagedIdentity defines the Azure User-assigned Managed identity.
Cannot be set at the same time as `oauth` or `sdk`.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>clientId</b></td>
        <td>string</td>
        <td>
          The client id<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].azureAd.oauth
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexazuread)</sup></sup>



OAuth defines the oauth config that is being used to authenticate.
Cannot be set at the same time as `managedIdentity` or `sdk`.

It requires Prometheus >= v2.48.0 or Thanos >= v0.31.0.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>clientId</b></td>
        <td>string</td>
        <td>
          `clientID` is the clientId of the Azure Active Directory application that is being used to authenticate.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexazureadoauthclientsecret">clientSecret</a></b></td>
        <td>object</td>
        <td>
          `clientSecret` specifies a key of a Secret containing the client secret of the Azure Active Directory application that is being used to authenticate.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>tenantId</b></td>
        <td>string</td>
        <td>
          `tenantId` is the tenant ID of the Azure Active Directory application that is being used to authenticate.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].azureAd.oauth.clientSecret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexazureadoauth)</sup></sup>



`clientSecret` specifies a key of a Secret containing the client secret of the Azure Active Directory application that is being used to authenticate.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].azureAd.sdk
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexazuread)</sup></sup>



SDK defines the Azure SDK config that is being used to authenticate.
See https://learn.microsoft.com/en-us/azure/developer/go/azure-sdk-authentication
Cannot be set at the same time as `oauth` or `managedIdentity`.

It requires Prometheus >= v2.52.0 or Thanos >= v0.36.0.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>tenantId</b></td>
        <td>string</td>
        <td>
          `tenantId` is the tenant ID of the azure active directory application that is being used to authenticate.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].basicAuth
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



BasicAuth configuration for the URL.

Cannot be set at the same time as `sigv4`, `authorization`, `oauth2`, or `azureAd`.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexbasicauthpassword">password</a></b></td>
        <td>object</td>
        <td>
          `password` specifies a key of a Secret containing the password for
authentication.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexbasicauthusername">username</a></b></td>
        <td>object</td>
        <td>
          `username` specifies a key of a Secret containing the username for
authentication.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].basicAuth.password
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexbasicauth)</sup></sup>



`password` specifies a key of a Secret containing the password for
authentication.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].basicAuth.username
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexbasicauth)</sup></sup>



`username` specifies a key of a Secret containing the username for
authentication.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].metadataConfig
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



MetadataConfig configures the sending of series metadata to the remote storage.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>maxSamplesPerSend</b></td>
        <td>integer</td>
        <td>
          MaxSamplesPerSend is the maximum number of metadata samples per send.

It requires Prometheus >= v2.29.0.<br/>
          <br/>
            <i>Format</i>: int32<br/>
            <i>Minimum</i>: -1<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>send</b></td>
        <td>boolean</td>
        <td>
          Defines whether metric metadata is sent to the remote storage or not.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>sendInterval</b></td>
        <td>string</td>
        <td>
          Defines how frequently metric metadata is sent to the remote storage.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



OAuth2 configuration for the URL.

It requires Prometheus >= v2.27.0 or Thanos >= v0.24.0.

Cannot be set at the same time as `sigv4`, `authorization`, `basicAuth`, or `azureAd`.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2clientid">clientId</a></b></td>
        <td>object</td>
        <td>
          `clientId` specifies a key of a Secret or ConfigMap containing the
OAuth2 client's ID.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2clientsecret">clientSecret</a></b></td>
        <td>object</td>
        <td>
          `clientSecret` specifies a key of a Secret containing the OAuth2
client's secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>tokenUrl</b></td>
        <td>string</td>
        <td>
          `tokenURL` configures the URL to fetch the token from.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>endpointParams</b></td>
        <td>map[string]string</td>
        <td>
          `endpointParams` configures the HTTP parameters to append to the token
URL.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>noProxy</b></td>
        <td>string</td>
        <td>
          `noProxy` is a comma-separated string that can contain IPs, CIDR notation, domain names
that should be excluded from proxying. IP and domain names can
contain port numbers.

It requires Prometheus >= v2.43.0, Alertmanager >= v0.25.0 or Thanos >= v0.32.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2proxyconnectheaderkeyindex">proxyConnectHeader</a></b></td>
        <td>map[string][]object</td>
        <td>
          ProxyConnectHeader optionally specifies headers to send to
proxies during CONNECT requests.

It requires Prometheus >= v2.43.0, Alertmanager >= v0.25.0 or Thanos >= v0.32.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>proxyFromEnvironment</b></td>
        <td>boolean</td>
        <td>
          Whether to use the proxy configuration defined by environment variables (HTTP_PROXY, HTTPS_PROXY, and NO_PROXY).

It requires Prometheus >= v2.43.0, Alertmanager >= v0.25.0 or Thanos >= v0.32.0.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>proxyUrl</b></td>
        <td>string</td>
        <td>
          `proxyURL` defines the HTTP proxy server to use.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>scopes</b></td>
        <td>[]string</td>
        <td>
          `scopes` defines the OAuth2 scopes used for the token request.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfig">tlsConfig</a></b></td>
        <td>object</td>
        <td>
          TLS configuration to use when connecting to the OAuth2 server.
It requires Prometheus >= v2.43.0.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.clientId
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2)</sup></sup>



`clientId` specifies a key of a Secret or ConfigMap containing the
OAuth2 client's ID.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2clientidconfigmap">configMap</a></b></td>
        <td>object</td>
        <td>
          ConfigMap containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2clientidsecret">secret</a></b></td>
        <td>object</td>
        <td>
          Secret containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.clientId.configMap
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2clientid)</sup></sup>



ConfigMap containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key to select.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the ConfigMap or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.clientId.secret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2clientid)</sup></sup>



Secret containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.clientSecret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2)</sup></sup>



`clientSecret` specifies a key of a Secret containing the OAuth2
client's secret.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.proxyConnectHeader[key][index]
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2)</sup></sup>



SecretKeySelector selects a key of a Secret.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.tlsConfig
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2)</sup></sup>



TLS configuration to use when connecting to the OAuth2 server.
It requires Prometheus >= v2.43.0.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigca">ca</a></b></td>
        <td>object</td>
        <td>
          Certificate authority used when verifying server certificates.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigcert">cert</a></b></td>
        <td>object</td>
        <td>
          Client certificate to present when doing client-authentication.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>insecureSkipVerify</b></td>
        <td>boolean</td>
        <td>
          Disable target certificate validation.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigkeysecret">keySecret</a></b></td>
        <td>object</td>
        <td>
          Secret containing the client key file for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>maxVersion</b></td>
        <td>enum</td>
        <td>
          Maximum acceptable TLS version.

It requires Prometheus >= v2.41.0 or Thanos >= v0.31.0.<br/>
          <br/>
            <i>Enum</i>: TLS10, TLS11, TLS12, TLS13<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>minVersion</b></td>
        <td>enum</td>
        <td>
          Minimum acceptable TLS version.

It requires Prometheus >= v2.35.0 or Thanos >= v0.28.0.<br/>
          <br/>
            <i>Enum</i>: TLS10, TLS11, TLS12, TLS13<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>serverName</b></td>
        <td>string</td>
        <td>
          Used to verify the hostname for the targets.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.tlsConfig.ca
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfig)</sup></sup>



Certificate authority used when verifying server certificates.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigcaconfigmap">configMap</a></b></td>
        <td>object</td>
        <td>
          ConfigMap containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigcasecret">secret</a></b></td>
        <td>object</td>
        <td>
          Secret containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.tlsConfig.ca.configMap
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigca)</sup></sup>



ConfigMap containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key to select.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the ConfigMap or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.tlsConfig.ca.secret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigca)</sup></sup>



Secret containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.tlsConfig.cert
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfig)</sup></sup>



Client certificate to present when doing client-authentication.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigcertconfigmap">configMap</a></b></td>
        <td>object</td>
        <td>
          ConfigMap containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigcertsecret">secret</a></b></td>
        <td>object</td>
        <td>
          Secret containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.tlsConfig.cert.configMap
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigcert)</sup></sup>



ConfigMap containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key to select.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the ConfigMap or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.tlsConfig.cert.secret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfigcert)</sup></sup>



Secret containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].oauth2.tlsConfig.keySecret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexoauth2tlsconfig)</sup></sup>



Secret containing the client key file for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].proxyConnectHeader[key][index]
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



SecretKeySelector selects a key of a Secret.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].queueConfig
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



QueueConfig allows tuning of the remote write queue parameters.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>batchSendDeadline</b></td>
        <td>string</td>
        <td>
          BatchSendDeadline is the maximum time a sample will wait in buffer.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>capacity</b></td>
        <td>integer</td>
        <td>
          Capacity is the number of samples to buffer per shard before we start
dropping them.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>maxBackoff</b></td>
        <td>string</td>
        <td>
          MaxBackoff is the maximum retry delay.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>maxRetries</b></td>
        <td>integer</td>
        <td>
          MaxRetries is the maximum number of times to retry a batch on recoverable errors.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>maxSamplesPerSend</b></td>
        <td>integer</td>
        <td>
          MaxSamplesPerSend is the maximum number of samples per send.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>maxShards</b></td>
        <td>integer</td>
        <td>
          MaxShards is the maximum number of shards, i.e. amount of concurrency.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>minBackoff</b></td>
        <td>string</td>
        <td>
          MinBackoff is the initial retry delay. Gets doubled for every retry.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>minShards</b></td>
        <td>integer</td>
        <td>
          MinShards is the minimum number of shards, i.e. amount of concurrency.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>retryOnRateLimit</b></td>
        <td>boolean</td>
        <td>
          Retry upon receiving a 429 status code from the remote-write storage.

This is an *experimental feature*, it may change in any upcoming release
in a breaking way.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>sampleAgeLimit</b></td>
        <td>string</td>
        <td>
          SampleAgeLimit drops samples older than the limit.
It requires Prometheus >= v2.50.0 or Thanos >= v0.32.0.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].sigv4
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



Sigv4 allows to configures AWS's Signature Verification 4 for the URL.

It requires Prometheus >= v2.26.0 or Thanos >= v0.24.0.

Cannot be set at the same time as `authorization`, `basicAuth`, `oauth2`, or `azureAd`.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexsigv4accesskey">accessKey</a></b></td>
        <td>object</td>
        <td>
          AccessKey is the AWS API key. If not specified, the environment variable
`AWS_ACCESS_KEY_ID` is used.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>profile</b></td>
        <td>string</td>
        <td>
          Profile is the named AWS profile used to authenticate.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>region</b></td>
        <td>string</td>
        <td>
          Region is the AWS region. If blank, the region from the default credentials chain used.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>roleArn</b></td>
        <td>string</td>
        <td>
          RoleArn is the named AWS profile used to authenticate.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindexsigv4secretkey">secretKey</a></b></td>
        <td>object</td>
        <td>
          SecretKey is the AWS API secret. If not specified, the environment
variable `AWS_SECRET_ACCESS_KEY` is used.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].sigv4.accessKey
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexsigv4)</sup></sup>



AccessKey is the AWS API key. If not specified, the environment variable
`AWS_ACCESS_KEY_ID` is used.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].sigv4.secretKey
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindexsigv4)</sup></sup>



SecretKey is the AWS API secret. If not specified, the environment
variable `AWS_SECRET_ACCESS_KEY` is used.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].tlsConfig
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



TLS Config to use for the URL.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindextlsconfigca">ca</a></b></td>
        <td>object</td>
        <td>
          Certificate authority used when verifying server certificates.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>caFile</b></td>
        <td>string</td>
        <td>
          Path to the CA cert in the Prometheus container to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindextlsconfigcert">cert</a></b></td>
        <td>object</td>
        <td>
          Client certificate to present when doing client-authentication.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>certFile</b></td>
        <td>string</td>
        <td>
          Path to the client cert file in the Prometheus container for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>insecureSkipVerify</b></td>
        <td>boolean</td>
        <td>
          Disable target certificate validation.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>keyFile</b></td>
        <td>string</td>
        <td>
          Path to the client key file in the Prometheus container for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindextlsconfigkeysecret">keySecret</a></b></td>
        <td>object</td>
        <td>
          Secret containing the client key file for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>maxVersion</b></td>
        <td>enum</td>
        <td>
          Maximum acceptable TLS version.

It requires Prometheus >= v2.41.0 or Thanos >= v0.31.0.<br/>
          <br/>
            <i>Enum</i>: TLS10, TLS11, TLS12, TLS13<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>minVersion</b></td>
        <td>enum</td>
        <td>
          Minimum acceptable TLS version.

It requires Prometheus >= v2.35.0 or Thanos >= v0.28.0.<br/>
          <br/>
            <i>Enum</i>: TLS10, TLS11, TLS12, TLS13<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>serverName</b></td>
        <td>string</td>
        <td>
          Used to verify the hostname for the targets.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].tlsConfig.ca
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindextlsconfig)</sup></sup>



Certificate authority used when verifying server certificates.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindextlsconfigcaconfigmap">configMap</a></b></td>
        <td>object</td>
        <td>
          ConfigMap containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindextlsconfigcasecret">secret</a></b></td>
        <td>object</td>
        <td>
          Secret containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].tlsConfig.ca.configMap
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindextlsconfigca)</sup></sup>



ConfigMap containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key to select.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the ConfigMap or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].tlsConfig.ca.secret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindextlsconfigca)</sup></sup>



Secret containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].tlsConfig.cert
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindextlsconfig)</sup></sup>



Client certificate to present when doing client-authentication.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindextlsconfigcertconfigmap">configMap</a></b></td>
        <td>object</td>
        <td>
          ConfigMap containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigremotewriteindextlsconfigcertsecret">secret</a></b></td>
        <td>object</td>
        <td>
          Secret containing data to use for the targets.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].tlsConfig.cert.configMap
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindextlsconfigcert)</sup></sup>



ConfigMap containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key to select.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the ConfigMap or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].tlsConfig.cert.secret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindextlsconfigcert)</sup></sup>



Secret containing data to use for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].tlsConfig.keySecret
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindextlsconfig)</sup></sup>



Secret containing the client key file for the targets.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the referent.
This field is effectively required, but due to backwards compatibility is
allowed to be empty. Instances of this type with an empty value here are
almost certainly wrong.
More info: https://kubernetes.io/docs/concepts/overview/working-with-objects/names/#names<br/>
          <br/>
            <i>Default</i>: <br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>optional</b></td>
        <td>boolean</td>
        <td>
          Specify whether the Secret or its key must be defined<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.remoteWrite[index].writeRelabelConfigs[index]
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigremotewriteindex)</sup></sup>



RelabelConfig allows dynamic rewriting of the label set for targets, alerts,
scraped samples and remote write samples.

More info: https://prometheus.io/docs/prometheus/latest/configuration/configuration/#relabel_config

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>action</b></td>
        <td>enum</td>
        <td>
          Action to perform based on the regex matching.

`Uppercase` and `Lowercase` actions require Prometheus >= v2.36.0.
`DropEqual` and `KeepEqual` actions require Prometheus >= v2.41.0.

Default: "Replace"<br/>
          <br/>
            <i>Enum</i>: replace, Replace, keep, Keep, drop, Drop, hashmod, HashMod, labelmap, LabelMap, labeldrop, LabelDrop, labelkeep, LabelKeep, lowercase, Lowercase, uppercase, Uppercase, keepequal, KeepEqual, dropequal, DropEqual<br/>
            <i>Default</i>: replace<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>modulus</b></td>
        <td>integer</td>
        <td>
          Modulus to take of the hash of the source label values.

Only applicable when the action is `HashMod`.<br/>
          <br/>
            <i>Format</i>: int64<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>regex</b></td>
        <td>string</td>
        <td>
          Regular expression against which the extracted value is matched.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>replacement</b></td>
        <td>string</td>
        <td>
          Replacement value against which a Replace action is performed if the
regular expression matches.

Regex capture groups are available.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>separator</b></td>
        <td>string</td>
        <td>
          Separator is the string between concatenated SourceLabels.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>sourceLabels</b></td>
        <td>[]string</td>
        <td>
          The source labels select values from existing labels. Their content is
concatenated using the configured Separator and matched against the
configured regular expression.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>targetLabel</b></td>
        <td>string</td>
        <td>
          Label to which the resulting string is written in a replacement.

It is mandatory for `Replace`, `HashMod`, `Lowercase`, `Uppercase`,
`KeepEqual` and `DropEqual` actions.

Regex capture groups are available.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.thanosResources
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfig)</sup></sup>



Define resources requests and limits for the Thanos sidecar container.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigthanosresourcesclaimsindex">claims</a></b></td>
        <td>[]object</td>
        <td>
          Claims lists the names of resources, defined in spec.resourceClaims,
that are used by this container.

This is an alpha field and requires enabling the
DynamicResourceAllocation feature gate.

This field is immutable. It can only be set for containers.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>limits</b></td>
        <td>map[string]int or string</td>
        <td>
          Limits describes the maximum amount of compute resources allowed.
More info: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>requests</b></td>
        <td>map[string]int or string</td>
        <td>
          Requests describes the minimum amount of compute resources required.
If Requests is omitted for a container, it defaults to Limits if that is explicitly specified,
otherwise to an implementation-defined value. Requests cannot exceed Limits.
More info: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.thanosResources.claims[index]
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigthanosresources)</sup></sup>



ResourceClaim references one entry in PodSpec.ResourceClaims.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name must match the name of one entry in pod.spec.resourceClaims of
the Pod where this field is used. It makes that resource available
inside a container.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>request</b></td>
        <td>string</td>
        <td>
          Request is the name chosen for a request in the referenced claim.
If empty, everything from the claim is made available, otherwise
only the result of this request.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.webTLSConfig
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfig)</sup></sup>



Configure TLS options for the Prometheus web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigwebtlsconfigcertificate">certificate</a></b></td>
        <td>object</td>
        <td>
          Reference to the TLS public certificate for the web server.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigwebtlsconfigcertificateauthority">certificateAuthority</a></b></td>
        <td>object</td>
        <td>
          Reference to the root Certificate Authority used to verify the web server's certificate.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#monitoringstackspecprometheusconfigwebtlsconfigprivatekey">privateKey</a></b></td>
        <td>object</td>
        <td>
          Reference to the TLS private key for the web server.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.webTLSConfig.certificate
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigwebtlsconfig)</sup></sup>



Reference to the TLS public certificate for the web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.webTLSConfig.certificateAuthority
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigwebtlsconfig)</sup></sup>



Reference to the root Certificate Authority used to verify the web server's certificate.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.prometheusConfig.webTLSConfig.privateKey
<sup><sup>[↩ Parent](#monitoringstackspecprometheusconfigwebtlsconfig)</sup></sup>



Reference to the TLS private key for the web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.resourceSelector
<sup><sup>[↩ Parent](#monitoringstackspec)</sup></sup>



Label selector for Monitoring Stack Resources.
To monitor everything, set to empty map selector. E.g. resourceSelector: {}.
To disable service discovery, set to null. E.g. resourceSelector:.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecresourceselectormatchexpressionsindex">matchExpressions</a></b></td>
        <td>[]object</td>
        <td>
          matchExpressions is a list of label selector requirements. The requirements are ANDed.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>matchLabels</b></td>
        <td>map[string]string</td>
        <td>
          matchLabels is a map of {key,value} pairs. A single {key,value} in the matchLabels
map is equivalent to an element of matchExpressions, whose key field is "key", the
operator is "In", and the values array contains only "value". The requirements are ANDed.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.resourceSelector.matchExpressions[index]
<sup><sup>[↩ Parent](#monitoringstackspecresourceselector)</sup></sup>



A label selector requirement is a selector that contains values, a key, and an operator that
relates the key and values.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          key is the label key that the selector applies to.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>operator</b></td>
        <td>string</td>
        <td>
          operator represents a key's relationship to a set of values.
Valid operators are In, NotIn, Exists and DoesNotExist.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>values</b></td>
        <td>[]string</td>
        <td>
          values is an array of string values. If the operator is In or NotIn,
the values array must be non-empty. If the operator is Exists or DoesNotExist,
the values array must be empty. This array is replaced during a strategic
merge patch.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.resources
<sup><sup>[↩ Parent](#monitoringstackspec)</sup></sup>



Define resources requests and limits for the Prometheus container.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackspecresourcesclaimsindex">claims</a></b></td>
        <td>[]object</td>
        <td>
          Claims lists the names of resources, defined in spec.resourceClaims,
that are used by this container.

This is an alpha field and requires enabling the
DynamicResourceAllocation feature gate.

This field is immutable. It can only be set for containers.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>limits</b></td>
        <td>map[string]int or string</td>
        <td>
          Limits describes the maximum amount of compute resources allowed.
More info: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>requests</b></td>
        <td>map[string]int or string</td>
        <td>
          Requests describes the minimum amount of compute resources required.
If Requests is omitted for a container, it defaults to Limits if that is explicitly specified,
otherwise to an implementation-defined value. Requests cannot exceed Limits.
More info: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.resources.claims[index]
<sup><sup>[↩ Parent](#monitoringstackspecresources)</sup></sup>



ResourceClaim references one entry in PodSpec.ResourceClaims.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name must match the name of one entry in pod.spec.resourceClaims of
the Pod where this field is used. It makes that resource available
inside a container.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>request</b></td>
        <td>string</td>
        <td>
          Request is the name chosen for a request in the referenced claim.
If empty, everything from the claim is made available, otherwise
only the result of this request.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.spec.tolerations[index]
<sup><sup>[↩ Parent](#monitoringstackspec)</sup></sup>



The pod this Toleration is attached to tolerates any taint that matches
the triple <key,value,effect> using the matching operator <operator>.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>effect</b></td>
        <td>string</td>
        <td>
          Effect indicates the taint effect to match. Empty means match all taint effects.
When specified, allowed values are NoSchedule, PreferNoSchedule and NoExecute.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key is the taint key that the toleration applies to. Empty means match all taint keys.
If the key is empty, operator must be Exists; this combination means to match all values and all keys.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>operator</b></td>
        <td>string</td>
        <td>
          Operator represents a key's relationship to the value.
Valid operators are Exists and Equal. Defaults to Equal.
Exists is equivalent to wildcard for value, so that a pod can
tolerate all taints of a particular category.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>tolerationSeconds</b></td>
        <td>integer</td>
        <td>
          TolerationSeconds represents the period of time the toleration (which must be
of effect NoExecute, otherwise this field is ignored) tolerates the taint. By default,
it is not set, which means tolerate the taint forever (do not evict). Zero and
negative values will be treated as 0 (evict immediately) by the system.<br/>
          <br/>
            <i>Format</i>: int64<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>value</b></td>
        <td>string</td>
        <td>
          Value is the taint value the toleration matches to.
If the operator is Exists, the value should be empty, otherwise just a regular string.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### MonitoringStack.status
<sup><sup>[↩ Parent](#monitoringstack)</sup></sup>



MonitoringStackStatus defines the observed state of MonitoringStack.
It should always be reconstructable from the state of the cluster and/or outside world.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#monitoringstackstatusconditionsindex">conditions</a></b></td>
        <td>[]object</td>
        <td>
          Conditions provide status information about the MonitoringStack<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### MonitoringStack.status.conditions[index]
<sup><sup>[↩ Parent](#monitoringstackstatus)</sup></sup>





<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>lastTransitionTime</b></td>
        <td>string</td>
        <td>
          lastTransitionTime is the last time the condition transitioned from one status to another.
This should be when the underlying condition changed.  If that is not known, then using the time when the API field changed is acceptable.<br/>
          <br/>
            <i>Format</i>: date-time<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>message</b></td>
        <td>string</td>
        <td>
          message is a human readable message indicating details about the transition.
This may be an empty string.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>reason</b></td>
        <td>string</td>
        <td>
          reason contains a programmatic identifier indicating the reason for the condition's last transition.
Producers of specific condition types may define expected values and meanings for this field,
and whether the values are considered a guaranteed API.
The value should be a CamelCase string.
This field may not be empty.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>status</b></td>
        <td>enum</td>
        <td>
          status of the condition<br/>
          <br/>
            <i>Enum</i>: True, False, Unknown, Degraded<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>type</b></td>
        <td>string</td>
        <td>
          type of condition in CamelCase or in foo.example.com/CamelCase.
The regex it matches is (dns1123SubdomainFmt/)?(qualifiedNameFmt)<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>observedGeneration</b></td>
        <td>integer</td>
        <td>
          observedGeneration represents the .metadata.generation that the condition was set based upon.
For instance, if .metadata.generation is currently 12, but the .status.conditions[x].observedGeneration is 9, the condition is out of date
with respect to the current state of the instance.<br/>
          <br/>
            <i>Format</i>: int64<br/>
            <i>Minimum</i>: 0<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>

## ThanosQuerier
<sup><sup>[↩ Parent](#monitoringrhobsv1alpha1 )</sup></sup>






ThanosQuerier outlines the Thanos querier components, managed by this stack

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
      <td><b>apiVersion</b></td>
      <td>string</td>
      <td>monitoring.rhobs/v1alpha1</td>
      <td>true</td>
      </tr>
      <tr>
      <td><b>kind</b></td>
      <td>string</td>
      <td>ThanosQuerier</td>
      <td>true</td>
      </tr>
      <tr>
      <td><b><a href="https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.20/#objectmeta-v1-meta">metadata</a></b></td>
      <td>object</td>
      <td>Refer to the Kubernetes API documentation for the fields of the `metadata` field.</td>
      <td>true</td>
      </tr><tr>
        <td><b><a href="#thanosquerierspec">spec</a></b></td>
        <td>object</td>
        <td>
          ThanosQuerierSpec defines a single Thanos Querier instance. This means a
label selector by which Monitoring Stack instances to query are selected, and
an optional namespace selector and a list of replica labels by which to
deduplicate.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>status</b></td>
        <td>object</td>
        <td>
          ThanosQuerierStatus defines the observed state of ThanosQuerier.
It should always be reconstructable from the state of the cluster and/or outside world.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ThanosQuerier.spec
<sup><sup>[↩ Parent](#thanosquerier)</sup></sup>



ThanosQuerierSpec defines a single Thanos Querier instance. This means a
label selector by which Monitoring Stack instances to query are selected, and
an optional namespace selector and a list of replica labels by which to
deduplicate.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#thanosquerierspecselector">selector</a></b></td>
        <td>object</td>
        <td>
          selector is the label selector used to select MonitoringStack
resources.

By default, all resources are matched.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#thanosquerierspecnamespaceselector">namespaceSelector</a></b></td>
        <td>object</td>
        <td>
          namespaceSelector defines in which namespaces the MonitoringStack
resources are discovered from.

By default, resources are only discovered in the current namespace.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>replicaLabels</b></td>
        <td>[]string</td>
        <td>
          replicaLabels is the list of labels used to deduplicate the data between
highly-available replicas.

Thanos Querier is always configured with `prometheus_replica` as replica
label.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#thanosquerierspecwebtlsconfig">webTLSConfig</a></b></td>
        <td>object</td>
        <td>
          webTLSConfig configures the TLS options for the Thanos web server.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ThanosQuerier.spec.selector
<sup><sup>[↩ Parent](#thanosquerierspec)</sup></sup>



selector is the label selector used to select MonitoringStack
resources.

By default, all resources are matched.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#thanosquerierspecselectormatchexpressionsindex">matchExpressions</a></b></td>
        <td>[]object</td>
        <td>
          matchExpressions is a list of label selector requirements. The requirements are ANDed.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>matchLabels</b></td>
        <td>map[string]string</td>
        <td>
          matchLabels is a map of {key,value} pairs. A single {key,value} in the matchLabels
map is equivalent to an element of matchExpressions, whose key field is "key", the
operator is "In", and the values array contains only "value". The requirements are ANDed.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ThanosQuerier.spec.selector.matchExpressions[index]
<sup><sup>[↩ Parent](#thanosquerierspecselector)</sup></sup>



A label selector requirement is a selector that contains values, a key, and an operator that
relates the key and values.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          key is the label key that the selector applies to.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>operator</b></td>
        <td>string</td>
        <td>
          operator represents a key's relationship to a set of values.
Valid operators are In, NotIn, Exists and DoesNotExist.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>values</b></td>
        <td>[]string</td>
        <td>
          values is an array of string values. If the operator is In or NotIn,
the values array must be non-empty. If the operator is Exists or DoesNotExist,
the values array must be empty. This array is replaced during a strategic
merge patch.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ThanosQuerier.spec.namespaceSelector
<sup><sup>[↩ Parent](#thanosquerierspec)</sup></sup>



namespaceSelector defines in which namespaces the MonitoringStack
resources are discovered from.

By default, resources are only discovered in the current namespace.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>any</b></td>
        <td>boolean</td>
        <td>
          Boolean describing whether all namespaces are selected in contrast to a
list restricting them.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>matchNames</b></td>
        <td>[]string</td>
        <td>
          List of namespace names.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ThanosQuerier.spec.webTLSConfig
<sup><sup>[↩ Parent](#thanosquerierspec)</sup></sup>



webTLSConfig configures the TLS options for the Thanos web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#thanosquerierspecwebtlsconfigcertificate">certificate</a></b></td>
        <td>object</td>
        <td>
          Reference to the TLS public certificate for the web server.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#thanosquerierspecwebtlsconfigcertificateauthority">certificateAuthority</a></b></td>
        <td>object</td>
        <td>
          Reference to the root Certificate Authority used to verify the web server's certificate.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#thanosquerierspecwebtlsconfigprivatekey">privateKey</a></b></td>
        <td>object</td>
        <td>
          Reference to the TLS private key for the web server.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ThanosQuerier.spec.webTLSConfig.certificate
<sup><sup>[↩ Parent](#thanosquerierspecwebtlsconfig)</sup></sup>



Reference to the TLS public certificate for the web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ThanosQuerier.spec.webTLSConfig.certificateAuthority
<sup><sup>[↩ Parent](#thanosquerierspecwebtlsconfig)</sup></sup>



Reference to the root Certificate Authority used to verify the web server's certificate.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ThanosQuerier.spec.webTLSConfig.privateKey
<sup><sup>[↩ Parent](#thanosquerierspecwebtlsconfig)</sup></sup>



Reference to the TLS private key for the web server.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          The key of the secret to select from.  Must be a valid secret key.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          The name of the secret in the object's namespace to select from.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>

# observability.openshift.io/v1alpha1

Resource Types:

- [ObservabilityInstaller](#observabilityinstaller)

- [UIPlugin](#uiplugin)




## ObservabilityInstaller
<sup><sup>[↩ Parent](#observabilityopenshiftiov1alpha1 )</sup></sup>






ObservabilityInstaller defines the desired state of the observability stack.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
      <td><b>apiVersion</b></td>
      <td>string</td>
      <td>observability.openshift.io/v1alpha1</td>
      <td>true</td>
      </tr>
      <tr>
      <td><b>kind</b></td>
      <td>string</td>
      <td>ObservabilityInstaller</td>
      <td>true</td>
      </tr>
      <tr>
      <td><b><a href="https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.20/#objectmeta-v1-meta">metadata</a></b></td>
      <td>object</td>
      <td>Refer to the Kubernetes API documentation for the fields of the `metadata` field.</td>
      <td>true</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspec">spec</a></b></td>
        <td>object</td>
        <td>
          Spec defines the desired state of the observability installer.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerstatus">status</a></b></td>
        <td>object</td>
        <td>
          Status of the signal manager.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec
<sup><sup>[↩ Parent](#observabilityinstaller)</sup></sup>



Spec defines the desired state of the observability installer.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilities">capabilities</a></b></td>
        <td>object</td>
        <td>
          Capabilities defines the observability capabilities.
Each capability has to be enabled explicitly.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities
<sup><sup>[↩ Parent](#observabilityinstallerspec)</sup></sup>



Capabilities defines the observability capabilities.
Each capability has to be enabled explicitly.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogging">logging</a></b></td>
        <td>object</td>
        <td>
          Logging defines the logging capabilities.
The logging capability installs a ClusterLogForwarder to collect application and infrastructure logs,
and a LokiStack instance for log storage and querying.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracing">tracing</a></b></td>
        <td>object</td>
        <td>
          Tracing defines the tracing capabilities.
The tracing capability install an OpenTelemetry Operator instance and a Tempo instance.
The Tempo instance is configured with a single tenant called application.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilities)</sup></sup>



Logging defines the logging capabilities.
The logging capability installs a ClusterLogForwarder to collect application and infrastructure logs,
and a LokiStack instance for log storage and querying.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>enabled</b></td>
        <td>boolean</td>
        <td>
          Enabled indicates whether the capability is enabled and whether the operator should deploy an instance.
By default, it is set to false.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistack">lokiStack</a></b></td>
        <td>object</td>
        <td>
          LokiStack configures a LokiStack store for log data.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiesloggingoperators">operators</a></b></td>
        <td>object</td>
        <td>
          Operators defines the operators installation for the capability.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogging)</sup></sup>



LokiStack configures a LokiStack store for log data.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackschemasindex">schemas</a></b></td>
        <td>[]object</td>
        <td>
          Schemas for reading and writing logs. At least one schema is required;
new LokiStacks should use v13 with an effective date of "yesterday".<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>size</b></td>
        <td>enum</td>
        <td>
          Size defines one of the support Loki deployment scale out sizes.<br/>
          <br/>
            <i>Enum</i>: 1x.demo, 1x.pico, 1x.extra-small, 1x.small, 1x.medium<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>storageClassName</b></td>
        <td>string</td>
        <td>
          Storage class name defines the storage class for ingester/querier PVCs.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage">objectStorage</a></b></td>
        <td>object</td>
        <td>
          ObjectStorage configures an object storage bucket.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.schemas[index]
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistack)</sup></sup>



ObjectStorageSchema defines a schema version and the date when it will become effective.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>effectiveDate</b></td>
        <td>string</td>
        <td>
          EffectiveDate contains a date in YYYY-MM-DD format which is interpreted in the UTC time zone.

The configuration always needs at least one schema that is currently valid. This means that when creating a new
LokiStack it is recommended to add a schema with the latest available version and an effective date of "yesterday".
New schema versions added to the configuration always needs to be placed "in the future", so that Loki can start
using it once the day rolls over.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>version</b></td>
        <td>enum</td>
        <td>
          Version for writing and reading logs.<br/>
          <br/>
            <i>Enum</i>: v11, v12, v13<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistack)</sup></sup>



ObjectStorage configures an object storage bucket.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstorageazure">azure</a></b></td>
        <td>object</td>
        <td>
          Azure defines the Azure Blob Storage configuration.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstorageazurewif">azureWIF</a></b></td>
        <td>object</td>
        <td>
          AzureWIF defines the Azure Blob Storage configuration using a Workload Identity Federation.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragegcs">gcs</a></b></td>
        <td>object</td>
        <td>
          GCS defines the Google Cloud Storage configuration.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragegcswif">gcsWIF</a></b></td>
        <td>object</td>
        <td>
          GCSWIF defines the Google Cloud Storage configuration using Workload Identity Federation.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstorages3">s3</a></b></td>
        <td>object</td>
        <td>
          S3 defines the S3 object storage configuration.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstorages3cco">s3CCO</a></b></td>
        <td>object</td>
        <td>
          S3CCO defines the S3 object storage configuration using the Cloud Credential Operator.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstorages3sts">s3STS</a></b></td>
        <td>object</td>
        <td>
          S3STS defines the S3 object storage configuration using short-lived credentials.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragetls">tls</a></b></td>
        <td>object</td>
        <td>
          TLS configuration for reaching the object storage endpoint.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.azure
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage)</sup></sup>



Azure defines the Azure Blob Storage configuration.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstorageazureaccountkeysecret">accountKeySecret</a></b></td>
        <td>object</td>
        <td>
          AccountKey is a reference to a secret containing the account key for the Azure Storage account.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>accountName</b></td>
        <td>string</td>
        <td>
          AccountName is the name of the Azure Storage account.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>container</b></td>
        <td>string</td>
        <td>
          Container is the name of the Azure Blob Storage container.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.azure.accountKeySecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorageazure)</sup></sup>



AccountKey is a reference to a secret containing the account key for the Azure Storage account.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.azureWIF
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage)</sup></sup>



AzureWIF defines the Azure Blob Storage configuration using a Workload Identity Federation.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>accountName</b></td>
        <td>string</td>
        <td>
          AccountName is the name of the Azure Storage account.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>clientID</b></td>
        <td>string</td>
        <td>
          ClientID is the client ID of the Azure Active Directory application.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>container</b></td>
        <td>string</td>
        <td>
          Container is the name of the Azure Blob Storage container.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>tenantID</b></td>
        <td>string</td>
        <td>
          TenantID is the tenant ID of the Azure Active Directory.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>audience</b></td>
        <td>string</td>
        <td>
          Audience is the optional audience for the Azure Workload Identity Federation.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>subscriptionID</b></td>
        <td>string</td>
        <td>
          SubscriptionID is the ID of the Azure subscription holding the workload
identity. Required by logging, ignored by tracing.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.gcs
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage)</sup></sup>



GCS defines the Google Cloud Storage configuration.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the Google Cloud Storage bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragegcskeyjsonsecret">keyJSONSecret</a></b></td>
        <td>object</td>
        <td>
          KeyJSON is the key.json file encoded in a secret.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.gcs.keyJSONSecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragegcs)</sup></sup>



KeyJSON is the key.json file encoded in a secret.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.gcsWIF
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage)</sup></sup>



GCSWIF defines the Google Cloud Storage configuration using Workload Identity Federation.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the Google Cloud Storage bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragegcswifkeyjsonsecret">keyJSONSecret</a></b></td>
        <td>object</td>
        <td>
          KeyJSON is the key.json file encoded in a secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>audience</b></td>
        <td>string</td>
        <td>
          Audience is the optional audience.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.gcsWIF.keyJSONSecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragegcswif)</sup></sup>



KeyJSON is the key.json file encoded in a secret.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.s3
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage)</sup></sup>



S3 defines the S3 object storage configuration.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>accessKeyID</b></td>
        <td>string</td>
        <td>
          AccessKeyID is the access key ID for the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstorages3accesskeysecret">accessKeySecret</a></b></td>
        <td>object</td>
        <td>
          AccessKeySecret is a reference to a secret containing the access key secret for the S3.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>endpoint</b></td>
        <td>string</td>
        <td>
          Endpoint is the S3 endpoint URL.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>region</b></td>
        <td>string</td>
        <td>
          Region is the region where the S3 bucket is located.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.s3.accessKeySecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorages3)</sup></sup>



AccessKeySecret is a reference to a secret containing the access key secret for the S3.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.s3CCO
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage)</sup></sup>



S3CCO defines the S3 object storage configuration using the Cloud Credential Operator.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>region</b></td>
        <td>string</td>
        <td>
          Region is the region where the S3 bucket is located.
Required by logging, optional for tracing.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.s3STS
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage)</sup></sup>



S3STS defines the S3 object storage configuration using short-lived credentials.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>roleARN</b></td>
        <td>string</td>
        <td>
          RoleARN is the ARN of the IAM role to assume for accessing the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>region</b></td>
        <td>string</td>
        <td>
          Region is the region where the S3 bucket is located.
Required by logging, optional for tracing.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.tls
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstorage)</sup></sup>



TLS configuration for reaching the object storage endpoint.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragetlscaconfigmap">caConfigMap</a></b></td>
        <td>object</td>
        <td>
          CAConfigMap is the name of a ConfigMap containing a CA certificate (e.g. service-ca.crt).<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragetlscertsecret">certSecret</a></b></td>
        <td>object</td>
        <td>
          CertSecret is the name of a Secret containing a certificate (e.g. tls.crt).<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragetlskeysecret">keySecret</a></b></td>
        <td>object</td>
        <td>
          KeySecret is the name of a Secret containing a private key (e.g. tls.key).<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>minVersion</b></td>
        <td>string</td>
        <td>
          MinVersion defines the minimum acceptable TLS version. It is not supported for
all capabilities; setting it for an unsupported capability causes reconciliation to fail.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.tls.caConfigMap
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragetls)</sup></sup>



CAConfigMap is the name of a ConfigMap containing a CA certificate (e.g. service-ca.crt).

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.tls.certSecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragetls)</sup></sup>



CertSecret is the name of a Secret containing a certificate (e.g. tls.crt).

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.lokiStack.objectStorage.tls.keySecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogginglokistackobjectstoragetls)</sup></sup>



KeySecret is the name of a Secret containing a private key (e.g. tls.key).

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.logging.operators
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitieslogging)</sup></sup>



Operators defines the operators installation for the capability.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>install</b></td>
        <td>boolean</td>
        <td>
          Install indicates whether the operator(s) used by the capability should be installed via OLM.
When the capability is enabled, the install is set to true, otherwise it is set to false.
This field can be used to install the operator(s) without installing any operands.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilities)</sup></sup>



Tracing defines the tracing capabilities.
The tracing capability install an OpenTelemetry Operator instance and a Tempo instance.
The Tempo instance is configured with a single tenant called application.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>enabled</b></td>
        <td>boolean</td>
        <td>
          Enabled indicates whether the capability is enabled and whether the operator should deploy an instance.
By default, it is set to false.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingoperators">operators</a></b></td>
        <td>object</td>
        <td>
          Operators defines the operators installation for the capability.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorage">storage</a></b></td>
        <td>object</td>
        <td>
          Storage defines the storage for the tracing capability<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.operators
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracing)</sup></sup>



Operators defines the operators installation for the capability.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>install</b></td>
        <td>boolean</td>
        <td>
          Install indicates whether the operator(s) used by the capability should be installed via OLM.
When the capability is enabled, the install is set to true, otherwise it is set to false.
This field can be used to install the operator(s) without installing any operands.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracing)</sup></sup>



Storage defines the storage for the tracing capability

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstorage">objectStorage</a></b></td>
        <td>object</td>
        <td>
          ObjectStorageSpec defines the object storage configuration for tracing.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorage)</sup></sup>



ObjectStorageSpec defines the object storage configuration for tracing.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstorageazure">azure</a></b></td>
        <td>object</td>
        <td>
          Azure defines the Azure Blob Storage configuration.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstorageazurewif">azureWIF</a></b></td>
        <td>object</td>
        <td>
          AzureWIF defines the Azure Blob Storage configuration using a Workload Identity Federation.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstoragegcs">gcs</a></b></td>
        <td>object</td>
        <td>
          GCS defines the Google Cloud Storage configuration.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstoragegcswif">gcsWIF</a></b></td>
        <td>object</td>
        <td>
          GCSWIF defines the Google Cloud Storage configuration using Workload Identity Federation.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstorages3">s3</a></b></td>
        <td>object</td>
        <td>
          S3 defines the S3 object storage configuration.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstorages3cco">s3CCO</a></b></td>
        <td>object</td>
        <td>
          S3CCO defines the S3 object storage configuration using CCO.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstorages3sts">s3STS</a></b></td>
        <td>object</td>
        <td>
          S3STS defines the S3 object storage configuration using short-lived credentials.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstoragetls">tls</a></b></td>
        <td>object</td>
        <td>
          TLS configuration for reaching the object storage endpoint.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.azure
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorage)</sup></sup>



Azure defines the Azure Blob Storage configuration.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstorageazureaccountkeysecret">accountKeySecret</a></b></td>
        <td>object</td>
        <td>
          AccountKey is a reference to a secret containing the account key for the Azure Storage account.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>accountName</b></td>
        <td>string</td>
        <td>
          AccountName is the name of the Azure Storage account.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>container</b></td>
        <td>string</td>
        <td>
          Container is the name of the Azure Blob Storage container.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.azure.accountKeySecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorageazure)</sup></sup>



AccountKey is a reference to a secret containing the account key for the Azure Storage account.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.azureWIF
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorage)</sup></sup>



AzureWIF defines the Azure Blob Storage configuration using a Workload Identity Federation.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>accountName</b></td>
        <td>string</td>
        <td>
          AccountName is the name of the Azure Storage account.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>clientID</b></td>
        <td>string</td>
        <td>
          ClientID is the client ID of the Azure Active Directory application.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>container</b></td>
        <td>string</td>
        <td>
          Container is the name of the Azure Blob Storage container.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>tenantID</b></td>
        <td>string</td>
        <td>
          TenantID is the tenant ID of the Azure Active Directory.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>audience</b></td>
        <td>string</td>
        <td>
          Audience is the optional audience for the Azure Workload Identity Federation.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>subscriptionID</b></td>
        <td>string</td>
        <td>
          SubscriptionID is the ID of the Azure subscription holding the workload
identity. Required by logging, ignored by tracing.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.gcs
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorage)</sup></sup>



GCS defines the Google Cloud Storage configuration.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the Google Cloud Storage bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstoragegcskeyjsonsecret">keyJSONSecret</a></b></td>
        <td>object</td>
        <td>
          KeyJSON is the key.json file encoded in a secret.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.gcs.keyJSONSecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstoragegcs)</sup></sup>



KeyJSON is the key.json file encoded in a secret.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.gcsWIF
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorage)</sup></sup>



GCSWIF defines the Google Cloud Storage configuration using Workload Identity Federation.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the Google Cloud Storage bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstoragegcswifkeyjsonsecret">keyJSONSecret</a></b></td>
        <td>object</td>
        <td>
          KeyJSON is the key.json file encoded in a secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>audience</b></td>
        <td>string</td>
        <td>
          Audience is the optional audience.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.gcsWIF.keyJSONSecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstoragegcswif)</sup></sup>



KeyJSON is the key.json file encoded in a secret.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.s3
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorage)</sup></sup>



S3 defines the S3 object storage configuration.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>accessKeyID</b></td>
        <td>string</td>
        <td>
          AccessKeyID is the access key ID for the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstorages3accesskeysecret">accessKeySecret</a></b></td>
        <td>object</td>
        <td>
          AccessKeySecret is a reference to a secret containing the access key secret for the S3.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>endpoint</b></td>
        <td>string</td>
        <td>
          Endpoint is the S3 endpoint URL.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>region</b></td>
        <td>string</td>
        <td>
          Region is the region where the S3 bucket is located.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.s3.accessKeySecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorages3)</sup></sup>



AccessKeySecret is a reference to a secret containing the access key secret for the S3.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.s3CCO
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorage)</sup></sup>



S3CCO defines the S3 object storage configuration using CCO.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>region</b></td>
        <td>string</td>
        <td>
          Region is the region where the S3 bucket is located.
Required by logging, optional for tracing.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.s3STS
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorage)</sup></sup>



S3STS defines the S3 object storage configuration using short-lived credentials.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>bucket</b></td>
        <td>string</td>
        <td>
          Bucket is the name of the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>roleARN</b></td>
        <td>string</td>
        <td>
          RoleARN is the ARN of the IAM role to assume for accessing the S3 bucket.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>region</b></td>
        <td>string</td>
        <td>
          Region is the region where the S3 bucket is located.
Required by logging, optional for tracing.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.tls
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstorage)</sup></sup>



TLS configuration for reaching the object storage endpoint.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstoragetlscaconfigmap">caConfigMap</a></b></td>
        <td>object</td>
        <td>
          CAConfigMap is the name of a ConfigMap containing a CA certificate (e.g. service-ca.crt).<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstoragetlscertsecret">certSecret</a></b></td>
        <td>object</td>
        <td>
          CertSecret is the name of a Secret containing a certificate (e.g. tls.crt).<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#observabilityinstallerspeccapabilitiestracingstorageobjectstoragetlskeysecret">keySecret</a></b></td>
        <td>object</td>
        <td>
          KeySecret is the name of a Secret containing a private key (e.g. tls.key).<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>minVersion</b></td>
        <td>string</td>
        <td>
          MinVersion defines the minimum acceptable TLS version. It is not supported for
all capabilities; setting it for an unsupported capability causes reconciliation to fail.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.tls.caConfigMap
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstoragetls)</sup></sup>



CAConfigMap is the name of a ConfigMap containing a CA certificate (e.g. service-ca.crt).

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.tls.certSecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstoragetls)</sup></sup>



CertSecret is the name of a Secret containing a certificate (e.g. tls.crt).

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.spec.capabilities.tracing.storage.objectStorage.tls.keySecret
<sup><sup>[↩ Parent](#observabilityinstallerspeccapabilitiestracingstorageobjectstoragetls)</sup></sup>



KeySecret is the name of a Secret containing a private key (e.g. tls.key).

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key contains the name of the key inside the referenced Secret.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          SecretName contains the name of the Secret containing the referenced value.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.status
<sup><sup>[↩ Parent](#observabilityinstaller)</sup></sup>



Status of the signal manager.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#observabilityinstallerstatusconditionsindex">conditions</a></b></td>
        <td>[]object</td>
        <td>
          Conditions provide status information about the instance.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>logging</b></td>
        <td>string</td>
        <td>
          Logging defines the status of the Logging capability.
The value is in the form of ClusterLogForwarder namespace/name, set when
the ClusterLogForwarder is ready (its Ready condition is true).<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>lokistack</b></td>
        <td>string</td>
        <td>
          LokiStack defines the status of the LokiStack instance.
The value is in the form of instance namespace/name, set when the LokiStack exists.
It reflects existence only, not readiness: check the LokiStack's own
conditions for readiness. Readiness of log collection is reported by
the Logging field.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>opentelemetry</b></td>
        <td>string</td>
        <td>
          OpenTelemetry defines the status of the OpenTelemetry capability.
The value is in the form of instance namespace/name (version)<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>tempo</b></td>
        <td>string</td>
        <td>
          Tempo defines the status of the Tempo capability.
The value is in the form of instance namespace/name (version)<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### ObservabilityInstaller.status.conditions[index]
<sup><sup>[↩ Parent](#observabilityinstallerstatus)</sup></sup>



Condition contains details for one aspect of the current state of this API Resource.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>lastTransitionTime</b></td>
        <td>string</td>
        <td>
          lastTransitionTime is the last time the condition transitioned from one status to another.
This should be when the underlying condition changed.  If that is not known, then using the time when the API field changed is acceptable.<br/>
          <br/>
            <i>Format</i>: date-time<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>message</b></td>
        <td>string</td>
        <td>
          message is a human readable message indicating details about the transition.
This may be an empty string.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>reason</b></td>
        <td>string</td>
        <td>
          reason contains a programmatic identifier indicating the reason for the condition's last transition.
Producers of specific condition types may define expected values and meanings for this field,
and whether the values are considered a guaranteed API.
The value should be a CamelCase string.
This field may not be empty.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>status</b></td>
        <td>enum</td>
        <td>
          status of the condition, one of True, False, Unknown.<br/>
          <br/>
            <i>Enum</i>: True, False, Unknown<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>type</b></td>
        <td>string</td>
        <td>
          type of condition in CamelCase or in foo.example.com/CamelCase.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>observedGeneration</b></td>
        <td>integer</td>
        <td>
          observedGeneration represents the .metadata.generation that the condition was set based upon.
For instance, if .metadata.generation is currently 12, but the .status.conditions[x].observedGeneration is 9, the condition is out of date
with respect to the current state of the instance.<br/>
          <br/>
            <i>Format</i>: int64<br/>
            <i>Minimum</i>: 0<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>

## UIPlugin
<sup><sup>[↩ Parent](#observabilityopenshiftiov1alpha1 )</sup></sup>






UIPlugin defines an observability console plugin.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
      <td><b>apiVersion</b></td>
      <td>string</td>
      <td>observability.openshift.io/v1alpha1</td>
      <td>true</td>
      </tr>
      <tr>
      <td><b>kind</b></td>
      <td>string</td>
      <td>UIPlugin</td>
      <td>true</td>
      </tr>
      <tr>
      <td><b><a href="https://kubernetes.io/docs/reference/generated/kubernetes-api/v1.20/#objectmeta-v1-meta">metadata</a></b></td>
      <td>object</td>
      <td>Refer to the Kubernetes API documentation for the fields of the `metadata` field.</td>
      <td>true</td>
      </tr><tr>
        <td><b><a href="#uipluginspec">spec</a></b></td>
        <td>object</td>
        <td>
          UIPluginSpec is the specification for desired state of UIPlugin.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginstatus">status</a></b></td>
        <td>object</td>
        <td>
          UIPluginStatus defines the observed state of UIPlugin.
It should always be reconstructable from the state of the cluster and/or outside world.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.spec
<sup><sup>[↩ Parent](#uiplugin)</sup></sup>



UIPluginSpec is the specification for desired state of UIPlugin.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>type</b></td>
        <td>enum</td>
        <td>
          Type defines the UI plugin.<br/>
          <br/>
            <i>Enum</i>: TroubleshootingPanel, DistributedTracing, Logging, Monitoring<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#uipluginspecdeployment">deployment</a></b></td>
        <td>object</td>
        <td>
          Deployment allows customizing aspects of the generated deployment hosting the UI Plugin.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspecdistributedtracing">distributedTracing</a></b></td>
        <td>object</td>
        <td>
          DistributedTracing contains configuration for the distributed tracing console plugin.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspeclogging">logging</a></b></td>
        <td>object</td>
        <td>
          Logging contains configuration for the logging console plugin.

It only applies to UIPlugin Type: Logging.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspecmonitoring">monitoring</a></b></td>
        <td>object</td>
        <td>
          Monitoring contains configuration for the monitoring console plugin.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspectroubleshootingpanel">troubleshootingPanel</a></b></td>
        <td>object</td>
        <td>
          TroubleshootingPanel contains configuration for the troubleshooting console plugin.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.spec.deployment
<sup><sup>[↩ Parent](#uipluginspec)</sup></sup>



Deployment allows customizing aspects of the generated deployment hosting the UI Plugin.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>nodeSelector</b></td>
        <td>map[string]string</td>
        <td>
          Define a label-selector for nodes which the Pods should be scheduled on.

When no selector is specified it will default to a value only selecting Linux nodes ("kubernetes.io/os=linux").<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspecdeploymenttolerationsindex">tolerations</a></b></td>
        <td>[]object</td>
        <td>
          Define the tolerations used for the deployment.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.spec.deployment.tolerations[index]
<sup><sup>[↩ Parent](#uipluginspecdeployment)</sup></sup>



The pod this Toleration is attached to tolerates any taint that matches
the triple <key,value,effect> using the matching operator <operator>.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>effect</b></td>
        <td>string</td>
        <td>
          Effect indicates the taint effect to match. Empty means match all taint effects.
When specified, allowed values are NoSchedule, PreferNoSchedule and NoExecute.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>key</b></td>
        <td>string</td>
        <td>
          Key is the taint key that the toleration applies to. Empty means match all taint keys.
If the key is empty, operator must be Exists; this combination means to match all values and all keys.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>operator</b></td>
        <td>string</td>
        <td>
          Operator represents a key's relationship to the value.
Valid operators are Exists and Equal. Defaults to Equal.
Exists is equivalent to wildcard for value, so that a pod can
tolerate all taints of a particular category.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>tolerationSeconds</b></td>
        <td>integer</td>
        <td>
          TolerationSeconds represents the period of time the toleration (which must be
of effect NoExecute, otherwise this field is ignored) tolerates the taint. By default,
it is not set, which means tolerate the taint forever (do not evict). Zero and
negative values will be treated as 0 (evict immediately) by the system.<br/>
          <br/>
            <i>Format</i>: int64<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>value</b></td>
        <td>string</td>
        <td>
          Value is the taint value the toleration matches to.
If the operator is Exists, the value should be empty, otherwise just a regular string.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.spec.distributedTracing
<sup><sup>[↩ Parent](#uipluginspec)</sup></sup>



DistributedTracing contains configuration for the distributed tracing console plugin.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>timeout</b></td>
        <td>string</td>
        <td>
          Timeout is the maximum duration before a query timeout.

The value is expected to be a sequence of digits followed by a unit suffix, which can be 's' (seconds)
or 'm' (minutes).<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.spec.logging
<sup><sup>[↩ Parent](#uipluginspec)</sup></sup>



Logging contains configuration for the logging console plugin.

It only applies to UIPlugin Type: Logging.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>logsLimit</b></td>
        <td>integer</td>
        <td>
          LogsLimit is the max number of entries returned for a query.<br/>
          <br/>
            <i>Format</i>: int32<br/>
            <i>Minimum</i>: 0<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspeclogginglokistack">lokiStack</a></b></td>
        <td>object</td>
        <td>
          LokiStack points to the LokiStack instance of which logs should be displayed.
It always references a LokiStack in the "openshift-logging" namespace.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>schema</b></td>
        <td>enum</td>
        <td>
          Schema is the schema to use for logs querying and display.

Defaults to "viaq" if not specified. Use "otel" for OpenTelemetry schema, or "select" to allow users to choose the schema from the UI.<br/>
          <br/>
            <i>Enum</i>: viaq, otel, select<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>showTimezoneSelector</b></td>
        <td>boolean</td>
        <td>
          ShowTimezoneSelector indicates whether to show the timezone selector in the UI.

Defaults to false if not specified.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>timeout</b></td>
        <td>string</td>
        <td>
          Timeout is the maximum duration before a query timeout.

The value is expected to be a sequence of digits followed by an optional unit suffix, which can be 's' (seconds)
or 'm' (minutes). If the unit is omitted, it defaults to seconds.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.spec.logging.lokiStack
<sup><sup>[↩ Parent](#uipluginspeclogging)</sup></sup>



LokiStack points to the LokiStack instance of which logs should be displayed.
It always references a LokiStack in the "openshift-logging" namespace.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>name</b></td>
        <td>string</td>
        <td>
          Name of the LokiStack resource.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>namespace</b></td>
        <td>string</td>
        <td>
          <br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.spec.monitoring
<sup><sup>[↩ Parent](#uipluginspec)</sup></sup>



Monitoring contains configuration for the monitoring console plugin.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#uipluginspecmonitoringacm">acm</a></b></td>
        <td>object</td>
        <td>
          ACM points to the alertmanager and thanosQuerier instance services of which it should create a proxy to.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspecmonitoringclusterhealthanalyzer">clusterHealthAnalyzer</a></b></td>
        <td>object</td>
        <td>
          ClusterHealthAnalyzer feature flag enablement<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspecmonitoringincidents">incidents</a></b></td>
        <td>object</td>
        <td>
          Incidents feature flag enablement

Deprecated: Use clusterHealthAnalyzer instead<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b><a href="#uipluginspecmonitoringperses">perses</a></b></td>
        <td>object</td>
        <td>
          Perses points to the perses instance service of which it should create a proxy to.<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.spec.monitoring.acm
<sup><sup>[↩ Parent](#uipluginspecmonitoring)</sup></sup>



ACM points to the alertmanager and thanosQuerier instance services of which it should create a proxy to.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#uipluginspecmonitoringacmalertmanager">alertmanager</a></b></td>
        <td>object</td>
        <td>
          Alertmanager points to the alertmanager instance of which it should create a proxy to.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>enabled</b></td>
        <td>boolean</td>
        <td>
          Indicates if ACM-related feature(s) should be enabled<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b><a href="#uipluginspecmonitoringacmthanosquerier">thanosQuerier</a></b></td>
        <td>object</td>
        <td>
          ThanosQuerier points to the thanos-querier service of which it should create a proxy to.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### UIPlugin.spec.monitoring.acm.alertmanager
<sup><sup>[↩ Parent](#uipluginspecmonitoringacm)</sup></sup>



Alertmanager points to the alertmanager instance of which it should create a proxy to.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>url</b></td>
        <td>string</td>
        <td>
          Url of the Alertmanager to proxy to.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### UIPlugin.spec.monitoring.acm.thanosQuerier
<sup><sup>[↩ Parent](#uipluginspecmonitoringacm)</sup></sup>



ThanosQuerier points to the thanos-querier service of which it should create a proxy to.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>url</b></td>
        <td>string</td>
        <td>
          Url of the ThanosQuerier to proxy to.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### UIPlugin.spec.monitoring.clusterHealthAnalyzer
<sup><sup>[↩ Parent](#uipluginspecmonitoring)</sup></sup>



ClusterHealthAnalyzer feature flag enablement

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>enabled</b></td>
        <td>boolean</td>
        <td>
          Indicates if the cluster-health-analyzer features should be enabled.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### UIPlugin.spec.monitoring.incidents
<sup><sup>[↩ Parent](#uipluginspecmonitoring)</sup></sup>



Incidents feature flag enablement

Deprecated: Use clusterHealthAnalyzer instead

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>enabled</b></td>
        <td>boolean</td>
        <td>
          Indicates if incidents-related feature(s) should be enabled.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### UIPlugin.spec.monitoring.perses
<sup><sup>[↩ Parent](#uipluginspecmonitoring)</sup></sup>



Perses points to the perses instance service of which it should create a proxy to.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>enabled</b></td>
        <td>boolean</td>
        <td>
          Indicates if perses-related feature(s) should be enabled<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### UIPlugin.spec.troubleshootingPanel
<sup><sup>[↩ Parent](#uipluginspec)</sup></sup>



TroubleshootingPanel contains configuration for the troubleshooting console plugin.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>enableAgentNavigation</b></td>
        <td>boolean</td>
        <td>
          EnableAgentNavigation if true allows an AI agent to read and navigate the main view and troubleshooting panel on your behalf.

Defaults to false if not specified.<br/>
        </td>
        <td>false</td>
      </tr><tr>
        <td><b>timeout</b></td>
        <td>string</td>
        <td>
          Timeout is the maximum duration before a query timeout.

The value is expected to be a sequence of digits followed by a unit suffix, which can be 's' (seconds)
or 'm' (minutes).<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>


### UIPlugin.status
<sup><sup>[↩ Parent](#uiplugin)</sup></sup>



UIPluginStatus defines the observed state of UIPlugin.
It should always be reconstructable from the state of the cluster and/or outside world.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b><a href="#uipluginstatusconditionsindex">conditions</a></b></td>
        <td>[]object</td>
        <td>
          Conditions provide status information about the plugin.<br/>
        </td>
        <td>true</td>
      </tr></tbody>
</table>


### UIPlugin.status.conditions[index]
<sup><sup>[↩ Parent](#uipluginstatus)</sup></sup>



Condition contains details for one aspect of the current state of this API Resource.

<table>
    <thead>
        <tr>
            <th>Name</th>
            <th>Type</th>
            <th>Description</th>
            <th>Required</th>
        </tr>
    </thead>
    <tbody><tr>
        <td><b>lastTransitionTime</b></td>
        <td>string</td>
        <td>
          lastTransitionTime is the last time the condition transitioned from one status to another.
This should be when the underlying condition changed.  If that is not known, then using the time when the API field changed is acceptable.<br/>
          <br/>
            <i>Format</i>: date-time<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>message</b></td>
        <td>string</td>
        <td>
          message is a human readable message indicating details about the transition.
This may be an empty string.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>reason</b></td>
        <td>string</td>
        <td>
          reason contains a programmatic identifier indicating the reason for the condition's last transition.
Producers of specific condition types may define expected values and meanings for this field,
and whether the values are considered a guaranteed API.
The value should be a CamelCase string.
This field may not be empty.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>status</b></td>
        <td>enum</td>
        <td>
          status of the condition, one of True, False, Unknown.<br/>
          <br/>
            <i>Enum</i>: True, False, Unknown<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>type</b></td>
        <td>string</td>
        <td>
          type of condition in CamelCase or in foo.example.com/CamelCase.<br/>
        </td>
        <td>true</td>
      </tr><tr>
        <td><b>observedGeneration</b></td>
        <td>integer</td>
        <td>
          observedGeneration represents the .metadata.generation that the condition was set based upon.
For instance, if .metadata.generation is currently 12, but the .status.conditions[x].observedGeneration is 9, the condition is out of date
with respect to the current state of the instance.<br/>
          <br/>
            <i>Format</i>: int64<br/>
            <i>Minimum</i>: 0<br/>
        </td>
        <td>false</td>
      </tr></tbody>
</table>