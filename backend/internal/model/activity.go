package model

import "time"

type Actor struct {
	ID    string
	Email string
}

type ActivityEntry struct {
	ID           string    `json:"id"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resourceType"`
	ResourceName *string   `json:"resourceName"`
	UserID       *string   `json:"userId"`
	UserEmail    *string   `json:"userEmail"`
	Result       string    `json:"result"`
	Message      *string   `json:"message"`
	Metadata     any       `json:"metadata"`
	CreatedAt    time.Time `json:"createdAt"`
}
