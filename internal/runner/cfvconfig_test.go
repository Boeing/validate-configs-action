package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Boeing/validate-configs-action/internal/config"
)

func clearActionInputEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"INPUT_SEARCH_PATHS", "INPUT_EXCLUDE_DIRS", "INPUT_EXCLUDE_FILE_TYPES",
		"INPUT_FILE_TYPES", "INPUT_DEPTH", "INPUT_REPORTER", "INPUT_GROUP_BY",
		"INPUT_QUIET", "INPUT_GLOBBING", "INPUT_REQUIRE_SCHEMA", "INPUT_NO_SCHEMA",
		"INPUT_SCHEMASTORE", "INPUT_SCHEMASTORE_PATH", "INPUT_TYPE_MAP",
		"INPUT_SCHEMA_MAP", "INPUT_GITIGNORE", "INPUT_IGNORE_FILES", "INPUT_ONLY_CHANGED",
		"INPUT_FORMAT_CHECK", "INPUT_NO_CONFIG", "INPUT_CONFIG",
		"GITHUB_OUTPUT", "GITHUB_STEP_SUMMARY",
	} {
		t.Setenv(key, "")
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("MkdirAll(%q): %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%q): %v", path, err)
	}
}

func TestRun_CfvTomlEnforcesValidatorDuplicateKeys(t *testing.T) {
	clearActionInputEnv(t)
	dir := t.TempDir()

	// Duplicate JSON keys pass standard JSON syntax unless [validators.json]
	// forbid-duplicate-keys = true is honored from .cfv.toml.
	jsonPath := filepath.Join(dir, "app.json")
	writeTestFile(t, jsonPath, "{\n  \"role\": \"viewer\",\n  \"role\": \"admin\"\n}\n")

	iniPath := filepath.Join(dir, "app.ini")
	writeTestFile(t, iniPath, "[auth]\nallow = false\nallow = true\n")

	cfgPath := filepath.Join(dir, ".cfv.toml")
	writeTestFile(t, cfgPath, `schemastore = false
quiet = true

[validators.json]
forbid-duplicate-keys = true

[validators.ini]
forbid-duplicate-keys = true
`)

	t.Setenv("INPUT_SEARCH_PATHS", jsonPath)
	t.Setenv("INPUT_CONFIG", cfgPath)
	t.Setenv("INPUT_FORMAT_CHECK", "off")
	cfg := config.Load()
	if got := Run(&cfg); got != 1 {
		t.Fatalf("expected exit 1 for duplicate JSON keys with forbid-duplicate-keys=true, got %d", got)
	}

	t.Setenv("INPUT_SEARCH_PATHS", iniPath)
	cfgINI := config.Load()
	if got := Run(&cfgINI); got != 1 {
		t.Fatalf("expected exit 1 for duplicate INI keys with forbid-duplicate-keys=true, got %d", got)
	}
}

func TestRun_CfvTomlEnforcesCSVOptionsAndTypeMap(t *testing.T) {
	clearActionInputEnv(t)
	dir := t.TempDir()

	// Tab-delimited CSV with # comment lines and a custom extension mapped via type-map.
	tsvPath := filepath.Join(dir, "inventory.custom")
	writeTestFile(t, tsvPath, "# comment header\ncol1\tcol2\nval1\tval2\n")

	dupCustomJSON := filepath.Join(dir, "policy.cfg")
	writeTestFile(t, dupCustomJSON, "{\"k\": 1, \"k\": 2}\n")

	cfgPath := filepath.Join(dir, ".cfv.toml")
	writeTestFile(t, cfgPath, `schemastore = false
quiet = true

[type-map]
"**/inventory.custom" = "csv"
"**/policy.cfg" = "json"

[validators.csv]
delimiter = "\t"
comment = "#"

[validators.json]
forbid-duplicate-keys = true
`)

	t.Setenv("INPUT_SEARCH_PATHS", tsvPath)
	t.Setenv("INPUT_CONFIG", cfgPath)
	t.Setenv("INPUT_FORMAT_CHECK", "off")
	cfg := config.Load()
	if got := Run(&cfg); got != 0 {
		t.Fatalf("expected exit 0 for valid tab-delimited CSV mapped via .cfv.toml, got %d", got)
	}

	// Mapped JSON file via type-map must also inherit [validators.json] rules.
	t.Setenv("INPUT_SEARCH_PATHS", dupCustomJSON)
	cfgDup := config.Load()
	if got := Run(&cfgDup); got != 1 {
		t.Fatalf("expected exit 1 for duplicate-key file mapped to json via .cfv.toml type-map, got %d", got)
	}
}

func TestRun_CfvTomlRequireSchemaAndActionInputPrecedence(t *testing.T) {
	clearActionInputEnv(t)
	dir := t.TempDir()

	jsonPath := filepath.Join(dir, "plain.json")
	writeTestFile(t, jsonPath, "{\n  \"ok\": true\n}\n")

	cfgPath := filepath.Join(dir, ".cfv.toml")
	writeTestFile(t, cfgPath, `require-schema = true
schemastore = false
quiet = true
`)

	t.Setenv("INPUT_SEARCH_PATHS", jsonPath)
	t.Setenv("INPUT_CONFIG", cfgPath)
	t.Setenv("INPUT_FORMAT_CHECK", "off")

	// Unset INPUT_REQUIRE_SCHEMA -> .cfv.toml require-schema=true fails schemaless JSON.
	cfg := config.Load()
	if got := Run(&cfg); got != 1 {
		t.Fatalf("expected exit 1 when .cfv.toml sets require-schema=true, got %d", got)
	}

	// Explicit INPUT_REQUIRE_SCHEMA="false" overrides .cfv.toml require-schema=true.
	t.Setenv("INPUT_REQUIRE_SCHEMA", "false")
	cfgOverride := config.Load()
	if got := Run(&cfgOverride); got != 0 {
		t.Fatalf("expected exit 0 when explicit action input overrides .cfv.toml require-schema, got %d", got)
	}
}

