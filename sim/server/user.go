package server

type User struct {
	UID         string
	Permissions []string
	Username    string
	Avatar      string
	Color       string
	Chatblocked bool
}
