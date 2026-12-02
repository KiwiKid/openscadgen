package models

import (
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/a-h/templ"
)

type ExportCameraCoordinates struct {
	CameraName         string                 `toml:"name"`
	ImageType          string                 `toml:"type"`
	ExportNameFormat   string                 `toml:"export_name_format"`
	CameraCoordinates  string                 `toml:"coord"`
	ImageSize          string                 `toml:"image_size"`
	ParamFilter        map[string]interface{} `toml:"param_filter"`
	RunOutputImagePath string
	// Tests are evaluated against this camera's rendered image for the owning instance.
	Tests []GeometryTest `toml:"tests"`
}

type ExportTextSizing struct {
	Font      string `toml:"font"`
	ParamName string `toml:"param_name"`
}

type ParamSet struct {
	Name   string                 `toml:"name"`
	Params map[string]interface{} `toml:"params"`
}

type DesignConfig struct {
	Name                       string                    `toml:"name" validate:"required,min=1"`
	Description                string                    `toml:"description"`
	Favicon                    string                    `toml:"favicon"` // image path, relative to config.toml
	InputPath                  string                    `toml:"input_path"`
	InputPaths                 []InputPath               `toml:"input_paths"`
	OutputPath                 string                    `toml:"output_path"`
	Version                    string                    `toml:"version"`
	NoPartIDLetter             bool                      `toml:"no_part_id_letter"`
	RunType                    string                    `toml:"run_type"` // 'clearAndCreate', 'appendOrOverwrite'
	ExportNameFormat           string                    `toml:"export_name_format" validate:"omitempty,min=1"`
	GlobalParams               map[string]interface{}    `toml:"global_params"`
	ParamSets                  []ParamSet                `toml:"param_sets"`
	CustomOpenSCADOutputFormat string                    `toml:"custom_openscad_output_format"`
	CustomOpenSCADArgs         string                    `toml:"custom_openscad_args"`
	ExportImageQuality         string                    `toml:"export_image_quality"`
	ExportImages               []ExportCameraCoordinates `toml:"images"` // 'all', 'front' 'back', 'front,back' etc
	ConfiguredImageConfig      []ConfiguredImageConfig   `toml:"image"`
	ExportTextSizing           []ExportTextSizing        `toml:"export_text_sizing"`
	// Instances             []InstanceConfig        `toml:"instances"`
	ConfiguredInstanceConfig []ConfiguredInstanceConfig `toml:"instances"`
	DontUseManifold          bool                       `toml:"dont_use_manifold"`
	Tests                    []GeometryTest             `toml:"tests"`
	// ExportNameSlashReplacement replaces "/" and "\" inside substituted values
	// so a value such as "1/4" stays one filename instead of creating folders.
	// Empty means the default "-". Set it to "/" to keep the old behaviour.
	// ASCII only: OpenSCAD 2021 rewrites Unicode slash lookalikes in export paths.
	ExportNameSlashReplacement string `toml:"export_name_slash_replacement" validate:"omitempty,max=8,ascii"`
	// SingleFileReport is experimental. When set, the generated report.html
	// embeds every preview image as a data URI so the one file can be shared or
	// archived on its own. Styles and scripts still come from CDNs, so an
	// internet connection is needed for the full look.
	SingleFileReport bool `toml:"single_file_report"`
}

type GeometryTest struct {
	Type               string                 `toml:"type"`
	Side               string                 `toml:"side"`
	Level              string                 `toml:"level"`
	Tolerance          float64                `toml:"tolerance"`
	MinContactArea     float64                `toml:"min_contact_area"`
	Camera             string                 `toml:"camera"`
	ImageSize          string                 `toml:"image_size"`
	MinHolePixels      int                    `toml:"min_hole_pixels"`
	InstanceTarget     string                 `toml:"instance_target"`
	Params             map[string]interface{} `toml:"params"`
	DifferentParams    map[string]interface{} `toml:"different_params"`
	MinDifferentPixels int                    `toml:"min_different_pixels"`
	Color              string                 `toml:"color"`
	MinColorPixels     int                    `toml:"min_color_pixels"`
	// BoundingBox is [left, top, size] in exported-image pixels. It is used by
	// color-in-bounding-box tests.
	BoundingBox []int `toml:"bounding_box"`
}

