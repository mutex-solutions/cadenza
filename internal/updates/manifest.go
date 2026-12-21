package updates

// Manifest is an update as the protocol describes it.
type Manifest struct {
	ID             string            `json:"id"`
	CreatedAt      string            `json:"createdAt"`
	RuntimeVersion string            `json:"runtimeVersion"`
	LaunchAsset    Asset             `json:"launchAsset"`
	Assets         []Asset           `json:"assets"`
	Metadata       map[string]string `json:"metadata"`
	Extra          map[string]any    `json:"extra"`
}

// Asset is one file of an update. Hash is the base64url SHA-256 of the file
// without padding, which the app checks after downloading it.
type Asset struct {
	Hash          string `json:"hash"`
	Key           string `json:"key"`
	ContentType   string `json:"contentType"`
	FileExtension string `json:"fileExtension,omitempty"`
	URL           string `json:"url"`
}

// Directive is a protocol directive (noUpdateAvailable, rollBackToEmbedded).
type Directive struct {
	Type       string         `json:"type"`
	Parameters map[string]any `json:"parameters,omitempty"`
}

// The directive types the service sends.
const (
	DirectiveNoUpdate = "noUpdateAvailable"
	DirectiveEmbedded = "rollBackToEmbedded"
)
