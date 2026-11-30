package v1alpha1

import (
	common "github.com/kyleseneker/arrchitect/api/common/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TransmissionSpec defines the desired session settings of Transmission.
// +kubebuilder:validation:XValidation:rule="!has(self.reconcile) || ((!has(self.reconcile.prune) || !self.reconcile.prune) && (!has(self.reconcile.deletionPolicy) || self.reconcile.deletionPolicy != 'delete'))",message="Transmission does not support prune or deletionPolicy delete"
type TransmissionSpec struct {
	// connection defines how to connect to the Transmission RPC interface.
	// +required
	Connection TransmissionConnection `json:"connection,omitzero"`
	// reconcile configures reconciliation behavior.
	// +optional
	Reconcile *common.ReconcileConfig `json:"reconcile,omitempty"`
	// settings contains the session options to manage. Omitted options stay unchanged.
	// +optional
	Settings *TransmissionSettings `json:"settings,omitempty"`
}

// TransmissionConnection describes the Transmission RPC connection.
// +kubebuilder:validation:XValidation:rule="has(self.usernameSecretRef) == has(self.passwordSecretRef)",message="usernameSecretRef and passwordSecretRef must be provided together"
type TransmissionConnection struct {
	// url is the RPC base URL, normally ending in /transmission, without the /rpc suffix.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:Pattern=`^https?://[^/@?#]+(/[^?#]*)?$`
	URL string `json:"url,omitempty"`
	// usernameSecretRef references the HTTP Basic username.
	// +optional
	UsernameSecretRef *common.SecretKeyRef `json:"usernameSecretRef,omitempty"`
	// passwordSecretRef references the HTTP Basic password.
	// +optional
	PasswordSecretRef *common.SecretKeyRef `json:"passwordSecretRef,omitempty"`
	// tls configures TLS settings for the connection.
	// +optional
	TLS *common.TLSConfig `json:"tls,omitempty"`
}

// TransmissionSettings holds supported Transmission session options.
type TransmissionSettings struct {
	// downloadDir is the default download directory on the Transmission server.
	// +optional
	// +kubebuilder:validation:MinLength=1
	DownloadDir string `json:"downloadDir,omitempty"`
	// incompleteDir is the directory for incomplete downloads on the server.
	// +optional
	// +kubebuilder:validation:MinLength=1
	IncompleteDir string `json:"incompleteDir,omitempty"`
	// incompleteDirEnabled enables use of the incomplete directory.
	// +optional
	IncompleteDirEnabled *bool `json:"incompleteDirEnabled,omitempty"`
	// speedLimitDown is the global download speed limit in kB/s.
	// +optional
	// +kubebuilder:validation:Minimum=0
	SpeedLimitDown *int32 `json:"speedLimitDown,omitempty"`
	// speedLimitDownEnabled enables the global download speed limit.
	// +optional
	SpeedLimitDownEnabled *bool `json:"speedLimitDownEnabled,omitempty"`
	// speedLimitUp is the global upload speed limit in kB/s.
	// +optional
	// +kubebuilder:validation:Minimum=0
	SpeedLimitUp *int32 `json:"speedLimitUp,omitempty"`
	// speedLimitUpEnabled enables the global upload speed limit.
	// +optional
	SpeedLimitUpEnabled *bool `json:"speedLimitUpEnabled,omitempty"`
	// downloadQueueSize is the maximum number of active queued downloads.
	// +optional
	// +kubebuilder:validation:Minimum=0
	DownloadQueueSize *int32 `json:"downloadQueueSize,omitempty"`
	// downloadQueueEnabled enables the download queue.
	// +optional
	DownloadQueueEnabled *bool `json:"downloadQueueEnabled,omitempty"`
	// seedQueueSize is the maximum number of active queued seeds.
	// +optional
	// +kubebuilder:validation:Minimum=0
	SeedQueueSize *int32 `json:"seedQueueSize,omitempty"`
	// seedQueueEnabled enables the seed queue.
	// +optional
	SeedQueueEnabled *bool `json:"seedQueueEnabled,omitempty"`
	// seedRatioLimit is the default seeding ratio.
	// +optional
	SeedRatioLimit *common.Decimal `json:"seedRatioLimit,omitempty"`
	// seedRatioLimited enables the default seeding ratio limit.
	// +optional
	SeedRatioLimited *bool `json:"seedRatioLimited,omitempty"`
	// startAddedTorrents starts newly added torrents immediately.
	// +optional
	StartAddedTorrents *bool `json:"startAddedTorrents,omitempty"`
}

// TransmissionStatus defines the observed state of Transmission.
// +kubebuilder:validation:MinProperties=1
type TransmissionStatus struct {
	common.ConfigStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:categories=arrchitect
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=`.status.conditions[?(@.type=="Ready")].reason`
// +kubebuilder:printcolumn:name="Last Sync",type="date",JSONPath=`.status.lastSyncTime`
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=`.metadata.creationTimestamp`

// Transmission configures a running Transmission instance.
type Transmission struct {
	metav1.TypeMeta `json:",inline"`
	// metadata is the standard object metadata.
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`
	// spec is the desired state of Transmission.
	// +required
	Spec TransmissionSpec `json:"spec,omitzero"`
	// status is the observed state of Transmission.
	// +optional
	Status TransmissionStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// TransmissionList contains a list of Transmission resources.
type TransmissionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Transmission `json:"items"`
}

func (c *Transmission) GetConfigStatus() *common.ConfigStatus       { return &c.Status.ConfigStatus }
func (c *Transmission) GetReconcileConfig() *common.ReconcileConfig { return c.Spec.Reconcile }