func (d *DesignConfig) ClearVersion(version string) string {
	// Replace forward slashes with underscores
	version = strings.ReplaceAll(version, "/", "_")
	return version
}

type ConfiguredInstanceConfig struct {
	Name                string                    `toml:"name"`
	Description         string                    `toml:"description,omitempty"`
	ExportNameFormat    string                    `toml:"export_name_format"`
	Params              map[string]interface{}    `toml:"params"`
	ParamSets           string                    `toml:"param_sets"`      // comma separated list of param sets to use
	ParamsNumberated    map[string]interface{}    `toml:"params_numbered"` // comma separated list of keys to number
	IgnoreCommaInParams []string                  `toml:"ignore_comma_in_params"`
	DirectArrayParams   []string                  `toml:"direct_array_params"` // parameters that should be treated as direct arrays
	ExportImages        []ExportCameraCoordinates `toml:"images"`
	SkipImages          bool                      `toml:"skip_images"`
}

// ConfiguredImageConfig describes one targeted preview render. Unlike
// [[openscadgen.images]], it is rendered once with this entry's params.
// If those params do not select a configured instance, openscadgen creates an
// image-only instance so the render is still visible in the report.
type ConfiguredImageConfig struct {
	Name              string                 `toml:"name" validate:"required,min=1"`
	InstanceName      string                 `toml:"instance_name"`
	InputPath         string                 `toml:"input_path"`
	Params            map[string]interface{} `toml:"params"`
	ParamSets         string                 `toml:"param_sets"`
	ExportNameFormat  string                 `toml:"export_name_format"`
	CameraCoordinates string                 `toml:"coord"`
	ImageSize         string                 `toml:"image_size"`
}

// Define a struct to hold the command-line flags
type CmdFlags struct {
	Quiet                        bool   `json:"quiet"`
	Debug                        bool   `json:"debug"`
	NoProcessing                 bool   `json:"no_processing"`
	Version                      bool   `json:"version"`
	RegexPattern                 string `json:"regex_pattern"`
	MaxInstances                 int    `json:"max_instances"`
	StopOnError                  bool   `json:"stop_on_error"`
	IncludeExportLog             bool   `json:"include_export_log"`
	OverwriteExisting            bool   `json:"overwrite_existing"`
	ShowMan                      bool   `json:"show_man"`
	ShowConfigOptions            bool   `json:"show_config_options"`
	Server                       bool   `json:"server"`
	ServerModeConfigFile         string ``
	ServerFolder                 string `json:"server_folder"`
	ServerAddress                string `json:"server_address"`
	ServerPort                   int    `json:"server_port"`
	ProcessFolder                string `json:"process_folder"`
	InitProjectName              string `json:"init_project_name"`
	InitProjectNameExtended      string `json:"init_project_name_extended"`
	InitProjectNameExplainer     string `json:"init_project_name_explainer"`
	InitProjectTemplate          string `json:"init_project_template"`
	InitProjectParentDir         string `json:"init_project_parent_dir"`
	NoInput                      bool   `json:"no_input"`
	ConfigOptionsTopic           string `json:"config_options_topic"`
	ConfigFile                   string `json:"config_file"`
	SkipRender                   bool   `json:"skip_render"`
	SkipReadme                   bool   `json:"skip_readme"`
	CustomOpenSCADCommand        string `json:"custom_openscad_command"`
	CustomOpenSCADOutputFormat   string `json:"custom_openscad_output_format"`
	Concurrent                   bool   `json:"concurrent"`
	MaxConcurrentRequests        int    `json:"max_concurrent_requests"`
	OnlyImages                   bool   `json:"only_images"`
	OnlyExport                   bool   `json:"only_export"`
	IncludePartIDLetter          bool   `json:"include_part_id_letter"`
	SetBuildInfoInFileAttributes bool   `json:"set_build_info_in_file_attributes"`
	OverrideFN                   int    `json:"override_fn"`
	HighQuality                  bool   `json:"high_quality"`
	LowQuality                   bool   `json:"low_quality"`
	EnableFileWatcher            bool   `json:"enable_file_watcher"`
	ShowAI                       bool   `json:"show_ai"`
	MCPStdio                     bool   `json:"mcp_stdio"`
	MCPDetail                    string `json:"mcp_detail"`
	MCPReadOnly                  bool   `json:"mcp_read_only"`
	MCPAllowPush                 bool   `json:"mcp_allow_push"`
	MCPRoots                     string `json:"mcp_roots"`
	DeleteExportSTLsDir          string `json:"delete_export_stls_dir"`
	DangerouslySkipPermissions   bool   `json:"dangerously_skip_permissions"`
	BuildPages                   bool   `json:"build_pages"`
	PagesOutputDir               string `json:"pages_output_dir"`
	BuildSite                    bool   `json:"build_site"`
	BuildSiteIgnoreSections      string `json:"build_site_ignore_sections"`
	BrowserReport                bool   `json:"browser_report"`
	SingleFileReport             bool   `json:"single_file_report"`
}

