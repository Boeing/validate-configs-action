package runner

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/Boeing/config-file-validator/v3/pkg/cli"
	"github.com/Boeing/config-file-validator/v3/pkg/configfile"
	"github.com/Boeing/config-file-validator/v3/pkg/filetype"
	"github.com/Boeing/config-file-validator/v3/pkg/finder"
	"github.com/Boeing/config-file-validator/v3/pkg/validator"

	"github.com/Boeing/validate-configs-action/internal/config"
)

// isInputExplicit reports whether an action input should take precedence over
// .cfv.toml. When Config came from config.Load(), INPUT_* presence is tracked
// directly; when constructed as a Go struct literal in tests, non-zero values
// count as explicitly set.
func isInputExplicit(cfg *config.Config, name string, nonZero bool) bool {
	if cfg.HasExplicitTracking() {
		return cfg.IsSet(name)
	}
	return nonZero
}

// applyConfigFileSettings overlays non-format settings from .cfv.toml onto cfg
// whenever the corresponding action input was not explicitly set. Map fields
// (type-map and schema-map) are returned as pre-parsed slices so TOML map keys
// containing colons or commas are not corrupted by string round-tripping.
func applyConfigFileSettings(
	cfg *config.Config,
	fileCfg *configfile.Config,
	configuredTypes []filetype.FileType,
) ([]finder.TypeOverride, []cli.SchemaMapping, error) {
	if fileCfg == nil {
		return nil, nil, nil
	}

	if !isInputExplicit(cfg, "exclude-dirs", cfg.ExcludeDirs != "") && len(fileCfg.ExcludeDirs) > 0 {
		cfg.ExcludeDirs = strings.Join(fileCfg.ExcludeDirs, ",")
	}
	if !isInputExplicit(cfg, "exclude-file-types", cfg.ExcludeFileTypes != "") && len(fileCfg.ExcludeFileTypes) > 0 {
		cfg.ExcludeFileTypes = strings.Join(fileCfg.ExcludeFileTypes, ",")
	}
	if !isInputExplicit(cfg, "file-types", cfg.FileTypes != "") && len(fileCfg.FileTypes) > 0 {
		cfg.FileTypes = strings.Join(fileCfg.FileTypes, ",")
	}
	if !isInputExplicit(cfg, "depth", cfg.Depth != "") && fileCfg.Depth != nil {
		cfg.Depth = strconv.Itoa(*fileCfg.Depth)
	}
	if !isInputExplicit(cfg, "reporter", cfg.Reporter != "" && cfg.Reporter != "standard") && len(fileCfg.Reporter) > 0 {
		normalized := make([]string, 0, len(fileCfg.Reporter))
		for _, r := range fileCfg.Reporter {
			normalized = append(normalized, normalizeReporterEntry(r))
		}
		cfg.Reporter = strings.Join(normalized, ",")
	}
	if !isInputExplicit(cfg, "group-by", cfg.GroupBy != "") && len(fileCfg.GroupBy) > 0 {
		cfg.GroupBy = strings.Join(fileCfg.GroupBy, ",")
	}
	if !isInputExplicit(cfg, "quiet", cfg.Quiet) && fileCfg.Quiet != nil {
		cfg.Quiet = *fileCfg.Quiet
	}
	if !isInputExplicit(cfg, "require-schema", cfg.RequireSchema) && fileCfg.RequireSchema != nil {
		cfg.RequireSchema = *fileCfg.RequireSchema
	}
	if !isInputExplicit(cfg, "no-schema", cfg.NoSchema) && fileCfg.NoSchema != nil {
		cfg.NoSchema = *fileCfg.NoSchema
	}
	if !isInputExplicit(cfg, "schemastore", false) && fileCfg.SchemaStore != nil {
		cfg.SchemaStore = *fileCfg.SchemaStore
	}
	if !isInputExplicit(cfg, "schemastore-path", cfg.SchemaStorePath != "") && fileCfg.SchemaStorePath != nil {
		cfg.SchemaStorePath = *fileCfg.SchemaStorePath
	}
	if !isInputExplicit(cfg, "globbing", cfg.Globbing) && fileCfg.Globbing != nil {
		cfg.Globbing = *fileCfg.Globbing
	}
	if !isInputExplicit(cfg, "gitignore", cfg.Gitignore) && fileCfg.Gitignore != nil {
		cfg.Gitignore = *fileCfg.Gitignore
	}
	if !isInputExplicit(cfg, "ignore-files", cfg.IgnoreFiles != "") && len(fileCfg.IgnoreFiles) > 0 {
		cfg.IgnoreFiles = strings.Join(fileCfg.IgnoreFiles, ",")
	}

	var typeOverrides []finder.TypeOverride
	if !isInputExplicit(cfg, "type-map", cfg.TypeMap != "") && len(fileCfg.TypeMap) > 0 {
		var err error
		typeOverrides, err = buildConfigTypeOverrides(fileCfg.TypeMap, configuredTypes)
		if err != nil {
			return nil, nil, err
		}
	}

	var schemaMappings []cli.SchemaMapping
	if !isInputExplicit(cfg, "schema-map", cfg.SchemaMap != "") && len(fileCfg.SchemaMap) > 0 {
		var err error
		schemaMappings, err = buildConfigSchemaMappings(fileCfg.SchemaMap)
		if err != nil {
			return nil, nil, err
		}
	}

	return typeOverrides, schemaMappings, nil
}

