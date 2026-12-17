package backend

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/topi314/wrapped/internal/db"
	"github.com/topi314/wrapped/internal/log"
	"github.com/topi314/wrapped/internal/otel"
)

type Config struct {
	Log      log.Config    `toml:"log"`
	Otel     otel.Config   `toml:"otel"`
	Backend  BackendConfig `toml:"backend"`
	Database db.Config     `toml:"database"`
	Limits   LimitsConfig  `toml:"limits"`
}

// DefaultConfig has the limits for when the config file doesn't mention them.
func DefaultConfig() Config {
	return Config{
		Backend: BackendConfig{
			Port:    8080,
			DataDir: "data",
		},
		Limits: LimitsConfig{
			ImageSize:       5,
			AudioSize:       20,
			ProjectSize:     100,
			TotalSize:       20_000,
			ProjectsPerHour: 20,
			UploadsPerHour:  300,
			DraftDays:       180,

			MCPProjectsPerHour: 300,
			MCPUploadsPerHour:  3000,
		},
	}
}

func (c Config) String() string {
	return fmt.Sprintf("\n Log: %v\n Otel: %s\n Backend: %s\n Database: %s\n Limits: %s\n",
		c.Log,
		c.Otel,
		c.Backend,
		c.Database,
		c.Limits,
	)
}

type BackendConfig struct {
	Host string `toml:"host"`
	Port int    `toml:"port"`
	// PublicURL is where users reach the website, like https://wrapped.topi.wtf. Link previews need full addresses.
	PublicURL string `toml:"public_url"`
	// DataDir is where uploaded pictures and songs are stored.
	DataDir string `toml:"data_dir"`
	// TrustedProxies may say which address a request comes from.
	TrustedProxies []netip.Prefix `toml:"trusted_proxies"`
	// AdminToken allows taking down projects, empty turns that off.
	AdminToken string `toml:"admin_token"`
	// ContactEmail is where reports of wrappeds go, from the privacy page. Empty hides the report form.
	ContactEmail string `toml:"contact_email"`
}

func (c BackendConfig) String() string {
	return fmt.Sprintf("\n  Host: %s\n  Port: %d\n  PublicURL: %s\n  DataDir: %s\n  TrustedProxies: %v\n  AdminToken: %s\n  ContactEmail: %s",
		c.Host,
		c.Port,
		c.PublicURL,
		c.DataDir,
		c.TrustedProxies,
		strings.Repeat("*", len(c.AdminToken)),
		c.ContactEmail,
	)
}

func (c BackendConfig) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// LimitsConfig limits what people without an account can do. Sizes are in MB.
type LimitsConfig struct {
	ImageSize   int64 `toml:"image_size"`
	AudioSize   int64 `toml:"audio_size"`
	ProjectSize int64 `toml:"project_size"`
	TotalSize   int64 `toml:"total_size"`
	// ProjectsPerHour and UploadsPerHour count per address.
	ProjectsPerHour int `toml:"projects_per_hour"`
	UploadsPerHour  int `toml:"uploads_per_hour"`
	// DraftDays is how long a project that was never published is kept after its last change, 0 keeps it forever.
	DraftDays int `toml:"draft_days"`
	// MCPProjectsPerHour and MCPUploadsPerHour are the same for AIs. Hosted AIs reach the server from a few addresses
	// for all of their users, so they are higher.
	MCPProjectsPerHour int `toml:"mcp_projects_per_hour"`
	MCPUploadsPerHour  int `toml:"mcp_uploads_per_hour"`
}

func (c LimitsConfig) String() string {
	return fmt.Sprintf("\n  ImageSize: %d\n  AudioSize: %d\n  ProjectSize: %d\n  TotalSize: %d\n  ProjectsPerHour: %d\n  UploadsPerHour: %d\n  DraftDays: %d\n  MCPProjectsPerHour: %d\n  MCPUploadsPerHour: %d",
		c.ImageSize,
		c.AudioSize,
		c.ProjectSize,
		c.TotalSize,
		c.ProjectsPerHour,
		c.UploadsPerHour,
		c.DraftDays,
		c.MCPProjectsPerHour,
		c.MCPUploadsPerHour,
	)
}