type OutputPaths struct {
	OutputPath            string
	ExportFolderPath      string
	LowQualityWarningPath string
	ReadmePath            string
	LogOutputPath         string
	ReportPath            string
}

// Config holds the overall configuration structure
// DesignLink records a source credit or a published design location.
type DesignLink struct {
	URL      string `toml:"url" validate:"required,http_url"`
	Label    string `toml:"label"`
	Author   string `toml:"author"`
	Subtitle string `toml:"subtitle"`
}

type Config struct {
	Attribution                  *DesignLink  `toml:"attribution" validate:"omitempty"`
	Publication                  []DesignLink `toml:"publication" validate:"dive"`
	Design                       DesignConfig `toml:"openscadgen"`
	TotalQueuedInstances         int
	RawConfigFile                string
	ConfigFile                   string //`flag:"c,config"`
	Quiet                        bool   //`flag:"q"`
	Debug                        bool   //`flag:"d"`
	NoProcessing                 bool   //`flag:"np"`
	Quality                      string //`flag:"quality"`
	Version                      bool   ///`flag:"v"`
	RegexPattern                 string //`flag:"f"`
	MaxInstances                 int    //`flag:"n"`
	StopOnError                  bool   //`flag:"soe"`
	IncludeExportLog             bool   // `flag:"el"`
	Overwrite                    bool   //`flag:"r"`
	SkipRender                   bool   //`flag:"sr"`
	OverwriteExisting            bool   //`flag:"ow"`
	SkipReadme                   bool   //`flag:"skip-readme"`
	CustomOpenSCADCommand        string //`flag:"cmd"`
	DangerouslySkipPermissions   bool
	Concurrent                   bool   //`flag:"p"`
	MaxConcurrentRequests        int    //`flag:"pn"`
	IncludePartIDLetter          bool   //`flag:"pid"`
	OverrideFN                   int    //`flag:"fn"`
	OnlyImages                   bool   //`flag:"oi"`
	OnlyExport                   bool   //`flag:"oe"`
	SetBuildInfoInFileAttributes bool   //`flag:"fi"`
	Server                       bool   //`flag:"s"`
	ServerFolder                 string //`flag:"sf"`
	ServerModeConfigFile         string
	EnableFileWatcher            bool //`flag:"efw"`
	ShowAI                       bool
	OpenSCADVersion              string
	OpenScadGenVersion           string
	InitProjectName              string
	InitProjectNameExtended      string
	InitProjectNameExplainer     string
	InitProjectTemplate          string
	NoInput                      bool
	ConfigOptionsTopic           string
	BrowserReport                bool
	SingleFileReport             bool
}

