package config

import "os"

// Config holds all action inputs.
type Config struct {
	SearchPaths      string
	ExcludeDirs      string
	ExcludeFileTypes string
	FileTypes        string
	Depth            string
	Reporter         string
	GroupBy          string
	Quiet            bool
	Globbing         bool
	RequireSchema    bool
	NoSchema         bool
	SchemaStore      bool
	SchemaStorePath  string
	TypeMap          string
	SchemaMap        string
	Gitignore        bool
	IgnoreFiles      string
	OnlyChanged      bool
	FormatCheck      string
	NoConfig         bool
	ConfigPath       string

	explicit map[string]bool
}

// inputEnvVars maps action input names to their INPUT_* environment variables.
var inputEnvVars = map[string]string{
	"search-paths":       "INPUT_SEARCH_PATHS",
	"exclude-dirs":       "INPUT_EXCLUDE_DIRS",
	"exclude-file-types": "INPUT_EXCLUDE_FILE_TYPES",
	"file-types":         "INPUT_FILE_TYPES",
	"depth":              "INPUT_DEPTH",
	"reporter":           "INPUT_REPORTER",
	"group-by":           "INPUT_GROUP_BY",
	"quiet":              "INPUT_QUIET",
	"globbing":           "INPUT_GLOBBING",
	"require-schema":     "INPUT_REQUIRE_SCHEMA",
	"no-schema":          "INPUT_NO_SCHEMA",
	"schemastore":        "INPUT_SCHEMASTORE",
	"schemastore-path":   "INPUT_SCHEMASTORE_PATH",
	"type-map":           "INPUT_TYPE_MAP",
	"schema-map":         "INPUT_SCHEMA_MAP",
	"gitignore":          "INPUT_GITIGNORE",
	"ignore-files":       "INPUT_IGNORE_FILES",
	"only-changed":       "INPUT_ONLY_CHANGED",
	"format-check":       "INPUT_FORMAT_CHECK",
	"no-config":          "INPUT_NO_CONFIG",
	"config":             "INPUT_CONFIG",
}

// Load reads configuration from environment variables.
// GitHub Actions sets INPUT_<NAME> env vars from the action's inputs block.
func Load() Config {
	explicit := make(map[string]bool, len(inputEnvVars))
	for name, envKey := range inputEnvVars {
		if os.Getenv(envKey) != "" {
			explicit[name] = true
		}
	}

	return Config{
		SearchPaths:      envDefault("INPUT_SEARCH_PATHS", "."),
		ExcludeDirs:      os.Getenv("INPUT_EXCLUDE_DIRS"),
		ExcludeFileTypes: os.Getenv("INPUT_EXCLUDE_FILE_TYPES"),
		FileTypes:        os.Getenv("INPUT_FILE_TYPES"),
		Depth:            os.Getenv("INPUT_DEPTH"),
		Reporter:         envDefault("INPUT_REPORTER", "standard"),
		GroupBy:          os.Getenv("INPUT_GROUP_BY"),
		Quiet:            envDefault("INPUT_QUIET", "false") == "true",
		Globbing:         envDefault("INPUT_GLOBBING", "false") == "true",
		RequireSchema:    envDefault("INPUT_REQUIRE_SCHEMA", "false") == "true",
		NoSchema:         envDefault("INPUT_NO_SCHEMA", "false") == "true",
		SchemaStore:      envDefault("INPUT_SCHEMASTORE", "true") == "true",
		SchemaStorePath:  os.Getenv("INPUT_SCHEMASTORE_PATH"),
		TypeMap:          os.Getenv("INPUT_TYPE_MAP"),
		SchemaMap:        os.Getenv("INPUT_SCHEMA_MAP"),
		Gitignore:        envDefault("INPUT_GITIGNORE", "false") == "true",
		IgnoreFiles:      os.Getenv("INPUT_IGNORE_FILES"),
		OnlyChanged:      envDefault("INPUT_ONLY_CHANGED", "false") == "true",
		FormatCheck:      envDefault("INPUT_FORMAT_CHECK", "warn"),
		NoConfig:         envDefault("INPUT_NO_CONFIG", "false") == "true",
		ConfigPath:       os.Getenv("INPUT_CONFIG"),
		explicit:         explicit,
	}
}

// IsSet reports whether the named action input was explicitly provided via a
// non-empty INPUT_* environment variable during Load.
func (c *Config) IsSet(name string) bool {
	if c == nil || c.explicit == nil {
		return false
	}
	return c.explicit[name]
}

// HasExplicitTracking reports whether Config was initialized via Load.
func (c *Config) HasExplicitTracking() bool {
	return c != nil && c.explicit != nil
}

// envDefault returns the value of the environment variable named by key,
// or fallback if the variable is empty or unset.
func envDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
