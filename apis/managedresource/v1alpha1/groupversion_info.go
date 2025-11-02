// Package v1alpha1 contains API Schema definitions for the platform v1alpha1 API group
// +kubebuilder:object:generate=true
// +groupName=platform.company.io
// +versionName=v1alpha1
package v1alpha1

import (
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/scheme"
)

var (
	// GroupVersion is group version used to register these objects
	GroupVersion = schema.GroupVersion{Group: "platform.company.io", Version: "v1alpha1"}

	// SchemeBuilder is used to add go types to the GroupVersionKind scheme
	SchemeBuilder = &scheme.Builder{GroupVersion: GroupVersion}

	// AddToScheme adds the types in this group-version to the given scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

// ManagedResource type metadata.
var (
	ManagedResourceKind             = "ManagedResource"
	ManagedResourceGroupKind        = schema.GroupKind{Group: GroupVersion.Group, Kind: ManagedResourceKind}
	ManagedResourceKindAPIVersion   = ManagedResourceKind + "." + GroupVersion.String()
	ManagedResourceGroupVersionKind = GroupVersion.WithKind(ManagedResourceKind)
)

func init() {
	SchemeBuilder.Register(&ManagedResource{}, &ManagedResourceList{})
}
