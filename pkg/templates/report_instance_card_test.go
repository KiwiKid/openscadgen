package templates

import (
	"context"
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kiwikid/openscadgen/pkg/models"
)

func TestEqualSTLFileSizeWarning(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.stl")
	second := filepath.Join(dir, "second.stl")
	if err := os.WriteFile(first, []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("size"), 0600); err != nil {
		t.Fatal(err)
	}

	warning := equalSTLFileSizeWarning([]models.GenerateSTLResult{
		{OutputPath: first, InstanceConfig: models.InstanceConfig{AutoName: "first"}},
		{OutputPath: second, InstanceConfig: models.InstanceConfig{AutoName: "second"}},
	})
	if !strings.Contains(warning, "first, second") || !strings.Contains(warning, "4 bytes") {
		t.Fatalf("expected equal-size warning, got %q", warning)
	}
}

func TestTestRunSummaryShowsPassingAndFailingCounts(t *testing.T) {
	var rendered strings.Builder
	summary := &models.TestRunSummary{Passing: 3, Failing: 1, RanAt: time.Date(2026, time.September, 14, 13, 0, 0, 0, time.UTC)}
	if err := TestRunSummaryOOB(summary).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	body := rendered.String()
	for _, needle := range []string{`id="test-run-summary"`, `hx-swap-oob="true"`, `3 passing`, `1 failing`} {
		if !strings.Contains(body, needle) {
			t.Fatalf("expected summary to contain %q, got %s", needle, body)
		}
	}
}

