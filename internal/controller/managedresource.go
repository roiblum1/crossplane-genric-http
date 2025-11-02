package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	xpv1 "github.com/crossplane/crossplane-runtime/apis/common/v1"
	"github.com/crossplane/crossplane-runtime/pkg/logging"
	"github.com/crossplane/crossplane-runtime/pkg/meta"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/company/provider-generic/apis/managedresource/v1alpha1"
	apiclient "github.com/company/provider-generic/internal/client"
	"github.com/company/provider-generic/internal/config"
	"github.com/company/provider-generic/internal/validator"
)

const (
	errNotManagedResource = "managed resource is not a ManagedResource custom resource"
	errGetSecret          = "cannot get credentials secret"
	errGetConfig          = "cannot get resource configuration"
	errTrackPCUsage       = "cannot track ProviderConfig usage"
	errGetPC              = "cannot get ProviderConfig"
	errNewClient          = "cannot create new API client"
	errValidateParams     = "cannot validate parameters"
	errCreateResource     = "cannot create resource"
	errUpdateResource     = "cannot update resource"
	errDeleteResource     = "cannot delete resource"
	errGetResource        = "cannot get resource"
	errParseParams        = "cannot parse parameters"

	finalizerName = "finalizer.managedresource.platform.company.io"
)

// Setup adds a controller that reconciles ManagedResource managed resources.
func Setup(mgr ctrl.Manager, l logging.Logger, cfg *config.ResourceConfig, configMapName, configMapNamespace string) error {
	name := "managedresource"

	r := &Reconciler{
		client:             mgr.GetClient(),
		log:                l,
		resourceConfig:     cfg,
		configMapName:      configMapName,
		configMapNamespace: configMapNamespace,
	}

	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		For(&v1alpha1.ManagedResource{}).
		Complete(r)
}

// Reconciler reconciles ManagedResource resources
type Reconciler struct {
	client             client.Client
	log                logging.Logger
	resourceConfig     *config.ResourceConfig
	configMapName      string
	configMapNamespace string
}

// Reconcile reconciles a ManagedResource resource
func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := r.log.WithValues("request", req)
	log.Debug("Reconciling ManagedResource")

	// Fetch the ManagedResource instance
	cr := &v1alpha1.ManagedResource{}
	if err := r.client.Get(ctx, req.NamespacedName, cr); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Reload configuration from ConfigMap
	if err := r.reloadConfig(ctx); err != nil {
		log.Debug("Failed to reload config", "error", err)
		// Continue with existing config
	}

	// Get resource schema
	schema, err := r.resourceConfig.GetResourceSchema(cr.Spec.ResourceType)
	if err != nil {
		log.Debug("Resource type not found", "resourceType", cr.Spec.ResourceType)
		r.updateCondition(cr, false, "ResourceSchemaNotFound", err.Error())
		return ctrl.Result{}, r.client.Status().Update(ctx, cr)
	}

	// Parse parameters
	params, err := r.parseParameters(cr)
	if err != nil {
		log.Debug("Failed to parse parameters", "error", err)
		r.updateCondition(cr, false, "InvalidParameters", err.Error())
		return ctrl.Result{}, r.client.Status().Update(ctx, cr)
	}

	// Validate parameters
	v := validator.NewValidator(schema)
	validatedParams, err := v.ValidateAndApplyDefaults(params)
	if err != nil {
		log.Debug("Validation failed", "error", err)
		r.updateCondition(cr, false, "ValidationFailed", err.Error())
		return ctrl.Result{}, r.client.Status().Update(ctx, cr)
	}

	// Get API credentials
	apiClient, err := r.getAPIClient(ctx, cr)
	if err != nil {
		log.Debug("Failed to create API client", "error", err)
		r.updateCondition(cr, false, "AuthenticationFailed", err.Error())
		return ctrl.Result{}, r.client.Status().Update(ctx, cr)
	}

	// Handle deletion
	if !cr.DeletionTimestamp.IsZero() {
		return r.handleDelete(ctx, cr, apiClient, schema)
	}

	// Add finalizer if not present
	if !meta.FinalizerExists(cr, finalizerName) {
		meta.AddFinalizer(cr, finalizerName)
		if err := r.client.Update(ctx, cr); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Check if resource exists
	if cr.Status.AtProvider.ResourceID != "" {
		return r.handleUpdate(ctx, cr, apiClient, schema, validatedParams)
	}

	// Create new resource
	return r.handleCreate(ctx, cr, apiClient, schema, validatedParams)
}