func TestRun_CfvTomlExcludeDirsSchemaMapAndReporter(t *testing.T) {
	clearActionInputEnv(t)
	dir := t.TempDir()

	// Invalid file inside an excluded directory should be skipped via .cfv.toml exclude-dirs.
	writeTestFile(t, filepath.Join(dir, "ignored", "broken.json"), "{broken")

	// File validated against schema-map defined in .cfv.toml.
	schemaPath := filepath.Join(dir, "schemas", "service.schema.json")
	writeTestFile(t, schemaPath, `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "type": "object",
  "required": ["port"],
  "properties": {
    "port": { "type": "integer" }
  }
}
`)
	badServicePath := filepath.Join(dir, "service.json")
	writeTestFile(t, badServicePath, "{\n  \"port\": \"not-an-int\"\n}\n")

	reportOut := filepath.Join(dir, "out.json")
	cfgPath := filepath.Join(dir, ".cfv.toml")
	writeTestFile(t, cfgPath, "exclude-dirs = [\"ignored\", \"schemas\"]\n"+
		"schemastore = false\n"+
		"quiet = true\n"+
		"reporter = [\"json:"+filepath.ToSlash(reportOut)+"\"]\n\n"+
		"[schema-map]\n"+
		"\"**/service.json\" = \""+filepath.ToSlash(schemaPath)+"\"\n")

	t.Setenv("INPUT_SEARCH_PATHS", dir)
	t.Setenv("INPUT_CONFIG", cfgPath)
	t.Setenv("INPUT_FORMAT_CHECK", "off")

	cfg := config.Load()
	if got := Run(&cfg); got != 1 {
		t.Fatalf("expected exit 1 from .cfv.toml schema-map mismatch, got %d", got)
	}

	reportBytes, err := os.ReadFile(reportOut) //nolint:gosec // reading temp test report
	if err != nil {
		t.Fatalf("expected JSON report written by .cfv.toml reporter, got error: %v", err)
	}
	if strings.Contains(string(reportBytes), "broken.json") {
		t.Errorf("expected exclude-dirs from .cfv.toml to skip ignored/broken.json, report=%s", string(reportBytes))
	}
	if !strings.Contains(string(reportBytes), "service.json") {
		t.Errorf("expected service.json in report output, report=%s", string(reportBytes))
	}
}

func TestRun_RelativeConfigPathExcludedFromStrictFormatCheck(t *testing.T) {
	clearActionInputEnv(t)
	dir := t.TempDir()

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir(%q): %v", dir, err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(origWD)
	})

	// Intentionally unformatted .cfv.toml (extra blank lines / key alignment) referenced
	// via a relative path. cfv skips format-checking its own config file only when
	// WithConfigFile receives an absolute path matching filepath.Abs(path).
	writeTestFile(t, filepath.Join(dir, "sub", ".cfv.toml"), "schemastore   =   false\n\n\nquiet = true\n")
	writeTestFile(t, filepath.Join(dir, "sub", "valid.json"), "{\n  \"a\": 1\n}\n")

	t.Setenv("INPUT_SEARCH_PATHS", "sub")
	t.Setenv("INPUT_CONFIG", filepath.Join("sub", ".cfv.toml"))
	t.Setenv("INPUT_FORMAT_CHECK", "strict")

	cfg := config.Load()
	if got := Run(&cfg); got != 0 {
		t.Fatalf("expected exit 0 (relative config path excluded from strict format check), got %d", got)
	}
}

func TestRun_ConflictsWithNoConfigAndNoSchema(t *testing.T) {
	clearActionInputEnv(t)
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, ".cfv.toml")
	writeTestFile(t, cfgPath, "schemastore = true\n")

	t.Run("config and no-config mutually exclusive", func(t *testing.T) {
		clearActionInputEnv(t)
		t.Setenv("INPUT_NO_CONFIG", "true")
		t.Setenv("INPUT_CONFIG", cfgPath)
		t.Setenv("INPUT_FORMAT_CHECK", "off")
		cfg := config.Load()
		if got := Run(&cfg); got != 2 {
			t.Fatalf("expected exit 2 when both config and no-config are set, got %d", got)
		}
	})

	t.Run("no-schema conflicts with explicit schemastore=true in .cfv.toml", func(t *testing.T) {
		clearActionInputEnv(t)
		t.Setenv("INPUT_NO_SCHEMA", "true")
		t.Setenv("INPUT_CONFIG", cfgPath)
		t.Setenv("INPUT_FORMAT_CHECK", "off")
		cfg := config.Load()
		if got := Run(&cfg); got != 2 {
			t.Fatalf("expected exit 2 when no-schema=true conflicts with .cfv.toml schemastore=true, got %d", got)
		}
	})

	t.Run("no-schema alone succeeds with default schemastore", func(t *testing.T) {
		clearActionInputEnv(t)
		goodJSON := filepath.Join(dir, "ok.json")
		writeTestFile(t, goodJSON, "{\"a\": 1}\n")
		t.Setenv("INPUT_NO_SCHEMA", "true")
		t.Setenv("INPUT_NO_CONFIG", "true")
		t.Setenv("INPUT_SEARCH_PATHS", goodJSON)
		t.Setenv("INPUT_FORMAT_CHECK", "off")
		cfg := config.Load()
		if got := Run(&cfg); got != 0 {
			t.Fatalf("expected exit 0 for standalone no-schema=true, got %d", got)
		}
	})
}