func TestImageURLsResolveToTheGeneratedExportImage(t *testing.T) {
	exportRoot := filepath.Join(t.TempDir(), "export", "v0.1")
	imagePath := filepath.Join(exportRoot, "img", "nested", "part-nice.png")
	if err := os.MkdirAll(filepath.Dir(imagePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		reportMode string
		resolve    func(t *testing.T, src string) string
	}{
		{
			name:       "saved report",
			reportMode: "",
			resolve: func(t *testing.T, src string) string {
				t.Helper()
				parsed, err := url.Parse(src)
				if err != nil {
					t.Fatal(err)
				}
				if parsed.Scheme != "file" {
					t.Fatalf("saved report image URL %q is not a file URL", src)
				}
				path := parsed.Path
				if runtime.GOOS == "windows" {
					path = strings.TrimPrefix(path, "/")
				}
				return filepath.FromSlash(path)
			},
		},
		{
			name:       "pages report",
			reportMode: "pages",
			resolve: func(t *testing.T, src string) string {
				t.Helper()
				return filepath.Join(exportRoot, filepath.FromSlash(src))
			},
		},
		{
			name:       "server generated result",
			reportMode: "view",
			resolve: func(t *testing.T, src string) string {
				t.Helper()
				parsed, err := url.Parse(src)
				if err != nil {
					t.Fatal(err)
				}
				relativePath := parsed.Query().Get("config_path")
				if filepath.IsAbs(relativePath) {
					t.Fatalf("server image URL exposes an absolute path: %q", src)
				}
				return filepath.Join(exportRoot, filepath.FromSlash(relativePath))
			},
		},
		{
			name:       "OOB update",
			reportMode: "complete",
			resolve: func(t *testing.T, src string) string {
				t.Helper()
				parsed, err := url.Parse(src)
				if err != nil {
					t.Fatal(err)
				}
				relativePath := parsed.Query().Get("config_path")
				if filepath.IsAbs(relativePath) {
					t.Fatalf("server image URL exposes an absolute path: %q", src)
				}
				return filepath.Join(exportRoot, filepath.FromSlash(relativePath))
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := buildReportImageURL(tc.reportMode, imagePath, exportRoot, exportRoot, "cache-bust")
			resolved := tc.resolve(t, src)
			if resolved != imagePath {
				t.Fatalf("image URL %q resolves to %q, want generated image %q", src, resolved, imagePath)
			}
			if _, err := os.Stat(resolved); err != nil {
				t.Fatalf("image URL %q does not point to a real output image: %v", src, err)
			}
		})
	}
}

func TestEmbeddedReportImagesBecomeDataURIs(t *testing.T) {
	exportRoot := filepath.Join(t.TempDir(), "export", "v0.1")
	imagePath := filepath.Join(exportRoot, "img", "part-nice.png")
	if err := os.MkdirAll(filepath.Dir(imagePath), 0o755); err != nil {
		t.Fatal(err)
	}
	const pixels = "\x89PNG\r\n\x1a\n not really a png, but byte-for-byte round-trippable"
	if err := os.WriteFile(imagePath, []byte(pixels), 0o644); err != nil {
		t.Fatal(err)
	}

	src := buildReportImageURL(ReportModeEmbedded, imagePath, exportRoot, exportRoot, "cache-bust")
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(src, prefix) {
		t.Fatalf("embedded report image URL %q does not start with %q", src, prefix)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(src, prefix))
	if err != nil {
		t.Fatalf("embedded image is not valid base64: %v", err)
	}
	if string(decoded) != pixels {
		t.Fatalf("embedded image bytes = %q, want the generated render bytes", decoded)
	}

	// Every reference to the same render must reuse one encoding.
	if again := buildReportImageURL(ReportModeEmbedded, imagePath, exportRoot, exportRoot, ""); again != src {
		t.Fatal("embedded image URL is not stable between references")
	}

	// A missing image falls back to a path that works when the report keeps its
	// img/ folder, and never blocks the report.
	missing := filepath.Join(exportRoot, "img", "gone.png")
	if fallback := buildReportImageURL(ReportModeEmbedded, missing, exportRoot, exportRoot, ""); fallback != "img/gone.png" {
		t.Fatalf("missing embedded image fallback = %q, want relative path %q", fallback, "img/gone.png")
	}

	if title := reportImageFailureMessage(ReportModeEmbedded, imagePath, exportRoot, exportRoot, ""); strings.Contains(title, "data:") {
		t.Fatalf("embedded failure message repeats the data URI: %q", title)
	}
}

func TestReportAndOOBCardUseTheServerImagePath(t *testing.T) {
	exportRoot := filepath.Join(t.TempDir(), "export", "v0.1")
	imagePath := filepath.Join(exportRoot, "img", "part-nice.png")
	instance := models.InstanceConfig{
		Name: "default", AutoName: "part", UniqueID: "part", IsComplete: true,
		ImageResults: []models.GenerateImageResult{{OutputPath: imagePath, CameraName: "nice"}},
	}
	reportMeta := models.ReportMeta{IsServerMode: true, ServerFolder: exportRoot}
	expected := buildServerImageURL(imagePath, exportRoot, "")

	var report strings.Builder
	if err := Report("view", &models.Config{}, []models.InstanceConfig{instance}, exportRoot, nil, nil, nil, reportMeta, 0, nil).Render(context.Background(), &report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report.String(), `src="`+expected+`"`) {
		t.Fatalf("server report does not use generated image path %q", expected)
	}

	var card strings.Builder
	if err := InstanceCardV2(instance, exportRoot, "complete", nil, reportMeta).Render(context.Background(), &card); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(card.String(), `src="`+expected+`"`) {
		t.Fatalf("OOB card does not use generated image path %q", expected)
	}
}

func TestServerReportDarkModeControlsRemainVisible(t *testing.T) {
	var rendered strings.Builder
	reportMeta := models.ReportMeta{IsServerMode: true}
	if err := Report("view", &models.Config{}, nil, t.TempDir(), nil, nil, nil, reportMeta, 0, nil).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}

	body := rendered.String()
	for _, needle := range []string{
		"color-scheme: dark;",
		".dark .input,",
		".dark .select select {",
		".bottom-nav-toggle .icon i {",
		"color: var(--text-color) !important;",
		`class="fas fa-chevron-up"`,
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("expected dark-mode controls to contain %q", needle)
		}
	}
}

