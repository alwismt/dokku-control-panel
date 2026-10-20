package model

type ServiceInfo struct {
	Plugin  string            `json:"plugin"`
	Name    string            `json:"name"`
	Status  *string           `json:"status"`
	Version *string           `json:"version"`
	Links   []string          `json:"links"`
	Details map[string]string `json:"details,omitempty"`
}
