package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	GlobalRoleSuperAdmin = "super_admin"
	GlobalRoleUser       = "user"

	ProjectRoleOwner  = "owner"
	ProjectRoleEditor = "editor"
	ProjectRoleViewer = "viewer"
)

// RoleRank returns numeric hierarchy for project roles.
func RoleRank(role string) int {
	switch role {
	case ProjectRoleOwner:
		return 3
	case ProjectRoleEditor:
		return 2
	case ProjectRoleViewer:
		return 1
	default:
		return 0
	}
}

type Actor struct {
	UserID     uuid.UUID
	Email      string
	Name       string
	GlobalRole string
	IPAddress  string
}

type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	GlobalRole   string    `json:"globalRole"`
	IsActive     bool      `json:"isActive"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type RefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	UserAgent string
	IPAddress string
	CreatedAt time.Time
}

type Project struct {
	ID                   uuid.UUID `json:"id"`
	Name                 string    `json:"name"`
	Slug                 string    `json:"slug"`
	Description          string    `json:"description"`
	DefaultLocale        string    `json:"defaultLocale"`
	IsPublicDelivery     bool      `json:"isPublicDelivery"`
	LatestReleaseVersion int       `json:"latestReleaseVersion"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

type ProjectSummary struct {
	Project
	Role                    string `json:"role"`
	LocaleCount             int    `json:"localeCount"`
	KeyCount                int    `json:"keyCount"`
	MissingTranslationCount int    `json:"missingTranslationCount"`
}

type ProjectMember struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"projectId"`
	UserID    uuid.UUID `json:"userId"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ProjectLocale struct {
	ID          uuid.UUID `json:"id"`
	ProjectID   uuid.UUID `json:"projectId"`
	Code        string    `json:"code"`
	DisplayName string    `json:"displayName"`
	BCP47Tag    string    `json:"bcp47Tag"`
	IsDefault   bool      `json:"isDefault"`
	CreatedAt   time.Time `json:"createdAt"`
}

type LocaleWithStats struct {
	ProjectLocale
	TotalKeys       int     `json:"totalKeys"`
	TranslatedKeys  int     `json:"translatedKeys"`
	MissingKeys     int     `json:"missingKeys"`
	CompletionRatio float64 `json:"completionRatio"`
}

