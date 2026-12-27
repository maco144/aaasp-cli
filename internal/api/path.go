package api

import (
	"fmt"
	"net/url"
)

// PathSegment escapes id so it is sent as exactly one URL path segment.
// "/", "?", "#" and "%" are percent-encoded, and the dot segments "." and ".."
// (which servers and proxies resolve against the parent path) are rejected,
// as is the empty string.
func PathSegment(id string) (string, error) {
	switch id {
	case "", ".", "..":
		return "", fmt.Errorf("invalid id %q", id)
	}
	return url.PathEscape(id), nil
}