type InputPath struct {
	Path                string                 `toml:"path" validate:"required"`
	RawOpenSCADFile     string                 `toml:"raw_openscad_file"`
	RawOpenSCADFileName string                 `toml:"raw_openscad_file_name"`
	ExportNameFormat    string                 `toml:"export_name_format"`
	ParamSets           string                 `toml:"param_sets"`
	Params              map[string]interface{} `toml:"params"`
	SkipImages          bool                   `toml:"skip_images"`
	/*
		IgnoreParamsWhenProcessing are params that will be ignored when processing this input path
	*/
	IgnoreParamsWhenProcessing string `toml:"ignore_param_when_processing"`
}

// InstanceConfig represents a single instance configuration
type InstanceConfig struct {
	ID                          string
	Name                        string
	AutoName                    string
	Description                 string
	ExportNameFormat            string
	InputPath                   InputPath
	Params                      map[string]interface{}
	PartIDLetter                string
	isDynamic                   bool
	UniqueID                    string
	ConfigError                 string
	OutputPathV2                string
	RunOutputPathV3             string // Path used for OpenSCAD -o command, relative to config.toml location
	RunOutputPathRelative       string
	IgnoredParams               []string
	ImageResults                []GenerateImageResult
	ExportImages                []ExportCameraCoordinates
	RunOutputImagePath          string
	InputConfigFilePath         string
	InputConfigFilePathRelative string
	SkipImages                  bool
	ImageOnly                   bool
	SkippedReason               string
	SkippedImageReason          string
	IsComplete                  bool
	IsSuccessful                bool
	CompletedAt                 time.Time
	STLResults                  []GenerateSTLResult
}

type InstanceConfigSlice []InstanceConfig

func SortInstanceConfigsByAutoName(instances InstanceConfigSlice) {
	sort.Slice(instances, func(i, j int) bool {
		return instances[i].AutoName < instances[j].AutoName
	})
}

type GenerateSTLResult struct {
	InstanceConfig      InstanceConfig
	OutputPath          string
	Command             string
	CommandOutput       string
	Error               string
	AppliedParams       map[string]interface{}
	TimeTaken           time.Duration
	OutputLog           string
	Skipped             bool
	LowQuality          bool
	SkippedReason       string
	GenerateImageResult []GenerateImageResult
	Tests               []GeometryTestResult
}

type GeometryTestResult struct {
	Type                string
	Passed              bool
	Message             string
	DiagnosticImagePath string
}

type GenerateImageResult struct {
	InstanceConfig InstanceConfig
	OutputPath     string
	Command        string
	CommandOutput  string
	Error          string
	AppliedParams  map[string]interface{}
	TimeTaken      time.Duration
	Skipped        bool
	CameraName     string
	Tests          []GeometryTestResult
	CameraCoords   string
}

type InstancePaths struct {
	InputPath         string
	OutputFolderPath  string
	OutputPath        string
	FullOutputPath    string
	PartIDOutputPath  string
	InputPathRelative string
}