// handleCreate creates a new resource
func (r *Reconciler) handleCreate(ctx context.Context, cr *v1alpha1.ManagedResource,
	apiClient *apiclient.APIClient, schema *config.ResourceSchema, params map[string]interface{}) (ctrl.Result, error) {

	r.log.Debug("Creating resource", "resourceType", cr.Spec.ResourceType)

	resp, err := apiClient.CreateResource(ctx, cr.Spec.ResourceType, params)
	if err != nil {
		r.updateCondition(cr, false, "CreationFailed", err.Error())
		_ = r.client.Status().Update(ctx, cr)
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}

	// Extract resource ID
	resourceID, ok := apiclient.ExtractFieldAsString(resp, schema.IDField)
	if !ok {
		err := fmt.Errorf("failed to extract resource ID from field %q", schema.IDField)
		r.updateCondition(cr, false, "CreationFailed", err.Error())
		_ = r.client.Status().Update(ctx, cr)
		return ctrl.Result{}, err
	}

	// Update status
	cr.Status.AtProvider.ResourceID = resourceID
	if schema.StatusField != "" {
		if status, ok := apiclient.ExtractFieldAsString(resp, schema.StatusField); ok {
			cr.Status.AtProvider.Status = status
		}
	}

	// Store full response
	if respBytes, err := json.Marshal(resp); err == nil {
		cr.Status.AtProvider.Response.Raw = respBytes
	}

	now := metav1.Now()
	cr.Status.AtProvider.CreatedAt = now.Format(time.RFC3339)
	cr.Status.AtProvider.LastSyncTime = &now

	r.updateCondition(cr, true, "ResourceCreated", "Resource created successfully")

	if err := r.client.Status().Update(ctx, cr); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 5 * time.Minute}, nil
}

// handleUpdate updates an existing resource
func (r *Reconciler) handleUpdate(ctx context.Context, cr *v1alpha1.ManagedResource,
	apiClient *apiclient.APIClient, schema *config.ResourceSchema, params map[string]interface{}) (ctrl.Result, error) {

	r.log.Debug("Checking resource status", "resourceType", cr.Spec.ResourceType, "resourceID", cr.Status.AtProvider.ResourceID)

	// Get current state from API
	resp, err := apiClient.GetResource(ctx, cr.Spec.ResourceType, cr.Status.AtProvider.ResourceID)
	if err != nil {
		if httpErr, ok := err.(*apiclient.HTTPError); ok && httpErr.StatusCode == 404 {
			// Resource doesn't exist, recreate it
			r.log.Debug("Resource not found, recreating", "resourceID", cr.Status.AtProvider.ResourceID)
			cr.Status.AtProvider.ResourceID = ""
			_ = r.client.Status().Update(ctx, cr)
			return ctrl.Result{Requeue: true}, nil
		}

		r.updateCondition(cr, false, "SyncFailed", err.Error())
		_ = r.client.Status().Update(ctx, cr)
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}

	// Update status from current state
	if schema.StatusField != "" {
		if status, ok := apiclient.ExtractFieldAsString(resp, schema.StatusField); ok {
			cr.Status.AtProvider.Status = status
		}
	}

	// Store full response
	if respBytes, err := json.Marshal(resp); err == nil {
		cr.Status.AtProvider.Response.Raw = respBytes
	}

	now := metav1.Now()
	cr.Status.AtProvider.LastSyncTime = &now

	// Check if update is needed (simple approach: always try to update)
	// In production, you might want to compare params with current state
	_, updateErr := apiClient.UpdateResource(ctx, cr.Spec.ResourceType, cr.Status.AtProvider.ResourceID, params)
	if updateErr != nil {
		r.log.Debug("Update failed (might be expected if API doesn't support updates)", "error", updateErr)
		// Don't fail on update errors, as some resources might not support updates
	}

	r.updateCondition(cr, true, "ResourceReady", "Resource is ready")

	if err := r.client.Status().Update(ctx, cr); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 5 * time.Minute}, nil
}