func TestServerReportNavigationUsesACollapsedExpandableLeftRail(t *testing.T) {
	var rendered strings.Builder
	if err := Report("view", &models.Config{}, nil, t.TempDir(), nil, nil, nil, models.ReportMeta{IsServerMode: true}, 0, nil).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}

	body := rendered.String()
	for _, expected := range []string{
		"sidebarCollapsed: (function () { try { return localStorage.getItem('og-sidebar-collapsed') !== 'false'; } catch (e) { return true; } })(),",
		`grid-template-areas: "sidebar main";`,
		".og-report-sidebar { grid-area: sidebar; position: sticky; top: 0; height: 100vh; overflow-y: auto; }",
		".og-report-main { grid-area: main; min-width: 0; padding: 1rem; }",
		".og-report-layout.og-sidebar-collapsed { grid-template-columns: 4rem minmax(0, 1fr); }",
		"localStorage.setItem('og-sidebar-collapsed', sidebarCollapsed)",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("expected expandable left rail markup %q", expected)
		}
	}
	for _, unwanted := range []string{
		"grid-template-columns: 220px minmax(0, 1fr);",
		".og-report-sidebar { position: sticky; top: 0; align-self: start; }",
	} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("found obsolete sidebar layout %q", unwanted)
		}
	}
}

func TestInstanceCardV2RendersFailedOpenSCADDetails(t *testing.T) {
	instance := models.InstanceConfig{
		Name:            "default",
		AutoName:        "broken-instance",
		UniqueID:        "broken-instance",
		ConfigError:     "error running openscad: exit status 1",
		RunOutputPathV3: "/tmp/export/broken-instance.stl",
		Params: map[string]interface{}{
			"width":   42,
			"version": "v0.1",
		},
		IsComplete: true,
		STLResults: []models.GenerateSTLResult{
			{
				Command:   "openscad -o '/tmp/export/broken-instance.stl' '/tmp/input/broken.scad'",
				OutputLog: "ERROR: Parser error: syntax error in file broken.scad, line 17\nExecution aborted",
				Error:     "error running openscad: exit status 1",
			},
		},
	}

	reportMeta := models.ReportMeta{
		IsServerMode:          true,
		ConfigFilePathEncoded: "cfg",
		ServerFolderEncoded:   "srv",
		InstanceSetSignature:  "sig",
	}

	var rendered strings.Builder
	if err := InstanceCardV2(instance, "/tmp/export", "complete", []string{"width"}, reportMeta).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render instance card: %v", err)
	}

	body := rendered.String()
	for _, needle := range []string{
		`<details class="instance-card-v2__error-details">`,
		`<strong>Error:</strong> error running openscad: exit status 1`,
		`OpenSCAD command`,
		`Copy Command`,
		`openscad -o &#39;/tmp/export/broken-instance.stl&#39; &#39;/tmp/input/broken.scad&#39;`,
		`Full error log`,
		`Copy Error Log`,
		`ERROR: Parser error: syntax error in file broken.scad, line 17`,
		`Execution aborted`,
		`Copy params`,
		`data-openscad-params="width = 42;"`,
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("expected rendered instance card to contain %q\nbody=%s", needle, body)
		}
	}
}

func TestSharedOpenSTLFolderURL(t *testing.T) {
	exportDir := t.TempDir()
	otherDir := t.TempDir()
	instances := []models.InstanceConfig{
		{RunOutputPathV3: filepath.Join(exportDir, "a.stl")},
		{RunOutputPathV3: filepath.Join(exportDir, "b.stl")},
	}
	if got, shared := sharedOpenSTLFolderURL(instances); !shared || string(got) != fileURL(exportDir) {
		t.Fatalf("expected shared export folder %q, got %q (shared=%v)", fileURL(exportDir), got, shared)
	}
	instances[1].RunOutputPathV3 = filepath.Join(otherDir, "b.stl")
	if _, shared := sharedOpenSTLFolderURL(instances); shared {
		t.Fatal("expected different export folders not to be shared")
	}
}