// normalizeReporterEntry translates cfv's "type:-" stdout shorthand to "type"
// so BuildReporters does not create a literal file named "-".
func normalizeReporterEntry(entry string) string {
	parts := strings.SplitN(entry, ":", 2)
	if len(parts) == 2 && parts[1] == "-" {
		return parts[0]
	}
	return entry
}

func buildConfigTypeOverrides(typeMap map[string]string, fileTypes []filetype.FileType) ([]finder.TypeOverride, error) {
	byName := make(map[string]filetype.FileType, len(fileTypes))
	for _, ft := range fileTypes {
		byName[ft.Name] = ft
	}

	patterns := make([]string, 0, len(typeMap))
	for pattern := range typeMap {
		patterns = append(patterns, pattern)
	}
	slices.Sort(patterns)

	overrides := make([]finder.TypeOverride, 0, len(patterns))
	for _, pattern := range patterns {
		typeName := typeMap[pattern]
		if pattern == "" || typeName == "" {
			return nil, fmt.Errorf("invalid type-map entry %q:%q", pattern, typeName)
		}
		ft, ok := byName[strings.ToLower(typeName)]
		if !ok {
			return nil, fmt.Errorf("unknown file type %q in type-map", typeName)
		}
		overrides = append(overrides, finder.TypeOverride{Pattern: pattern, FileType: ft})
	}
	return overrides, nil
}

func buildConfigSchemaMappings(schemaMap map[string]string) ([]cli.SchemaMapping, error) {
	patterns := make([]string, 0, len(schemaMap))
	for pattern := range schemaMap {
		patterns = append(patterns, pattern)
	}
	slices.Sort(patterns)

	mappings := make([]cli.SchemaMapping, 0, len(patterns))
	for _, pattern := range patterns {
		schemaPath := schemaMap[pattern]
		if pattern == "" || schemaPath == "" {
			return nil, fmt.Errorf("invalid schema-map entry %q:%q", pattern, schemaPath)
		}
		if _, err := doublestar.PathMatch(pattern, ""); err != nil {
			return nil, fmt.Errorf("invalid glob pattern in schema-map %q: %w", pattern, err)
		}
		mappings = append(mappings, cli.SchemaMapping{Pattern: pattern, SchemaPath: schemaPath})
	}
	return mappings, nil
}

// applyValidatorOptions clones filetype.FileTypes and applies per-format
// validator rules ([validators.csv], [validators.json], [validators.ini]) from
// .cfv.toml, matching upstream cfv's check pipeline.
func applyValidatorOptions(cfvCfg *configfile.Config) []filetype.FileType {
	types := make([]filetype.FileType, len(filetype.FileTypes))
	copy(types, filetype.FileTypes)
	if cfvCfg == nil {
		return types
	}

	opts := &cfvCfg.Validators
	for i := range types {
		switch types[i].Name {
		case "csv":
			if opts.CSV != nil {
				types[i].Validator = buildCSVValidator(opts.CSV)
			}
		case "json":
			if opts.JSON != nil {
				v := validator.JSONValidator{}
				if opts.JSON.ForbidDuplicateKeys != nil {
					v.ForbidDuplicateKeys = *opts.JSON.ForbidDuplicateKeys
				}
				types[i].Validator = v
			}
		case "ini":
			if opts.INI != nil {
				v := validator.IniValidator{}
				if opts.INI.ForbidDuplicateKeys != nil {
					v.ForbidDuplicateKeys = *opts.INI.ForbidDuplicateKeys
				}
				types[i].Validator = v
			}
		}
	}
	return types
}

func buildCSVValidator(opts *configfile.CSVOptions) validator.CsvValidator {
	v := validator.CsvValidator{}
	if opts.Delimiter != nil {
		v.Delimiter = parseCSVDelimiter(*opts.Delimiter)
	}
	if opts.Comment != nil {
		r := []rune(*opts.Comment)
		if len(r) == 1 {
			v.Comment = r[0]
		}
	}
	if opts.LazyQuotes != nil {
		v.LazyQuotes = *opts.LazyQuotes
	}
	return v
}

func parseCSVDelimiter(s string) rune {
	if s == `\t` || s == "\t" {
		return '\t'
	}
	r := []rune(s)
	if len(r) == 1 {
		return r[0]
	}
	return 0
}