// handleDelete deletes a resource
func (r *Reconciler) handleDelete(ctx context.Context, cr *v1alpha1.ManagedResource,
	apiClient *apiclient.APIClient, schema *config.ResourceSchema) (ctrl.Result, error) {

	if !meta.FinalizerExists(cr, finalizerName) {
		return ctrl.Result{}, nil
	}

	r.log.Debug("Deleting resource", "resourceType", cr.Spec.ResourceType, "resourceID", cr.Status.AtProvider.ResourceID)

	if cr.Status.AtProvider.ResourceID != "" {
		err := apiClient.DeleteResource(ctx, cr.Spec.ResourceType, cr.Status.AtProvider.ResourceID)
		if err != nil {
			// If 404, resource already deleted
			if httpErr, ok := err.(*apiclient.HTTPError); ok && httpErr.StatusCode == 404 {
				r.log.Debug("Resource already deleted", "resourceID", cr.Status.AtProvider.ResourceID)
			} else {
				r.updateCondition(cr, false, "DeletionFailed", err.Error())
				_ = r.client.Status().Update(ctx, cr)
				return ctrl.Result{RequeueAfter: 30 * time.Second}, err
			}
		}
	}

	// Remove finalizer
	meta.RemoveFinalizer(cr, finalizerName)
	if err := r.client.Update(ctx, cr); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// parseParameters parses the parameters from RawExtension
func (r *Reconciler) parseParameters(cr *v1alpha1.ManagedResource) (map[string]interface{}, error) {
	if len(cr.Spec.Parameters.Raw) == 0 {
		return make(map[string]interface{}), nil
	}

	var params map[string]interface{}
	if err := json.Unmarshal(cr.Spec.Parameters.Raw, &params); err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal parameters")
	}

	return params, nil
}

// getAPIClient creates an API client with credentials
func (r *Reconciler) getAPIClient(ctx context.Context, cr *v1alpha1.ManagedResource) (*apiclient.APIClient, error) {
	// Get credentials from referenced secret
	if cr.Spec.ProviderConfigReference == nil {
		return nil, errors.New("providerConfigRef is required")
	}

	// For this implementation, we'll get the token from a secret
	// In production, you would use ProviderConfig
	secretName := cr.Spec.ProviderConfigReference.Name
	secret := &corev1.Secret{}
	if err := r.client.Get(ctx, types.NamespacedName{
		Name:      secretName,
		Namespace: "crossplane-system", // or configuration namespace
	}, secret); err != nil {
		return nil, errors.Wrap(err, "failed to get credentials secret")
	}

	token := string(secret.Data["token"])
	if token == "" {
		return nil, errors.New("token not found in secret")
	}

	baseURL := r.resourceConfig.APIBaseURL
	if baseURL == "" {
		baseURL = string(secret.Data["apiBaseURL"])
	}

	return apiclient.NewAPIClient(baseURL, token, r.resourceConfig), nil
}

// reloadConfig reloads the configuration from ConfigMap
func (r *Reconciler) reloadConfig(ctx context.Context) error {
	if r.configMapName == "" {
		return nil
	}

	cm := &corev1.ConfigMap{}
	if err := r.client.Get(ctx, types.NamespacedName{
		Name:      r.configMapName,
		Namespace: r.configMapNamespace,
	}, cm); err != nil {
		return errors.Wrap(err, "failed to get configmap")
	}

	configData, ok := cm.Data["config.yaml"]
	if !ok {
		return errors.New("config.yaml not found in configmap")
	}

	cfg, err := config.LoadConfigFromBytes([]byte(configData))
	if err != nil {
		return errors.Wrap(err, "failed to load config")
	}

	// Update the configuration
	r.resourceConfig = cfg

	return nil
}

// updateCondition updates the resource condition
func (r *Reconciler) updateCondition(cr *v1alpha1.ManagedResource, ready bool, reason, message string) {
	status := corev1.ConditionTrue
	if !ready {
		status = corev1.ConditionFalse
	}

	conditionReason := xpv1.ReasonAvailable
	if !ready {
		conditionReason = xpv1.ReasonUnavailable
	}

	cr.Status.SetConditions(xpv1.Condition{
		Type:               xpv1.TypeReady,
		Status:             status,
		LastTransitionTime: metav1.Now(),
		Reason:             conditionReason,
	})

	syncReason := xpv1.ReasonReconcileSuccess
	if !ready {
		syncReason = xpv1.ReasonReconcileError
	}

	cr.Status.SetConditions(xpv1.Condition{
		Type:               xpv1.TypeSynced,
		Status:             status,
		LastTransitionTime: metav1.Now(),
		Reason:             syncReason,
	})
}
