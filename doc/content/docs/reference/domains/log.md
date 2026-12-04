---
title: log
description: application, infrastructure, and audit logs.
---
<!-- Generated content, do not edit! -->
application, infrastructure, and audit logs.

Logs can be stored on the cluster in LokiStack or in an external Loki server. They can also be retrieved directly from the Kubernetes API server. Direct API server access does not provide long\-term log storage, but it gives short\-term access when there is no long term log store available.

### Classes

```
log:application
log:infrastructure
log:audit
```

### Object

A log object is a map of attributes with string keys and values. Attribute names contain only ASCII letters, digits, underscores, and colons \(required for Loki labels\). Other characters are replaced with "\_".

For stored logs: Loki stream labels and structured metadata labels become attributes. If the log body is a JSON object, all nested field paths are flattened into attribute names.

For direct logs: the pod, namespace, and label meta\-data are added as attributes using the same label names as for stored logs.

Special attributes:

- body: original log message.
- timestamp: time the log was produced, if known, in RFC3339 format.
- observed\_timestamp: time the log was first stored or recorded, in RFC3339 format.

### Viaq and OTEL attributes

The openshift logging collector can store logs in two formats:

- Viaq: legacy format with attributes like: "kubernetes\_namespace\_name", "kubernetes\_pod\_name"
- OTEL: new standard format with attributes like: "k8s\_namespace\_name", "k8s\_pod\_name". Note the use of "\_" rather than "." to give legal Loki label names. Otherwise these names are as given in the OTEL specification.

For stored logs, korrel8r returns whatever format has been stored in Loki.

For direct logs, both Viaq and OTEL attributes are included to ease migration.

### Query

There are two types of query selector:

- Direct container selector: The same JSON selector used in k8s queries, with an additional "container" field.
- [LogQL](<https://grafana.com/docs/loki/latest/query>) expression: LogQL queries can only be used to retrieve stored logs.

### Container selectors

Container selector fields \(see k8s domain for more detail\), all fields are optional:

- namespace
- name
- labels
- fields
- containers: array of container names, only get logs from these containers.

If stored logs are available, the container selector is automatically translated into an equivalent LogQL expression.

Examples:

```
log:application:{ "namespace": "something", "labels":{"app": "myapp"}, "containers":["foo", "bar"]}
log:infrastructure:{ "namespace": "openshift-kube-apiserver", "containers":["kube-apiserver"]}
```

### LogQL queries

Selector is a [LogQL](<https://grafana.com/docs/loki/latest/query>) expression, for example:

```
log:infrastructure:{kubernetes_namespace_name="openshift-cluster-version", kubernetes_pod_name=~".*-operator-.*"}
```

### Viaq and OTEL in queries

A raw LogQL query is passed to the store unmodified, so it must use the label names the store holds.

A container selector is translated to LogQL by the Loki store when the query is executed. The store reads the label names known to Loki \(the Loki labels API, cached for a few minutes, per tenant for a LokiStack\) to find which stream labels it has:

- Only "kubernetes\_namespace\_name": Viaq.
- Only "k8s\_namespace\_name": OTEL.
- Both: a LokiStack that is migrating to OTEL adds OTEL stream labels to logs that are still in Viaq format, and a store can contain Viaq and OTEL logs at the same time.
- Neither, or the labels cannot be read: assumed to be Viaq.

Pod labels in the selector are not stream labels. Viaq logs have them in the JSON body as "kubernetes\_labels\_\<key\>", OTEL logs have them as structured metadata "k8s\_pod\_label\_\<key\>". The same selector gives:

```
Viaq: {kubernetes_namespace_name="ns"} | json | kubernetes_labels_app="foo"
OTEL: {k8s_namespace_name="ns"} | k8s_pod_labels_app="foo"
Both: {k8s_namespace_name="ns"} | json | k8s_pod_labels_app="foo" or kubernetes_labels_app="foo"
```

For a store with both, OTEL stream labels find all logs, and each pod label is matched in either form.

OTEL pod labels require the collector to extract them \(for example with the k8sattributes processor\) using the attribute names "k8s\_pod\_label\_\<key\>", with no "tag\_name" override. If it does not, a selector that uses labels finds nothing in an OTEL\-only store. Logs from deleted pods are found in all formats.

### Store Configuration

```
domain: log
lokiStack: https://URL_OF_DEFAULT_LOKISTACK
direct: true
```

Log queries work as follows:

1. If lokiStack is set, try to connect to the URL and retrieve stored logs.
2. If direct is true and lokiStack get fails \(or lokiStack is not set\): use the API server directly.

At least one of lokiStack and direct must be set.

