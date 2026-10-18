package model

type ProcessInfo struct {
	Type     string `json:"type"`
	Quantity int    `json:"quantity"`
}

type ProcessReport struct {
	Deployed      bool          `json:"deployed"`
	Running       bool          `json:"running"`
	RestoreOnBoot bool          `json:"restoreOnBoot"`
	RestartPolicy *string       `json:"restartPolicy"`
	ProcessCount  *int          `json:"processCount"`
	Processes     []ProcessInfo `json:"processes"`
}

type AppMetadata struct {
	DisplayName *string  `json:"displayName"`
	Description *string  `json:"description"`
	Notes       *string  `json:"notes"`
	Tags        []string `json:"tags"`
}

type Application struct {
	Name          string         `json:"name"`
	Status        string         `json:"status"`
	Deployed      bool           `json:"deployed"`
	Running       bool           `json:"running"`
	Domains       []string       `json:"domains"`
	Processes     []ProcessInfo  `json:"processes"`
	SSLEnabled    *bool          `json:"sslEnabled"`
	Metadata      *AppMetadata   `json:"metadata"`
	Report        *ProcessReport `json:"report"`
	DomainsReport *DomainsReport `json:"domainsReport"`
	SSL           *SSLInfo       `json:"ssl"`
}

type DomainsReport struct {
	AppEnabled    bool     `json:"appEnabled"`
	GlobalEnabled bool     `json:"globalEnabled"`
	GlobalDomains []string `json:"globalDomains"`
}
type SSLInfo struct {
	Enabled   bool     `json:"enabled"`
	Hostnames []string `json:"hostnames"`
	ExpiresAt *string  `json:"expiresAt"`
	StartsAt  *string  `json:"startsAt"`
	Issuer    *string  `json:"issuer"`
	Subject   *string  `json:"subject"`
	Verified  *string  `json:"verified"`
}