func (instance *InstanceConfig) GetInstancePaths(config *Config) *InstancePaths {
	configDir := filepath.Dir(config.ConfigFile)
	absPath := filepath.Join(configDir, instance.InputPath.Path)

	if config.Debug {
		log.Printf("[DEBUG] GetInstancePaths: configDir=%s, inputPath=%s, absPath=%s", configDir, instance.InputPath.Path, absPath)
	}

	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		if config.Debug {
			log.Printf("[DEBUG] GetInstancePaths: file not found at config-relative path, trying absolute: %s", instance.InputPath.Path)
		}
		absPath, err = filepath.Abs(instance.InputPath.Path)
		if err != nil {
			log.Panicf("Could not resolve absolute path: %s", err)
		}
	}

	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		log.Panicf("Input path does not exist: %s", instance.InputPath.Path)
	}

	versionPathSafe := config.Design.ClearVersion(config.Design.Version)
	outputFolderPath := path.Join(config.Design.OutputPath, versionPathSafe)
	relativeOutputPath := strings.TrimPrefix(instance.OutputPathV2, outputFolderPath)
	relativeOutputPath = strings.TrimPrefix(relativeOutputPath, string(filepath.Separator))

	relInputPath, err := filepath.Rel(configDir, absPath)
	if err != nil {
		relInputPath = absPath
	}

	if config.Debug {
		log.Printf("[DEBUG] GetInstancePaths: relInputPath=%s, outputFolderPath=%s, relativeOutputPath=%s", relInputPath, outputFolderPath, relativeOutputPath)
	}

	return &InstancePaths{
		InputPath:         absPath,
		InputPathRelative: relInputPath,
		OutputFolderPath:  outputFolderPath,
		OutputPath:        relativeOutputPath,
		FullOutputPath:    instance.OutputPathV2,
		PartIDOutputPath:  path.Join(config.Design.OutputPath, versionPathSafe, "with_embedded_part_letter"),
	}
}

type ConfigFile struct {
	Path             string
	NiceName         string
	PrimaryImagePath string
	DateModified     time.Time
}

type CleanResult struct {
	Path               string
	IsDeleted          bool
	IsOldVersionFolder bool
}

type ProcessResult struct {
	ConfigFile     string
	Instances      []InstanceConfig
	STLResults     []GenerateSTLResult
	ImageResults   []GenerateImageResult
	TotalTimeTaken time.Duration
	ExportLocation string
}

/*
func GetInstanceConfigSaveLocation(config *Config, inputPath string, instanceName string, exportNameFormat string, params map[string]interface{}, partIdLetter string) string {
	fileName := GetFileName(inputPath)
	if fileName == "" {
		log.Panicf("inputPath: '%s' is invalid, could not get fileName", inputPath)
	}
	if partIdLetter == "" {
		log.Panicf("partIdLetter: '%s' is invalid, could not get partIdLetter", partIdLetter)
	}

	// Determine which export name format to use
	formatToUse := exportNameFormat
	if formatToUse == "" {
		log.Panicf("exportNameFormat: '%s' is invalid, could not get formatToUse", exportNameFormat)
	}

	// Apply all replacements
	formatToUse = makeFileNameReplacements(config.Design.GlobalParams, params, formatToUse, config.Design.Version, fileName, config.Quality, instanceName, partIdLetter)

	// Determine output format
	outputFormat := "stl"
	if config.Design.CustomOpenSCADOutputFormat != "" {
		outputFormat = config.Design.CustomOpenSCADOutputFormat
	}

	// Get config directory and build final path
	configDir := filepath.Dir(config.ConfigFile)
	outputPath := config.Design.OutputPath

	// Ensure the formatToUse doesn't already have an extension
	/* strings.Contains(formatToUse, ".") {
		formatToUse = formatToUse[:strings.LastIndex(formatToUse, ".")]
	}*/

// If output path is absolute, use it directly
/*	if filepath.IsAbs(outputPath) {
		return filepath.Join(outputPath, config.Design.Version, formatToUse+"."+outputFormat)
	}
	versionPathSafe := strings.ReplaceAll(config.Design.Version, ".", "_")
	// Otherwise, join with config directory
	return filepath.Join(configDir, outputPath, versionPathSafe, formatToUse+"."+outputFormat)
}*/

func GetFileName(path string) string {
	fileName := strings.Split(path, "/")[len(strings.Split(path, "/"))-1]
	if strings.Contains(fileName, ".") {
		fileName = fileName[:strings.LastIndex(fileName, ".")]
	}
	return fileName
}

