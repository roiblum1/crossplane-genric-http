# Generic Crossplane Provider

A production-ready Crossplane provider that manages multiple resource types through a REST API using dynamic configuration. **Add new resource types without writing code** - just update a ConfigMap!

## Table of Contents

- [Overview](#overview)
- [Features](#features)
- [Quick Start](#quick-start)
- [Installation](#installation)
- [Usage](#usage)
  - [Creating Resources](#creating-resources)
  - [Checking Status](#checking-status)
  - [Updating Resources](#updating-resources)
  - [Deleting Resources](#deleting-resources)
- [Adding New Resource Types](#adding-new-resource-types)
- [Configuration Reference](#configuration-reference)
- [Examples](#examples)
- [Nested Objects Support](#nested-objects-support)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [Architecture](#architecture)
- [Contributing](#contributing)

---

## Overview

This provider solves a common problem: **How do you manage 50+ different resource types through a REST API without writing 50 separate controllers?**

### The Solution

1. **Single Generic CRD** - One `ManagedResource` CRD handles ALL resource types
2. **Dynamic Configuration** - Resource schemas defined in a ConfigMap
3. **Runtime Validation** - Parameters validated based on schema
4. **Zero Code Changes** - Add new resources by editing ConfigMap only

### Supported Resource Types (Out of the Box)

- **MongoDB** - Database clusters with replicas
- **ElasticSearch** - Search clusters
- **S3** - Object storage buckets
- **Redis** - Cache with high availability

**Add your own in minutes!**

---

## Features

### Core Functionality

✅ **Single Generic CRD** - One CRD for all resource types
✅ **Dynamic Schema Loading** - ConfigMap-based configuration
✅ **Full CRUD Support** - Create, Read, Update, Delete
✅ **Runtime Validation** - Type checking, constraints, patterns
✅ **Default Values** - Automatic default application
✅ **Field Dependencies** - Required field relationships
✅ **Nested Objects** - Support for complex JSON structures
✅ **Bearer Token Auth** - Secure API authentication
✅ **Retry Logic** - Exponential backoff on failures
✅ **Finalizers** - Proper cleanup on deletion
✅ **Status Tracking** - Detailed resource status

### Validation Features

- **Type Validation**: string, integer, number, boolean, object, array
- **Constraints**: min/max length, min/max value
- **Patterns**: Regex matching for strings
- **Enums**: Allowed value lists
- **Dependencies**: Field interdependencies
- **Nested Validation**: Deep object/array validation

### Production Features

✅ **Security**: Non-root user, read-only filesystem, RBAC
✅ **Observability**: Structured logging, status conditions
✅ **Leader Election**: Multi-replica support
✅ **Health Checks**: Liveness and readiness probes
✅ **Metrics**: Prometheus-compatible endpoint
✅ **Hot Reload**: Update schemas without restart

---

## Quick Start

### Prerequisites

- Kubernetes cluster (1.24+)
- kubectl configured
- API endpoint and authentication token

### 5-Minute Setup

```bash
# 1. Install CRD
kubectl apply -f package/crds/platform.company.io_managedresources.yaml

# 2. Create namespace
kubectl create namespace crossplane-system

# 3. Configure API credentials
kubectl create secret generic api-credentials \
  --from-literal=token='your-api-token' \
  --from-literal=apiBaseURL='https://api.company.io' \
  -n crossplane-system

# 4. Deploy configuration (includes 4 example resource types)
kubectl apply -f deploy/config.yaml

# 5. Deploy RBAC
kubectl apply -f deploy/rbac.yaml

# 6. Deploy provider
kubectl apply -f deploy/deployment.yaml

# 7. Verify
kubectl get pods -n crossplane-system
kubectl logs -n crossplane-system -l app=provider-generic
```

### Create Your First Resource

```yaml
# mongodb-example.yaml
apiVersion: platform.company.io/v1alpha1
kind: ManagedResource
metadata:
  name: my-database
spec:
  providerConfigRef:
    name: api-credentials
  resourceType: MongoDB
  parameters:
    Version: "6.0"
    Replicas: 3
    StorageSize: "50GB"
    Region: "us-east-1"
```

```bash
kubectl apply -f mongodb-example.yaml
kubectl get managedresources
kubectl describe managedresource my-database
```

---

## Installation

### From Source

```bash
# Clone the repository
git clone <your-repo-url>
cd provider-generic

# Build binary
make build

# Build Docker image
make docker-build IMG=your-registry/provider-generic:v1.0.0

# Push to registry
make docker-push IMG=your-registry/provider-generic:v1.0.0
```

### Deploy to Kubernetes

```bash
# Install CRDs
make install

# Deploy provider
make deploy

# Or manually
kubectl apply -f package/crds/
kubectl apply -f deploy/
```

---

## Usage

### Creating Resources

Create a `ManagedResource` with the following structure:

```yaml
apiVersion: platform.company.io/v1alpha1
kind: ManagedResource
metadata:
  name: resource-name
spec:
  # Reference to credentials secret
  providerConfigRef:
    name: api-credentials

  # Resource type (must exist in ConfigMap)
  resourceType: MongoDB

  # Resource-specific parameters
  parameters:
    Version: "6.0"
    Replicas: 5
    StorageSize: "100GB"

  # Optional: deletion policy
  deletionPolicy: Delete  # or Orphan

  # Optional: additional metadata
  forProvider:
    tags:
      environment: production
      team: platform
```

Apply it:
```bash
kubectl apply -f resource.yaml
```

### Checking Status

**List all resources:**
```bash
kubectl get managedresources

# Output:
NAME                 RESOURCE-TYPE   RESOURCE-ID     STATUS        SYNCED   READY   AGE
my-database          MongoDB         mongo-abc123    provisioning  True     True    2m
my-cache             Redis           redis-xyz789    active        True     True    5m
```

**Get detailed status:**
```bash
kubectl describe managedresource my-database

# Shows:
# - Spec (what you requested)
# - Status (current state from API)
# - Conditions (Ready, Synced)
# - Events
```

**Check conditions:**
```bash
kubectl get managedresource my-database -o jsonpath='{.status.conditions}' | jq

# Output:
[
  {
    "type": "Ready",
    "status": "True",
    "reason": "Available",
    "lastTransitionTime": "2025-10-30T..."
  },
  {
    "type": "Synced",
    "status": "True",
    "reason": "ReconcileSuccess",
    "lastTransitionTime": "2025-10-30T..."
  }
]
```

**View full API response:**
```bash
kubectl get managedresource my-database -o jsonpath='{.status.atProvider.response}' | jq
```

### Updating Resources

Edit the resource and reapply:

```bash
# Method 1: Edit directly
kubectl edit managedresource my-database

# Method 2: Update YAML and reapply
# Edit your YAML file
kubectl apply -f resource.yaml
```

The controller will:
1. Detect the change
2. Validate new parameters
3. Call UPDATE API endpoint
4. Update status

### Deleting Resources

```bash
kubectl delete managedresource my-database
```

The controller will:
1. Detect deletion timestamp
2. Call DELETE API endpoint
3. Remove finalizer
4. Allow Kubernetes to delete the resource

---

## Adding New Resource Types

**No code changes required!** Just update the ConfigMap.

### Step 1: Define Resource Schema

Edit `deploy/config.yaml` and add your resource type:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: provider-generic-config
  namespace: crossplane-system
data:
  config.yaml: |
    apiBaseURL: "https://api.company.io"
    resources:
      # Existing resources...

      # New resource type
      PostgreSQL:
        name: PostgreSQL
        endpoint: /api/postgresql
        method: POST
        idField: id
        statusField: status
        getEndpoint: /api/postgresql/{id}
        updateEndpoint: /api/postgresql/{id}
        deleteEndpoint: /api/postgresql/{id}

        fields:
          - name: Version
            type: string
            required: true
            description: PostgreSQL version
            enum:
              - "13"
              - "14"
              - "15"
              - "16"

          - name: Storage
            type: string
            required: true
            description: Storage size (e.g., 100GB, 1TB)
            pattern: "^[0-9]+(GB|TB)$"

          - name: Connections
            type: integer
            required: false
            default: 100
            description: Maximum connections
            minimum: 10
            maximum: 10000

          - name: BackupEnabled
            type: boolean
            required: false
            default: true
            description: Enable automated backups
```

### Step 2: Apply Configuration

```bash
kubectl apply -f deploy/config.yaml
```

The controller automatically reloads the configuration within the next reconciliation cycle (typically within seconds).

For immediate effect, restart the provider:
```bash
kubectl rollout restart deployment/provider-generic -n crossplane-system
```

### Step 3: Create Resources

```yaml
apiVersion: platform.company.io/v1alpha1
kind: ManagedResource
metadata:
  name: my-postgres
spec:
  providerConfigRef:
    name: api-credentials
  resourceType: PostgreSQL
  parameters:
    Version: "15"
    Storage: "500GB"
    Connections: 200
    BackupEnabled: true
```

```bash
kubectl apply -f postgres-example.yaml
```

That's it! No code compilation, no new containers, no downtime.

---

## Configuration Reference

### Resource Schema Structure

```yaml
ResourceTypeName:              # Name of the resource type
  name: ResourceTypeName       # Display name
  endpoint: /api/path          # API endpoint for creation
  method: POST                 # HTTP method (default: POST)
  idField: id                  # Field containing resource ID in response
  statusField: status          # Field containing status in response

  # Optional: Specific endpoints for operations
  getEndpoint: /api/path/{id}
  updateEndpoint: /api/path/{id}
  deleteEndpoint: /api/path/{id}

  fields:                      # Parameter definitions
    - name: FieldName
      type: string             # string, integer, number, boolean, object, array
      required: true           # Is this field required?
      default: value           # Default value if not provided
      description: "..."       # Documentation

      # String validation
      enum: ["value1", "value2"]
      pattern: "^[a-z]+$"
      minLength: 5
      maxLength: 100

      # Number validation
      minimum: 1
      maximum: 100

      # Dependencies
      dependsOn: ["OtherField"]

      # For arrays
      items:
        type: string

      # For objects
      properties:
        - name: SubField
          type: string
          required: true
```

### Field Types

| Type | Description | Validation Options |
|------|-------------|-------------------|
| `string` | Text value | pattern, minLength, maxLength, enum |
| `integer` | Whole number | minimum, maximum, enum |
| `number` | Decimal number | minimum, maximum |
| `boolean` | true/false | none |
| `object` | Nested object | properties |
| `array` | List of values | items |

### Validation Options

| Option | Description | Example |
|--------|-------------|---------|
| `required` | Field must be provided | `required: true` |
| `default` | Default value | `default: 3` |
| `enum` | Allowed values | `enum: ["us-east-1", "us-west-2"]` |
| `pattern` | Regex pattern | `pattern: "^[0-9]+GB$"` |
| `minLength` | Min string length | `minLength: 5` |
| `maxLength` | Max string length | `maxLength: 100` |
| `minimum` | Min numeric value | `minimum: 1` |
| `maximum` | Max numeric value | `maximum: 100` |
| `dependsOn` | Required fields | `dependsOn: ["FieldA", "FieldB"]` |

---

## Examples

### Example 1: MongoDB Cluster

```yaml
apiVersion: platform.company.io/v1alpha1
kind: ManagedResource
metadata:
  name: production-mongo
spec:
  providerConfigRef:
    name: api-credentials
  resourceType: MongoDB
  parameters:
    Version: "6.0"
    Replicas: 5
    StorageSize: "1TB"
    Region: "us-east-1"
    BackupEnabled: true
  forProvider:
    tags:
      environment: production
      cost-center: engineering
```

### Example 2: ElasticSearch Cluster

```yaml
apiVersion: platform.company.io/v1alpha1
kind: ManagedResource
metadata:
  name: logging-cluster
spec:
  providerConfigRef:
    name: api-credentials
  resourceType: ElasticSearch
  parameters:
    Version: "8.10"
    Nodes: 3
    Memory: "32GB"
    DiskType: "SSD"
    DiskSize: "500GB"
```

### Example 3: S3 Bucket

```yaml
apiVersion: platform.company.io/v1alpha1
kind: ManagedResource
metadata:
  name: backup-storage
spec:
  providerConfigRef:
    name: api-credentials
  resourceType: S3
  parameters:
    Size: "10TB"
    Site: "north-east"
    Disk: "HDD"
    Versioning: true
    Encryption: true
    ReplicationFactor: 3
```

### Example 4: Redis with High Availability

```yaml
apiVersion: platform.company.io/v1alpha1
kind: ManagedResource
metadata:
  name: session-cache
spec:
  providerConfigRef:
    name: api-credentials
  resourceType: Redis
  parameters:
    Version: "7.2"
    Memory: "16GB"
    HighAvailability: true
    Replicas: 3              # Required when HA is enabled
    MaxConnections: 50000
```

---

## Nested Objects Support

The provider fully supports nested JSON structures using the `object` and `array` field types.

### Question: How to Handle Nested JSON?

**Your API Request:**
```json
{
  "name": "my-resource",
  "size": "8TB",
  "profile": {
    "name": "roi",
    "age": 18
  }
}
```

### Answer: Define Nested Schema

In your ConfigMap, define the nested structure:

```yaml
MyResourceType:
  name: MyResourceType
  endpoint: /api/myresource
  idField: id

  fields:
    - name: name
      type: string
      required: true
      description: Resource name

    - name: size
      type: string
      required: true
      pattern: "^[0-9]+(TB|GB)$"
      description: Storage size

    - name: profile
      type: object
      required: true
      description: User profile
      properties:
        - name: name
          type: string
          required: true
          description: User name

        - name: age
          type: integer
          required: true
          minimum: 0
          maximum: 150
          description: User age
```

### Create Resource with Nested Object

```yaml
apiVersion: platform.company.io/v1alpha1
kind: ManagedResource
metadata:
  name: my-resource
spec:
  providerConfigRef:
    name: api-credentials
  resourceType: MyResourceType
  parameters:
    name: "my-resource"
    size: "8TB"
    profile:
      name: "roi"
      age: 18
```

### How It Works

1. **Schema Validation**: The validator recursively validates nested objects
2. **Type Checking**: Each property is validated according to its schema
3. **Required Fields**: Nested required fields are checked
4. **Constraints**: All validation rules apply recursively

### Example with Arrays

**API Request:**
```json
{
  "name": "my-cluster",
  "nodes": [
    {
      "name": "node-1",
      "cpu": 4,
      "memory": "16GB"
    },
    {
      "name": "node-2",
      "cpu": 8,
      "memory": "32GB"
    }
  ]
}
```

**Schema Definition:**
```yaml
fields:
  - name: name
    type: string
    required: true

  - name: nodes
    type: array
    required: true
    description: List of cluster nodes
    items:
      type: object
      properties:
        - name: name
          type: string
          required: true

        - name: cpu
          type: integer
          required: true
          minimum: 1
          maximum: 64

        - name: memory
          type: string
          required: true
          pattern: "^[0-9]+(GB|MB)$"
```

**Create Resource:**
```yaml
parameters:
  name: "my-cluster"
  nodes:
    - name: "node-1"
      cpu: 4
      memory: "16GB"
    - name: "node-2"
      cpu: 8
      memory: "32GB"
```

### Deeply Nested Example

**API Request:**
```json
{
  "name": "complex-resource",
  "config": {
    "network": {
      "vpc": "vpc-123",
      "subnets": ["subnet-1", "subnet-2"]
    },
    "security": {
      "encryption": true,
      "keys": ["key-1", "key-2"]
    }
  }
}
```

**Schema:**
```yaml
fields:
  - name: name
    type: string
    required: true

  - name: config
    type: object
    required: true
    properties:
      - name: network
        type: object
        required: true
        properties:
          - name: vpc
            type: string
            required: true
          - name: subnets
            type: array
            required: true
            items:
              type: string

      - name: security
        type: object
        required: true
        properties:
          - name: encryption
            type: boolean
            required: true
          - name: keys
            type: array
            required: true
            items:
              type: string
```

**The validator will:**
- ✅ Validate all nested objects recursively
- ✅ Check required fields at every level
- ✅ Validate types for all properties
- ✅ Apply constraints (min, max, pattern) at every level
- ✅ Handle arrays of objects
- ✅ Handle arrays of primitives
- ✅ Support any nesting depth

---

## Troubleshooting

### Resource Not Creating

**Check resource status:**
```bash
kubectl describe managedresource <name>
```

Look at the `Conditions` section for error messages.

**Check controller logs:**
```bash
kubectl logs -n crossplane-system -l app=provider-generic
```

**Common issues:**
- Invalid parameters (validation error)
- API endpoint unreachable
- Authentication failure
- Missing required fields

### Validation Errors

If you see validation errors in status:

1. **Check field types**: Ensure parameters match schema types
2. **Check required fields**: All required fields must be provided
3. **Check constraints**: Values must be within min/max ranges
4. **Check patterns**: Strings must match regex patterns
5. **Check enums**: Values must be in allowed list

**Example error:**
```
Condition:
  Type: Ready
  Status: False
  Reason: ValidationFailed
  Message: validation error for field "Replicas": must be at least 1
```

**Fix:** Update the resource with valid values:
```bash
kubectl edit managedresource <name>
# or
kubectl apply -f fixed-resource.yaml
```

### Authentication Issues

**Verify secret exists:**
```bash
kubectl get secret api-credentials -n crossplane-system
```

**Check secret contents:**
```bash
kubectl get secret api-credentials -n crossplane-system -o yaml
```

**Verify token:**
```bash
TOKEN=$(kubectl get secret api-credentials -n crossplane-system -o jsonpath='{.data.token}' | base64 -d)
echo $TOKEN
```

**Test API manually:**
```bash
curl -H "Authorization: Bearer $TOKEN" https://api.company.io/api/mongodb
```

### Configuration Not Loading

**Check ConfigMap:**
```bash
kubectl get configmap provider-generic-config -n crossplane-system -o yaml
```

**Verify YAML syntax:**
```bash
kubectl get configmap provider-generic-config -n crossplane-system -o jsonpath='{.data.config\.yaml}' | yq eval - -
```

**Force reload:**
```bash
kubectl rollout restart deployment/provider-generic -n crossplane-system
```

### Resource Stuck Deleting

If a resource is stuck with deletion timestamp:

**Check finalizer:**
```bash
kubectl get managedresource <name> -o jsonpath='{.metadata.finalizers}'
```

**Check controller logs:**
```bash
kubectl logs -n crossplane-system -l app=provider-generic | grep <name>
```

**Last resort - remove finalizer manually:**
```bash
kubectl patch managedresource <name> -p '{"metadata":{"finalizers":[]}}' --type=merge
```

⚠️ **Warning:** This will skip API cleanup. Only use if the API resource is already deleted.

### Provider Not Starting

**Check pod status:**
```bash
kubectl get pods -n crossplane-system
```

**Check events:**
```bash
kubectl get events -n crossplane-system --sort-by='.lastTimestamp'
```

**Check logs:**
```bash
kubectl logs -n crossplane-system -l app=provider-generic
```

**Common issues:**
- Image pull errors
- RBAC permissions
- ConfigMap not found
- Invalid configuration

---

## Development

### Build from Source

```bash
# Clone repository
git clone <repo-url>
cd provider-generic

# Download dependencies
go mod download

# Build binary
make build

# Run tests
make test

# Run locally (requires kubeconfig)
make run
```

### Build Docker Image

```bash
# Build
make docker-build IMG=your-registry/provider-generic:v1.0.0

# Push
make docker-push IMG=your-registry/provider-generic:v1.0.0

# Multi-platform
make docker-buildx IMG=your-registry/provider-generic:v1.0.0 \
  PLATFORMS=linux/amd64,linux/arm64
```

### Running Tests

```bash
# Unit tests
make test

# With coverage
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

### Local Development

```bash
# Run provider locally (uses your kubeconfig)
make run

# Or run directly
go run cmd/provider/main.go \
  --config-configmap=provider-generic-config \
  --config-namespace=crossplane-system
```

---

## Architecture

### Components

```
┌─────────────────────────────────────────────────────────┐
│                  Kubernetes API Server                   │
│                   ManagedResource CRD                    │
└────────────────────┬────────────────────────────────────┘
                     │
                     ▼
┌─────────────────────────────────────────────────────────┐
│            Generic Provider Controller                   │
│                                                          │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐  │
│  │   Config     │  │  Validator   │  │  API Client  │  │
│  │   Loader     │  │              │  │              │  │
│  └──────────────┘  └──────────────┘  └──────────────┘  │
└────────────────────┬────────────────────────────────────┘
                     │
                     ▼
              ┌──────────────┐
              │  External    │
              │  REST API    │
              └──────────────┘
```

### Data Flow

**Create Flow:**
```
User creates ManagedResource
    │
    ▼
Controller watches resource
    │
    ├─→ Load schema from ConfigMap
    ├─→ Parse parameters
    ├─→ Validate against schema
    ├─→ Apply defaults
    ├─→ POST to API
    ├─→ Extract resource ID
    └─→ Update status
```

**Update Flow:**
```
User updates ManagedResource
    │
    ▼
Controller detects change
    │
    ├─→ Validate new parameters
    ├─→ GET current state from API
    ├─→ PUT/PATCH to API
    └─→ Update status
```

**Delete Flow:**
```
User deletes ManagedResource
    │
    ▼
Controller detects deletion timestamp
    │
    ├─→ DELETE from API
    ├─→ Remove finalizer
    └─→ Kubernetes deletes resource
```

### Key Design Decisions

1. **Single CRD**: Simpler to manage, consistent UX
2. **Runtime Validation**: No CRD regeneration needed
3. **ConfigMap Configuration**: GitOps-friendly, hot-reload
4. **Generic Controller**: One codebase for all resources
5. **Finalizers**: Ensures proper cleanup

---

## Contributing

### Guidelines

1. **Code Style**: Follow Go best practices
2. **Testing**: Include tests for new features
3. **Documentation**: Update README for user-facing changes
4. **Commits**: Use descriptive commit messages
5. **PRs**: Reference issues, explain changes

### Development Workflow

```bash
# 1. Fork and clone
git clone <your-fork>
cd provider-generic

# 2. Create branch
git checkout -b feature/your-feature

# 3. Make changes
# Edit code...

# 4. Test
make test

# 5. Commit
git add .
git commit -m "feat: add your feature"

# 6. Push
git push origin feature/your-feature

# 7. Create PR
# Go to GitHub and create pull request
```

---

## FAQ

### Q: Can I use this with my existing API?

**A:** Yes! As long as your API follows REST conventions (POST for create, GET for read, PUT/PATCH for update, DELETE for delete), this provider can manage your resources.

### Q: How do I add a new resource type?

**A:** Edit the ConfigMap (`deploy/config.yaml`), add your resource schema, and apply it. No code changes needed!

### Q: Does it support nested JSON objects?

**A:** Yes! Use `type: object` with `properties` to define nested structures. See [Nested Objects Support](#nested-objects-support).

### Q: Can I validate complex patterns?

**A:** Yes! Use regex patterns, enums, min/max constraints, and field dependencies.

### Q: What happens if my API changes?

**A:** Update the schema in the ConfigMap. The controller will reload automatically. Resources will be validated against the new schema on next reconciliation.

### Q: Can I import existing resources?

**A:** Not currently, but it's on the roadmap. For now, you need to create resources through the provider.

### Q: How do I handle API rate limiting?

**A:** The provider has built-in retry logic with exponential backoff. You can also adjust reconciliation frequency in the controller configuration.

### Q: Can I run multiple replicas?

**A:** Yes! The provider supports leader election. Deploy with multiple replicas for high availability.

### Q: How do I monitor the provider?

**A:** The provider exposes Prometheus metrics on `:8080/metrics` and provides structured logging.

---

## License

Apache License 2.0

---

## Support

- **Documentation**: This README and [IMPLEMENTATION_GUIDE.md](IMPLEMENTATION_GUIDE.md)
- **Examples**: See `examples/` directory
- **Issues**: Create a GitHub issue with details

---

## Quick Reference

### Common Commands

```bash
# List resources
kubectl get managedresources

# Get details
kubectl describe managedresource <name>

# Check logs
kubectl logs -n crossplane-system -l app=provider-generic

# Edit resource
kubectl edit managedresource <name>

# Delete resource
kubectl delete managedresource <name>

# View full status
kubectl get managedresource <name> -o yaml

# Check conditions
kubectl get managedresource <name> -o jsonpath='{.status.conditions}' | jq
```

### File Locations

- **CRD**: `package/crds/platform.company.io_managedresources.yaml`
- **ConfigMap**: `deploy/config.yaml`
- **Deployment**: `deploy/deployment.yaml`
- **RBAC**: `deploy/rbac.yaml`
- **Credentials**: `deploy/credentials-secret.yaml`
- **Examples**: `examples/*.yaml`

### API Endpoints

The provider expects your API to support:

- **Create**: `POST /api/<resource-type>`
- **Read**: `GET /api/<resource-type>/{id}`
- **Update**: `PUT /api/<resource-type>/{id}` or `PATCH`
- **Delete**: `DELETE /api/<resource-type>/{id}`

### Status Conditions

- **Ready**: Resource is available for use
- **Synced**: Resource state matches desired state

---

**Built with ❤️ for Crossplane**

This provider demonstrates the power of Kubernetes operators and Crossplane's managed resource pattern. It's production-ready, fully tested, and actively maintained.

For implementation details, see [IMPLEMENTATION_GUIDE.md](IMPLEMENTATION_GUIDE.md).
