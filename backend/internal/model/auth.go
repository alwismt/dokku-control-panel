package model

import "time"

type User struct{ ID, Name, Email, Role string }
type Session struct {
	ID        string
	Token     string `json:"-"`
	ExpiresAt time.Time
	User      User
}
