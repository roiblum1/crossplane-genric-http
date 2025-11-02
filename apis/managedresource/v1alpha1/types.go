package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	xpv1 "github.com/crossplane/crossplane-runtime/apis/common/v1"
)

// ManagedResourceSpec defines the desired state of ManagedResource
type ManagedResourceSpec struct {
	xpv1.ResourceSpec `json:",inline"`

	// ResourceType specifies the type of resource to create (e.g., MongoDB, ElasticSearch, S3)
	// +kubebuilder:validation:Required
	ResourceType string `json:"resourceType"`

	// Parameters contains the resource-specific parameters as a raw JSON object
	// This allows for dynamic schema based on the ResourceType
	// +kubebuilder:validation:Required
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Type=object
	Parameters runtime.RawExtension `json:"parameters"`

	// ForProvider contains the configuration for the resource
	ForProvider ManagedResourceParameters `json:"forProvider,omitempty"`
}

// ManagedResourceParameters are the configurable fields of a ManagedResource.
type ManagedResourceParameters struct {
	// APIEndpointOverride allows overriding the default API endpoint for this resource
	// +optional
	APIEndpointOverride *string `json:"apiEndpointOverride,omitempty"`

	// Tags are key-value pairs to tag the resource
	// +optional
	Tags map[string]string `json:"tags,omitempty"`
}

// ManagedResourceObservation are the observable fields of a ManagedResource.
type ManagedResourceObservation struct {
	// ResourceID is the unique identifier assigned by the API
	// +optional
	ResourceID string `json:"resourceId,omitempty"`

	// Status is the current status of the resource from the API
	// +optional
	Status string `json:"status,omitempty"`

	// Endpoint is the access endpoint for the resource (if applicable)
	// +optional
	Endpoint string `json:"endpoint,omitempty"`

	// CreatedAt is the timestamp when the resource was created
	// +optional
	CreatedAt string `json:"createdAt,omitempty"`

	// LastSyncTime is the last time the resource was synchronized
	// +optional
	LastSyncTime *metav1.Time `json:"lastSyncTime,omitempty"`

	// Response contains the full API response
	// +optional
	// +kubebuilder:pruning:PreserveUnknownFields
	Response runtime.RawExtension `json:"response,omitempty"`
}

// ManagedResourceStatus defines the observed state of ManagedResource.
type ManagedResourceStatus struct {
	xpv1.ResourceStatus `json:",inline"`
	AtProvider          ManagedResourceObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="RESOURCE-TYPE",type="string",JSONPath=".spec.resourceType"
// +kubebuilder:printcolumn:name="RESOURCE-ID",type="string",JSONPath=".status.atProvider.resourceId"
// +kubebuilder:printcolumn:name="STATUS",type="string",JSONPath=".status.atProvider.status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Cluster,categories={crossplane,managed,generic}

// ManagedResource is a managed resource that represents a generic API resource.
type ManagedResource struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ManagedResourceSpec   `json:"spec"`
	Status ManagedResourceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ManagedResourceList contains a list of ManagedResource
type ManagedResourceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ManagedResource `json:"items"`
}
