package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	commonv1alpha1 "github.com/kyleseneker/arrchitect/api/common/v1alpha1"
)

// NZBHydra2Spec defines the desired state of NZBHydra2.
// +kubebuilder:validation:XValidation:rule="!has(self.reconcile) || ((!has(self.reconcile.prune) || !self.reconcile.prune) && (!has(self.reconcile.deletionPolicy) || self.reconcile.deletionPolicy != 'delete'))",message="NZBHydra2 does not support prune or deletionPolicy delete"
type NZBHydra2Spec struct {
	// connection defines how to connect to NZBHydra2.
	// +required
	Connection NZBHydra2Connection `json:"connection,omitzero"`

	// reconcile configures reconciliation behavior.
	// +optional
	Reconcile *commonv1alpha1.ReconcileConfig `json:"reconcile,omitempty"`

	// searching configures NZBHydra2's global search options.
	// +optional
	Searching *NZBHydra2Searching `json:"searching,omitempty"`

	// indexers are Newznab and Torznab indexers to create or update by name.
	// Indexers omitted from the spec are left alone.
	// +optional
	// +listType=map
	// +listMapKey=name
	Indexers []NZBHydra2Indexer `json:"indexers,omitempty"`
}

// NZBHydra2Connection defines the admin connection to NZBHydra2.
type NZBHydra2Connection struct {
	// url is the base URL, including NZBHydra2's URL base if set.
	// +required
	// +kubebuilder:validation:Pattern=`^https?://[^/@?#]+(/[^?#]*)?$`
	// +kubebuilder:validation:MinLength=1
	URL string `json:"url,omitempty"`

	// basicAuth references administrator credentials for HTTP Basic authentication.
	// Omit only when the admin API does not require authentication.
	// +optional
	BasicAuth NZBHydra2BasicAuth `json:"basicAuth,omitzero"`

	// tls configures TLS settings for the connection.
	// +optional
	TLS *commonv1alpha1.TLSConfig `json:"tls,omitempty"`
}

// NZBHydra2BasicAuth references credentials in the resource's namespace.
type NZBHydra2BasicAuth struct {
	// usernameSecretRef references the administrator username.
	// +required
	UsernameSecretRef commonv1alpha1.SecretKeyRef `json:"usernameSecretRef,omitempty"`

	// passwordSecretRef references the administrator password.
	// +required
	PasswordSecretRef commonv1alpha1.SecretKeyRef `json:"passwordSecretRef,omitempty"`
}

// NZBHydra2Searching configures global search options.
type NZBHydra2Searching struct {
	// timeout is the default indexer timeout in seconds.
	// +optional
	// +kubebuilder:validation:Minimum=1
	Timeout int32 `json:"timeout,omitempty"`

	// maxAge is the maximum result age in days.
	// +optional
	// +kubebuilder:validation:Minimum=0
	MaxAge *int32 `json:"maxAge,omitempty"`

	// ignorePassworded filters password-protected results.
	// +optional
	IgnorePassworded *bool `json:"ignorePassworded,omitempty"`
}

// NZBHydra2Indexer configures a Newznab or Torznab indexer.
type NZBHydra2Indexer struct {
	// name identifies the indexer in NZBHydra2.
	// +required
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name,omitempty"`

	// host is the indexer's base URL without credentials or query parameters.
	// +required
	// +kubebuilder:validation:Pattern=`^https?://[^/@?#]+(/[^?#]*)?$`
	// +kubebuilder:validation:MinLength=1
	Host string `json:"host,omitempty"`

	// searchModuleType selects Newznab or Torznab.
	// +required
	// +kubebuilder:validation:Enum=NEWZNAB;TORZNAB
	SearchModuleType string `json:"searchModuleType,omitempty"`

	// apiKeySecretRef references the indexer's API key.
	// Omit to keep the key NZBHydra2 already has.
	// +optional
	APIKeySecretRef *commonv1alpha1.SecretKeyRef `json:"apiKeySecretRef,omitempty"`

	// apiPath overrides the indexer's API path.
	// +optional
	// +kubebuilder:validation:Pattern=`^/[^?#]*$`
	// +kubebuilder:validation:MinLength=1
	APIPath string `json:"apiPath,omitempty"`

	// state enables or disables the indexer. Omit to leave state to NZBHydra2.
	// +optional
	// +kubebuilder:validation:Enum=ENABLED;DISABLED_USER
	State string `json:"state,omitempty"`

	// score sets the indexer's priority for duplicate results.
	// +optional
	Score *int32 `json:"score,omitempty"`
}

// NZBHydra2Status defines the observed state of NZBHydra2.
// +kubebuilder:validation:MinProperties=1
type NZBHydra2Status struct {
	commonv1alpha1.ConfigStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:categories=arrchitect
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=`.status.conditions[?(@.type=="Ready")].reason`
// +kubebuilder:printcolumn:name="Last Sync",type="date",JSONPath=`.status.lastSyncTime`
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=`.metadata.creationTimestamp`

// NZBHydra2 configures an existing NZBHydra2 instance.
type NZBHydra2 struct {
	metav1.TypeMeta `json:",inline"`
	// metadata is the standard object metadata.
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec is the desired state of NZBHydra2.
	// +required
	Spec NZBHydra2Spec `json:"spec,omitzero"`

	// status is the observed state of NZBHydra2.
	// +optional
	Status NZBHydra2Status `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// NZBHydra2List contains a list of NZBHydra2 resources.
type NZBHydra2List struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []NZBHydra2 `json:"items"`
}

func (c *NZBHydra2) GetConfigStatus() *commonv1alpha1.ConfigStatus       { return &c.Status.ConfigStatus }
func (c *NZBHydra2) GetReconcileConfig() *commonv1alpha1.ReconcileConfig { return c.Spec.Reconcile }