type TranslationKey struct {
	ID          uuid.UUID `json:"id"`
	ProjectID   uuid.UUID `json:"projectId"`
	Key         string    `json:"key"`
	Namespace   string    `json:"namespace"`
	Description string    `json:"description"`
	Version     int       `json:"version"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type TranslationValue struct {
	ID               uuid.UUID       `json:"id"`
	ProjectID        uuid.UUID       `json:"projectId"`
	TranslationKeyID uuid.UUID       `json:"translationKeyId"`
	LocaleCode       string          `json:"localeCode"`
	Value            json.RawMessage `json:"value"`
	Version          int             `json:"version"`
	UpdatedBy        *uuid.UUID      `json:"updatedBy,omitempty"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

type TranslationKeyRow struct {
	TranslationKey
	Translations map[string]TranslationValue `json:"translations"`
}

type NamespaceSummary struct {
	Namespace   string `json:"namespace"`
	KeyCount    int    `json:"keyCount"`
	MissingKeys int    `json:"missingKeys"`
}

type KeyListFilter struct {
	Search        string
	Namespace     string
	MissingOnly   bool
	MissingLocale string
	Page          int
	Limit         int
}

type KeyListResult struct {
	Items      []TranslationKeyRow `json:"items"`
	Total      int                 `json:"total"`
	Page       int                 `json:"page"`
	Limit      int                 `json:"limit"`
	TotalPages int                 `json:"totalPages"`
}

type BulkTranslationItem struct {
	KeyID           uuid.UUID       `json:"keyId"`
	LocaleCode      string          `json:"localeCode"`
	Value           json.RawMessage `json:"value"`
	ExpectedVersion int             `json:"expectedVersion"`
	Delete          bool            `json:"delete,omitempty"`
}

type ImportMode string

const (
	ImportModeMerge   ImportMode = "merge"
	ImportModeReplace ImportMode = "replace"
)

type ImportDiffItem struct {
	Key      string          `json:"key"`
	OldValue json.RawMessage `json:"oldValue,omitempty"`
	NewValue json.RawMessage `json:"newValue,omitempty"`
}

type ImportPreview struct {
	Locale               string           `json:"locale"`
	Mode                 ImportMode       `json:"mode"`
	TotalUploadedKeys    int              `json:"totalUploadedKeys"`
	Added                []ImportDiffItem `json:"added"`
	Modified             []ImportDiffItem `json:"modified"`
	Removed              []ImportDiffItem `json:"removed"`
	UnchangedCount       int              `json:"unchangedCount"`
	MissingInUploadCount int              `json:"missingInUploadCount"`
}

type ImportResult struct {
	Locale         string     `json:"locale"`
	Mode           ImportMode `json:"mode"`
	AddedCount     int        `json:"addedCount"`
	ModifiedCount  int        `json:"modifiedCount"`
	RemovedCount   int        `json:"removedCount"`
	UnchangedCount int        `json:"unchangedCount"`
}

type Release struct {
	ID                  uuid.UUID  `json:"id"`
	ProjectID           uuid.UUID  `json:"projectId"`
	Version             int        `json:"version"`
	Description         string     `json:"description"`
	Changelog           string     `json:"changelog"`
	PublishedBy         *uuid.UUID `json:"publishedBy,omitempty"`
	PublishedByName     string     `json:"publishedByName"`
	RestoredFromVersion *int       `json:"restoredFromVersion,omitempty"`
	Locales             []string   `json:"locales"`
	TotalKeysCount      int        `json:"totalKeysCount"`
	ChangedKeysCount    int        `json:"changedKeysCount"`
	AddedKeysCount      int        `json:"addedKeysCount"`
	ModifiedKeysCount   int        `json:"modifiedKeysCount"`
	RemovedKeysCount    int        `json:"removedKeysCount"`
	MetadataHash        string     `json:"metadataHash"`
	CreatedAt           time.Time  `json:"createdAt"`
	PublishedAt         time.Time  `json:"publishedAt"`
}

type ReleaseTranslation struct {
	ID          uuid.UUID `json:"id"`
	ReleaseID   uuid.UUID `json:"releaseId"`
	LocaleCode  string    `json:"localeCode"`
	JSONContent string    `json:"jsonContent"`
	ContentHash string    `json:"contentHash"`
	ContentSize int       `json:"contentSize"`
	KeyCount    int       `json:"keyCount"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ReleaseLocaleSummary struct {
	LocaleCode  string `json:"localeCode"`
	ContentHash string `json:"contentHash"`
	ContentSize int    `json:"contentSize"`
	KeyCount    int    `json:"keyCount"`
}

type ReleaseDetail struct {
	Release
	Snapshots []ReleaseLocaleSummary `json:"snapshots"`
}

type ReleaseMetadata struct {
	Project       string    `json:"project"`
	Version       int       `json:"version"`
	DefaultLocale string    `json:"defaultLocale"`
	Locales       []string  `json:"locales"`
	PublishedAt   time.Time `json:"publishedAt"`
}

type DiffEntry struct {
	Key    string          `json:"key"`
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after,omitempty"`
}

type LocaleDiff struct {
	Locale         string      `json:"locale"`
	Added          []DiffEntry `json:"added"`
	Modified       []DiffEntry `json:"modified"`
	Removed        []DiffEntry `json:"removed"`
	UnchangedCount int         `json:"unchangedCount"`
}

type ReleaseDiff struct {
	FromVersion      int          `json:"fromVersion"`
	ToVersion        int          `json:"toVersion"`
	TotalAdded       int          `json:"totalAdded"`
	TotalModified    int          `json:"totalModified"`
	TotalRemoved     int          `json:"totalRemoved"`
	ChangedKeysCount int          `json:"changedKeysCount"`
	Locales          []LocaleDiff `json:"locales"`
}

type PublishPreview struct {
	CurrentLatestVersion int                `json:"currentLatestVersion"`
	NextVersion          int                `json:"nextVersion"`
	TotalKeys            int                `json:"totalKeys"`
	HasChanges           bool               `json:"hasChanges"`
	Diff                 ReleaseDiff        `json:"diff"`
	LocaleCompleteness   []LocaleWithStats  `json:"localeCompleteness"`
}

type ProjectAPIKey struct {
	ID         uuid.UUID  `json:"id"`
	ProjectID  uuid.UUID  `json:"projectId"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"keyPrefix"`
	KeyHash    string     `json:"-"`
	CreatedBy  *uuid.UUID `json:"createdBy,omitempty"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type CreatedAPIKey struct {
	ProjectAPIKey
	Secret string `json:"secret"`
}

type AuditLog struct {
	ID           int64           `json:"id"`
	ProjectID    *uuid.UUID      `json:"projectId,omitempty"`
	ActorType    string          `json:"actorType"`
	ActorID      *uuid.UUID      `json:"actorId,omitempty"`
	ActorLabel   string          `json:"actorLabel"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resourceType"`
	ResourceID   string          `json:"resourceId"`
	Metadata     json.RawMessage `json:"metadata"`
	IPAddress    string          `json:"ipAddress"`
	CreatedAt    time.Time       `json:"createdAt"`
}