func MakeFileNameReplacements(globalParams map[string]interface{}, instanceParams map[string]interface{}, ignoredParams []string, formatToUse string, version string, fileName string, quality string, instanceName string, partIdLetter string, slashReplacement string) string {
	// Substitute parameter values through a filename-safe form. Slashes are
	// replaced here, before the value reaches the path, so "1/4" becomes one
	// filename instead of a folder plus file. Literal slashes in the template
	// still act as subdirectories.
	valueReplacement := exportNameSlashReplacementOrDefault(slashReplacement)

	// First replace instance parameters and global parameters from instance params
	for key, value := range instanceParams {
		safeValue := sanitizeExportNameValue(fmt.Sprintf("%v", value), valueReplacement)
		formatToUse = strings.ReplaceAll(formatToUse, "{"+key+"}", safeValue)
		formatToUse = strings.ReplaceAll(formatToUse, "${"+key+"}", safeValue)
	}

	// Then replace any remaining global parameters that weren't in instance params
	for key, value := range globalParams {
		if _, exists := instanceParams[key]; !exists {
			safeValue := sanitizeExportNameValue(fmt.Sprintf("%v", value), valueReplacement)
			formatToUse = strings.ReplaceAll(formatToUse, "{"+key+"}", safeValue)
			formatToUse = strings.ReplaceAll(formatToUse, "${"+key+"}", safeValue)
		} else {
			formatToUse = strings.ReplaceAll(formatToUse, "{"+key+"}", "")
			formatToUse = strings.ReplaceAll(formatToUse, "${"+key+"}", "")
		}
	}

	// Replace special placeholders
	formatToUse = strings.ReplaceAll(formatToUse, "{designFileName}", fileName)
	formatToUse = strings.ReplaceAll(formatToUse, "${designFileName}", fileName)
	formatToUse = strings.ReplaceAll(formatToUse, "{part_id_letter}", partIdLetter)
	formatToUse = strings.ReplaceAll(formatToUse, "${part_id_letter}", partIdLetter)

	if quality != "" {
		safeQuality := sanitizeExportNameValue(quality, valueReplacement)
		formatToUse = strings.ReplaceAll(formatToUse, "{quality}", safeQuality)
		formatToUse = strings.ReplaceAll(formatToUse, "${quality}", safeQuality)
	}

	if instanceName != "" {
		safeInstanceName := sanitizeExportNameValue(instanceName, valueReplacement)
		formatToUse = strings.ReplaceAll(formatToUse, "{name}", safeInstanceName)
		formatToUse = strings.ReplaceAll(formatToUse, "${name}", safeInstanceName)
		formatToUse = strings.ReplaceAll(formatToUse, "{instanceName}", safeInstanceName)
		formatToUse = strings.ReplaceAll(formatToUse, "${instanceName}", safeInstanceName)
	}

	for _, ignoredParam := range ignoredParams {
		formatToUse = strings.ReplaceAll(formatToUse, "{"+ignoredParam+"}", "")
		formatToUse = strings.ReplaceAll(formatToUse, "${"+ignoredParam+"}", "")
	}

	// Remove any remaining unreplaced placeholders to prevent them from appearing in filenames
	// This handles cases where parameters are not set for certain instances
	formatToUse = removeUnreplacedPlaceholders(formatToUse)

	nonPathValidChars := []string{":", "*", "?", "\"", "<", ">", "|", " "}
	for _, char := range nonPathValidChars {
		formatToUse = strings.ReplaceAll(formatToUse, char, "")
	}

	return formatToUse
}

// DefaultExportNameSlashReplacement is used when the config does not set
// export_name_slash_replacement. A hyphen keeps fraction-like values such as
// "1/4" readable and safe on every filesystem.
const DefaultExportNameSlashReplacement = "-"

func exportNameSlashReplacementOrDefault(replacement string) string {
	if replacement == "" {
		return DefaultExportNameSlashReplacement
	}
	return replacement
}

// sanitizeExportNameValue makes one substituted value safe to embed in an
// export path. Both slash kinds are replaced because "/" separates folders on
// every platform and "\" does so on Windows.
func sanitizeExportNameValue(value string, slashReplacement string) string {
	value = strings.ReplaceAll(value, "/", slashReplacement)
	value = strings.ReplaceAll(value, "\\", slashReplacement)
	return value
}

