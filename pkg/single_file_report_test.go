package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kiwikid/openscadgen/pkg/models"
)

// TestSingleFileReportEmbedsPreviewImages covers the experimental
// [openscadgen].single_file_report option: the saved report must carry the
// render itself so report.html can be shared without the img/ folder.
func TestSingleFileReportEmbedsPreviewImages(t *testing.T) {
	exportDir := filepath.Join(t.TempDir(), "export", "v0.1")
	imagePath := filepath.Join(exportDir, "img", "part-nice.png")
	if err := os.MkdirAll(filepath.Dir(imagePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, []byte("\x89PNG\r\n\x1a\nrender-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	newInstance := func() models.InstanceConfig {
		return models.InstanceConfig{
			Name:       "default",
			AutoName:   "part",
			UniqueID:   "part-nice",
			IsComplete: true,
			ImageResults: []models.GenerateImageResult{{
				OutputPath: imagePath,
				CameraName: "nice",
			}},
		}
	}
	newConfig := func(singleFile bool) *models.Config {
		config := &models.Config{SingleFileReport: singleFile}
		config.Design.Name = "part"
		config.Design.Version = "v0.1"
		return config
	}

	t.Run("enabled", func(t *testing.T) {
		_, reportPath, err := GenerateOutputReport(newConfig(true), []models.InstanceConfig{newInstance()}, nil, nil, exportDir, true, "", time.Second)
		if err != nil {
			t.Fatalf("GenerateOutputReport: %v", err)
		}
		body := readReport(t, reportPath)
		if !strings.Contains(body, `src="data:image/png;base64,`) {
			t.Fatal("single-file report does not embed the preview image as a data URI")
		}
		if strings.Contains(body, fileURLForTest(imagePath)) {
			t.Fatal("single-file report still links the render with a file:// URL")
		}
	})

	t.Run("disabled", func(t *testing.T) {
		_, reportPath, err := GenerateOutputReport(newConfig(false), []models.InstanceConfig{newInstance()}, nil, nil, exportDir, true, "", time.Second)
		if err != nil {
			t.Fatalf("GenerateOutputReport: %v", err)
		}
		body := readReport(t, reportPath)
		if strings.Contains(body, "data:image/png;base64,") {
			t.Fatal("default report unexpectedly embedded the preview image")
		}
		if !strings.Contains(body, "file:///") && !strings.Contains(body, "file://") {
			t.Fatal("default report no longer references the render on disk")
		}
	})
}

func readReport(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	return string(body)
}

func fileURLForTest(path string) string {
	slashed := strings.ReplaceAll(path, `\`, "/")
	if len(slashed) > 0 && slashed[0] != '/' {
		slashed = "/" + slashed
	}
	return "file://" + slashed
}
