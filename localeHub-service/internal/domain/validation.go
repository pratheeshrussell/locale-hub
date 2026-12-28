package domain

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	slugRegexp    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)
	bcp47Regexp   = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8})*$`)
	emailRegexp   = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	segmentRegexp = regexp.MustCompile(`^[A-Za-z0-9_\-@]+$`)

	reservedSlugs = map[string]bool{
		"admin":   true,
		"api":     true,
		"auth":    true,
		"docs":    true,
		"health":  true,
		"healthz": true,
		"readyz":  true,
		"openapi": true,
		"setup":   true,
		"users":   true,
		"v1":      true,
	}
)

// ValidateSlug checks project slug syntax and reserved words.
func ValidateSlug(slug string) error {
	slug = strings.TrimSpace(slug)
	if !slugRegexp.MatchString(slug) {
		return NewValidationError("slug must be 3-64 lowercase alphanumeric characters or hyphens", map[string]string{
			"slug": "must match ^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$",
		})
	}
	if reservedSlugs[slug] {
		return NewValidationError(fmt.Sprintf("slug %q is reserved", slug), map[string]string{
			"slug": "reserved keyword",
		})
	}
	return nil
}

// NormalizeLocaleCode validates and normalizes a BCP 47 locale tag (e.g., en, en-US, zh-Hans-CN).
func NormalizeLocaleCode(code string) (string, error) {
	code = strings.TrimSpace(code)
	if !bcp47Regexp.MatchString(code) || len(code) > 35 {
		return "", NewValidationError(fmt.Sprintf("invalid BCP 47 locale code %q", code), map[string]string{
			"code": "must be a valid BCP 47 tag such as en, ta, de, en-US, pt-BR",
		})
	}
	parts := strings.Split(code, "-")
	parts[0] = strings.ToLower(parts[0])
	for i := 1; i < len(parts); i++ {
		switch len(parts[i]) {
		case 2:
			parts[i] = strings.ToUpper(parts[i])
		case 4:
			parts[i] = strings.ToUpper(parts[i][:1]) + strings.ToLower(parts[i][1:])
		default:
			parts[i] = strings.ToLower(parts[i])
		}
	}
	return strings.Join(parts, "-"), nil
}

// ValidateEmail checks basic email format and returns lowercased address.
func ValidateEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !emailRegexp.MatchString(email) || len(email) > 254 {
		return "", NewValidationError("invalid email address", map[string]string{"email": "must be a valid email"})
	}
	return email, nil
}

// ValidateKeyPath validates a dotted translation key and returns its top-level namespace.
func ValidateKeyPath(key string, maxDepth int) (string, error) {
	if maxDepth <= 0 {
		maxDepth = 16
	}
	if key == "" || len(key) > 512 {
		return "", NewValidationError("translation key must be between 1 and 512 characters", map[string]string{"key": "invalid length"})
	}
	segments := strings.Split(key, ".")
	if len(segments) > maxDepth {
		return "", NewValidationError(fmt.Sprintf("translation key exceeds maximum nesting depth of %d", maxDepth), map[string]string{"key": "too deeply nested"})
	}
	for _, seg := range segments {
		if seg == "" || !segmentRegexp.MatchString(seg) {
			return "", NewValidationError(
				fmt.Sprintf("invalid key segment %q in %q: segments must contain only letters, digits, '_', '-', or '@'", seg, key),
				map[string]string{"key": "invalid segment"},
			)
		}
	}
	if len(segments) == 1 {
		return "", nil
	}
	return segments[0], nil
}

// CheckKeyPathConflict returns an error if candidate conflicts as an ancestor or descendant of any key in existing.
func CheckKeyPathConflict(existing []string, candidate string) error {
	candPrefix := candidate + "."
	for _, k := range existing {
		if k == candidate {
			continue
		}
		if strings.HasPrefix(k, candPrefix) {
			return NewValidationError(
				fmt.Sprintf("key %q conflicts with existing nested key %q", candidate, k),
				map[string]string{"key": "path conflict with descendant"},
			)
		}
		if strings.HasPrefix(candidate, k+".") {
			return NewValidationError(
				fmt.Sprintf("key %q conflicts with existing leaf key %q", candidate, k),
				map[string]string{"key": "path conflict with ancestor"},
			)
		}
	}
	return nil
}