func TestInstanceCardV2RendersImageSkipWarningAsTooltipIcon(t *testing.T) {
	imageSkipReason := "Skipping image because param mode does not match box,topBox,box-full-bottomModifier"
	instance := models.InstanceConfig{
		Name:               "bolt_sizer_logo",
		AutoName:           "bolt_sizer_logo",
		UniqueID:           "bolt_sizer_logo",
		SkippedImageReason: imageSkipReason,
	}

	var rendered strings.Builder
	if err := InstanceCardV2(instance, "/tmp/export", "complete", nil, models.ReportMeta{}).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render instance card: %v", err)
	}

	body := rendered.String()
	for _, needle := range []string{
		`<details class="instance-card-v2__warning">`,
		`class="has-text-warning" title="` + imageSkipReason + `" aria-label="` + imageSkipReason + `"`,
		`<i class="fas fa-exclamation-triangle" aria-hidden="true"></i>`,
		`<div class="instance-card-v2__warning-panel">` + imageSkipReason + `</div>`,
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("expected rendered image-skip warning to contain %q\nbody=%s", needle, body)
		}
	}
	if strings.Contains(body, `<strong>Image:</strong>`) {
		t.Fatalf("image-skip warning should be represented by an icon, got: %s", body)
	}
}

func TestInstanceCardV2KeepsItsProcessIndicatorVisibleWhileJobRuns(t *testing.T) {
	instance := models.InstanceConfig{AutoName: "reprocess-me", UniqueID: "reprocess-me"}
	reportMeta := models.ReportMeta{
		IsServerMode:          true,
		ConfigFilePathEncoded: "config",
		ServerFolderEncoded:   "folder",
		InstanceSetSignature:  "instances",
	}

	var rendered strings.Builder
	if err := InstanceCardV2(instance, t.TempDir(), "complete", nil, reportMeta).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render instance card: %v", err)
	}

	body := rendered.String()
	for _, needle := range []string{
		`data-og-process-form="instance"`,
		`hx-indicator="find [data-og-process-indicator]"`,
		`data-og-process-indicator`,
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("expected instance process UI to contain %q\nbody=%s", needle, body)
		}
	}
}

func TestReportOnlyPersistsPageLevelProcessFormsForRedirectRecovery(t *testing.T) {
	var rendered strings.Builder
	if err := Report("view", &models.Config{}, nil, t.TempDir(), nil, nil, nil, models.ReportMeta{}, 0, nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render report: %v", err)
	}

	body := strings.ReplaceAll(rendered.String(), "\r\n", "\n")
	for _, needle := range []string{
		"function ogIsPrimaryProcessForm(formEl)",
		"if (ogIsPrimaryProcessForm(formEl)) {",
		"ogRememberPendingProcess(formEl);",
		"indicator.classList.add('og-process-indicator--active');",
		".og-process-inline-indicator.og-process-indicator--active",
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("expected report process lifecycle to contain %q", needle)
		}
	}
}

func TestReportReplaysPendingProcessAtMostOnce(t *testing.T) {
	var rendered strings.Builder
	if err := Report("view", &models.Config{}, nil, t.TempDir(), nil, nil, nil, models.ReportMeta{}, 0, nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render report: %v", err)
	}

	body := strings.ReplaceAll(rendered.String(), "\r\n", "\n")
	for _, needle := range []string{
		"const OG_PENDING_PROCESS_MAX_AGE_MS = 30 * 1000;",
		"let ogPendingProcessReplayed = false;",
		"if (ogPendingProcessReplayed) {",
		"ogPendingProcessReplayed = true;",
		"createdAt: Date.now()",
		"if (formEl.dataset.ogProcessResume === '1') {",
		"delete formEl.dataset.ogProcessResume;",
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("expected pending-process replay guard to contain %q", needle)
		}
	}

	// The resumed request must consume the pending marker before it submits
	// and mark the form so its own before-request handler does not re-arm it.
	consume := strings.Index(body, "ogClearPendingProcess();\n            formEl.dataset.ogProcessResume = '1';")
	submit := strings.Index(body, "formEl.requestSubmit(submitButton || undefined);")
	if consume < 0 || submit < 0 || consume > submit {
		t.Fatalf("resume should consume the pending marker before submitting (consume=%d submit=%d)", consume, submit)
	}
}