// removeUnreplacedPlaceholders removes any remaining {param} or ${param} placeholders
// that weren't replaced with actual values
func removeUnreplacedPlaceholders(formatToUse string) string {
	// Remove any remaining {param} placeholders
	re := regexp.MustCompile(`\{[^}]*\}`)
	formatToUse = re.ReplaceAllString(formatToUse, "")

	// Remove any remaining ${param} placeholders
	re = regexp.MustCompile(`\$\{[^}]*\}`)
	formatToUse = re.ReplaceAllString(formatToUse, "")

	// Clean up any double underscores that might result from removed placeholders
	re = regexp.MustCompile(`_{2,}`)
	formatToUse = re.ReplaceAllString(formatToUse, "_")

	// Clean up any leading/trailing underscores
	formatToUse = strings.Trim(formatToUse, "_")

	return formatToUse
}

func decorateInputPath(inputPath InputPath) InputPath {
	inputFileName := filepath.Base(inputPath.Path)
	inputPath.RawOpenSCADFileName = strings.Split(inputFileName, ".")[0]
	return inputPath
}

func (config *Config) GetInputPaths() []InputPath {
	if config.Debug {
		log.Printf("[DEBUG] GetInputPaths: InputPaths len=%d, InputPath=%s", len(config.Design.InputPaths), config.Design.InputPath)
	}
	if len(config.Design.InputPaths) > 0 {
		var inputPathResult []InputPath
		for i, ip := range config.Design.InputPaths {
			if config.Debug {
				log.Printf("[DEBUG] GetInputPaths: InputPaths[%d]=%+v", i, ip)
			}
			inputPathResult = append(inputPathResult, decorateInputPath(ip))
		}

		return inputPathResult
	}
	if config.Debug {
		log.Printf("[DEBUG] GetInputPaths: Using fallback InputPath: %s", config.Design.InputPath)
	}
	return []InputPath{
		decorateInputPath(InputPath{Path: config.Design.InputPath}),
	}
}

// WatcherStatusUI holds data for the watcher status UI
// (for use in templ components, to avoid import cycles)
type WatcherStatusUI struct {
	Watching    bool
	ConfigPaths []string
	Enabled     bool
}

type STLViewerParams struct {
	InstanceID  string
	PageUrlInfo PageUrlInfo
	STLPath     string
}

type Results struct {
	TimeTake time.Duration
}

// TestRunSummary is the test outcome from the latest completed processing run
// for a configuration. It is intentionally separate from the configuration:
// test outcomes are generated artifacts, not user-authored config.
type TestRunSummary struct {
	Passing int
	Failing int
	RanAt   time.Time
}

type BuildReportMetaParams struct {
	IsServerMode         bool
	ShowAI               bool
	TotalQueuedInstances int
	ConfigFilePath       string
	ServerFolder         string
	Config               *Config
	Instances            []InstanceConfig
	RepositoryStatus     *RepositoryStatus
}

// RepositoryStatus is a compact, read-only summary of the Git worktree that
// contains the project currently open in the server UI.
type RepositoryStatus struct {
	Root         string
	Branch       string
	LastCommit   string
	LastCommitAt time.Time
	Staged       int
	Modified     int
	Untracked    int
	Ahead        int
	Behind       int
}

type FilterGroup struct {
	Name string
}

type PageUrlInfo struct {
	HomeURL               string
	ConfigFileURL         string
	ConfigFilePath        string
	ConfigFilePathEncoded string
	ServerFolder          string
	ServerFolderEncoded   string
	PageURL               string
}

type EditConfigParams struct {
	ConfigFilePath        string
	ConfigFilePathEncoded string
	ServerFolder          string
	ServerFolderEncoded   string
	ReportURL             string
	FilePath              string
	FilePathEncoded       string
	Content               string
	FileFingerprint       string
	ErrorMsg              templ.Component
	InstanceCountLabel    string
	PreviewInstances      []InstanceConfig
	PreviewFeedback       []EditValidationFeedback
	SaveBlocked           bool
	IsPreview             bool
	PreviewSections       []EditPreviewSection
	PreviewSummary        []EditPreviewSummary
}

