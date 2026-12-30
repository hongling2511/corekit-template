// Package model holds the plain structs the layers pass each other. They
// know nothing of HTTP or of the database.
package model

// User is a resource.
type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
} //	@name	User
