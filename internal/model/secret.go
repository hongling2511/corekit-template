package model

// Secret is a resource that belongs to a user: an API key, whose
// ID and Key sign requests made as the user (the auth strategy hmac). Key
// is set only on the secret Create returns: it is shown once.
type Secret struct {
	ID     string `json:"id"`
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Key    string `json:"key,omitempty"` // only in the answer to the secret's creation
} //	@name	Secret