// EditValidationFeedback is returned by the server-mode config dry run.  The
// client renders it directly and must not offer a save while a blocking item is
// present.  The server repeats that check before writing the file.
type EditValidationFeedback struct {
	Message               string
	IsSaveBlocking        bool
	ExportNameFormatFixes []EditExportNameFormatFix
}

// EditExportNameFormatFix identifies the exact TOML export_name_format value
// that caused a duplicate-path validation error. The editor uses this to offer
// a safe, explicit fix without guessing which configuration level to change.
type EditExportNameFormatFix struct {
	Label        string
	Scope        string
	Selector     string
	Placeholders []string
}

type EditPreviewSection struct {
	Title       string
	Description string
	CountLabel  string
	HasItems    bool
	Items       []EditPreviewSectionItem
	Controls    []EditPreviewControl
}

type EditPreviewSectionItem struct {
	Title       string
	Subtitle    string
	Description string
}

type EditPreviewControl struct {
	Label       string
	Path        string
	Example     string
	Description string
}

type EditPreviewSummary struct {
	Label string
	Value string
}

type ReportMeta struct {
	IsServerMode          bool
	ShowAI                bool
	HasConfiguredTests    bool
	TotalQueuedInstances  int
	HomeURL               string
	ConfigFilePath        string
	ConfigFilePathEncoded string
	InstanceSetSignature  string
	ServerFolder          string
	ServerFolderEncoded   string
	ConfigVersion         string
	Results               Results
	TestRun               *TestRunSummary
	RepositoryStatus      *RepositoryStatus

	// BrowserRendering enables the optional WebAssembly renderer in the
	// generated report. BrowserBundleJSON contains the versioned data payload;
	// it is already JSON-escaped for use inside a script element.
	BrowserRendering  bool
	BrowserBundleJSON string
	BrowserAssetsBase string

	// OpenSCADVersion and OpenSCADOutOfDate let the report warn when the
	// renderer used for this run is older than the supported release.
	OpenSCADVersion        string
	OpenSCADOutOfDate      bool
	OpenSCADMinimumVersion string
}

// MCPProjectInfo is one project folder discovered under an MCP root.
type MCPProjectInfo struct {
	Label      string `json:"label"`
	Root       string `json:"root"`
	ConfigPath string `json:"config_path"`
}

// MCPParamInfo describes one tool parameter for the AI settings page.
type MCPParamInfo struct {
	Name        string
	Type        string
	Required    bool
	Description string
}

// MCPToolInfo is a read-only rendering of one advertised MCP tool.
type MCPToolInfo struct {
	Name         string
	Title        string
	Category     string
	Description  string
	ReadOnly     bool
	RequiresPush bool
	Gated        bool
	Params       []MCPParamInfo
}

// MCPClientSnippet is one copy-ready client configuration example.
type MCPClientSnippet struct {
	Title   string
	Client  string
	Format  string
	Content string
}

// AISettingsPageData is the view model for the read-only AI/MCP settings page.
// The page never persists anything: every value is derived from flags and the
// process environment, so it reports effective configuration only.
type AISettingsPageData struct {
	Title           string
	Enabled         bool
	HTTPMounted     bool
	StdioMode       bool
	EndpointURL     string
	ProgressPath    string
	StdioCommand    string
	ProtocolVersion string
	DetailLevel     string
	ReadOnly        bool
	AllowPush       bool
	Roots           []string
	BindAddress     string
	LoopbackOnly    bool
	Tools           []MCPToolInfo
	Snippets        []MCPClientSnippet
	Sources         []AISettingSource
	Notices         []string
}

// AISettingSource documents where an effective setting came from.
type AISettingSource struct {
	Name    string
	Value   string
	Flag    string
	Env     string
	Default string
}
