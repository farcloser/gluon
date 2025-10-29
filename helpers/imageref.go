// Package helpers provides utility functions for image reference parsing and manifest operations.
package helpers

import "strings"

const pathSeparator = "/"

// ParsedImageRef represents a parsed image reference.
type ParsedImageRef struct {
	Domain  string
	Name    string
	Version string
}

// ParseImageReference parses an image reference into domain, name, and version components.
// Examples:
//   - domain.com/owner/name:xyz -> domain.com, owner/name, xyz
//   - owner/name:xyz -> docker.io, owner/name, xyz
//   - name:xyz -> docker.io, library/name, xyz
func ParseImageReference(ref string) ParsedImageRef {
	// Split tag first
	var version string

	nameWithDomain := ref

	if idx := strings.LastIndex(ref, ":"); idx != -1 {
		version = ref[idx+1:]
		nameWithDomain = ref[:idx]
	} else {
		version = "latest"
	}

	// Count slashes to determine structure
	slashCount := strings.Count(nameWithDomain, pathSeparator)

	var domain, name string

	switch slashCount {
	case 0:
		// Just "name" -> docker.io/library/name
		domain = "docker.io"
		name = "library/" + nameWithDomain

	case 1:
		// "owner/name" or "domain.com/name"
		parts := strings.SplitN(nameWithDomain, pathSeparator, 2)
		// Check if first part looks like a domain (contains dot)
		if strings.Contains(parts[0], ".") {
			domain = parts[0]
			name = parts[1]
		} else {
			// owner/name -> docker.io/owner/name
			domain = "docker.io"
			name = nameWithDomain
		}

	default:
		// 2+ slashes: "domain.com/owner/name" or more levels
		parts := strings.SplitN(nameWithDomain, pathSeparator, 2)
		domain = parts[0]
		name = parts[1]
	}

	return ParsedImageRef{
		Domain:  domain,
		Name:    name,
		Version: version,
	}
}

// FullReference returns the fully qualified image reference.
func (p ParsedImageRef) FullReference() string {
	return p.Domain + pathSeparator + p.Name + ":" + p.Version
}

// ShortName returns the last component of the name (after last slash).
func (p ParsedImageRef) ShortName() string {
	if idx := strings.LastIndex(p.Name, pathSeparator); idx != -1 {
		return p.Name[idx+1:]
	}

	return p.Name
}
