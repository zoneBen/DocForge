package identity

import "time"

// User is the persisted user row.
type User struct {
	ID                 int64
	Username           string
	DisplayName        string
	PasswordHash       string
	Role               string
	Enabled            bool
	MustChangePassword bool
	LastLoginAt        *time.Time
	CreatedAt          time.Time
}

// UserDTO is the API representation of a user.
type UserDTO struct {
	ID                 string `json:"id"`
	Username           string `json:"username"`
	DisplayName        string `json:"display_name"`
	Role               string `json:"role"`
	Enabled            bool   `json:"enabled"`
	MustChangePassword bool   `json:"must_change_password"`
	LastLoginAt        string `json:"last_login_at,omitempty"`
	CreatedAt          string `json:"created_at"`
}

// ToDTO converts a User row to its API form.
func (u User) ToDTO() UserDTO {
	dto := UserDTO{
		ID:                 itoa(u.ID),
		Username:           u.Username,
		DisplayName:        u.DisplayName,
		Role:               u.Role,
		Enabled:            u.Enabled,
		MustChangePassword: u.MustChangePassword,
		CreatedAt:          u.CreatedAt.UTC().Format(time.RFC3339),
	}
	if u.LastLoginAt != nil && !u.LastLoginAt.IsZero() {
		dto.LastLoginAt = u.LastLoginAt.UTC().Format(time.RFC3339)
	}
	return dto
}

// LoginResult is returned by login and refresh.
type LoginResult struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	TokenType    string  `json:"token_type"`
	ExpiresIn    int     `json:"expires_in"`
	User         UserDTO `json:"user"`
}

// MeDTO is returned by GET /me.
type MeDTO struct {
	User          UserDTO  `json:"user"`
	Permissions   []string `json:"permissions"`
	ServerVersion string   `json:"server_version"`
}

// RefreshTokenRow is a stored refresh token.
type RefreshTokenRow struct {
	ID         int64
	UserID     int64
	TokenHash  string
	DeviceID   string
	DeviceName string
	IP         string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
}

// LoginInput is the service input for login.
type LoginInput struct {
	Username   string
	Password   string
	DeviceID   string
	DeviceName string
	IP         string
}

// RefreshInput is the service input for refresh/logout.
type RefreshInput struct {
	RefreshToken string
	DeviceID     string
	DeviceName   string
	IP           string
}

// CreateUserInput is the admin input for creating a user.
type CreateUserInput struct {
	Username           string
	DisplayName        string
	Password           string
	Role               string
	Enabled            bool
	MustChangePassword bool
}

// UpdateUserInput is the admin input for updating a user.
type UpdateUserInput struct {
	DisplayName        string
	Role               string
	Enabled            bool
	MustChangePassword *bool
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