func TestInstanceCardV2LinksTestTagsToInstance(t *testing.T) {
	instance := models.InstanceConfig{
		AutoName: "tested-instance",
		UniqueID: "tested-instance-id",
		STLResults: []models.GenerateSTLResult{{Tests: []models.GeometryTestResult{
			{Type: "flatness", Passed: true},
			{Type: "no-holes", Passed: false, Message: "hole found"},
		}}},
	}

	var rendered strings.Builder
	if err := InstanceCardV2(instance, "/tmp/export", "complete", nil, models.ReportMeta{}).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render instance card: %v", err)
	}

	body := rendered.String()
	for _, needle := range []string{
		`href="#instance-tested-instance-id"` + ` title="View flatness test results for tested-instance"`,
		`href="#instance-tested-instance-id"` + ` title="hole found"`,
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("expected test tag link %q in rendered card\nbody=%s", needle, body)
		}
	}
}

func TestOpenSCADParamsFormatsAppliedValues(t *testing.T) {
	params := map[string]interface{}{
		"label":   "chip \"cover\"",
		"enabled": "true",
		"sizes":   []interface{}{42, "thin", false},
		"version": "v0.1",
	}

	got := openSCADParams(params)
	want := "enabled = true;\nlabel = \"chip \\\"cover\\\"\";\nsizes = [42, \"thin\", false];"
	if got != want {
		t.Fatalf("unexpected OpenSCAD parameters:\nwant: %s\n got: %s", want, got)
	}
}

func TestGetInstanceAppliedParamsPrefersRenderedParams(t *testing.T) {
	instance := models.InstanceConfig{
		Params: map[string]interface{}{"ignored": true, "width": 42},
		STLResults: []models.GenerateSTLResult{{
			AppliedParams: map[string]interface{}{"width": 42},
		}},
	}

	params := getInstanceAppliedParams(instance)
	if len(params) != 1 || params["width"] != 42 {
		t.Fatalf("expected rendered parameters, got %#v", params)
	}
}

func TestReportRendersOpenSCADButtonsForConfiguredSCADFiles(t *testing.T) {
	config := &models.Config{Design: models.DesignConfig{
		Name:             "example",
		Version:          "v0.1",
		ExportNameFormat: "{designFileName}",
		InputPaths: []models.InputPath{
			{Path: "./first.scad"},
			{Path: "./first.scad"},
			{Path: "nested/second.scad"},
			{Path: "notes.txt"},
		},
	}}
	reportMeta := models.ReportMeta{
		IsServerMode:          true,
		ConfigFilePathEncoded: "Y29uZmlnLnRvbWw=",
		ServerFolderEncoded:   "cHJvamVjdHM=",
	}

	var rendered strings.Builder
	if err := Report("view", config, nil, "", nil, nil, nil, reportMeta, 0, nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render report: %v", err)
	}
	body := rendered.String()
	if strings.Contains(body, "Open first.scad") || strings.Contains(body, "Open second.scad") {
		t.Fatalf("configured SCAD files must not render duplicate navigation buttons\nbody=%s", body)
	}
	if count := strings.Count(body, "Open in OpenSCAD"); count != 2 {
		t.Fatalf("expected one title-adjacent OpenSCAD button per configured SCAD file, got %d\nbody=%s", count, body)
	}
	if strings.Contains(body, "notes.txt") {
		t.Fatalf("non-SCAD input must not render an OpenSCAD button\nbody=%s", body)
	}
}
