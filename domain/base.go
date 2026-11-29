package domain

import "time"

type Base struct {
	ID        uint      `json:"id"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	CreatedBy *uint     `json:"created_by,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	UpdatedBy *uint     `json:"updated_by,omitempty"`
}
