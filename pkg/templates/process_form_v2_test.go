package templates

import (
	"context"
	"strings"
	"testing"

	"github.com/kiwikid/openscadgen/pkg/models"
)

func TestProcessFormsOnlyRenderRunTestsForConfiguredTests(t *testing.T) {
	forms := []struct {
		name   string
		render func(models.ReportMeta) string
	}{
		{
			name: "slim",
			render: func(reportMeta models.ReportMeta) string {
				var rendered strings.Builder
				if err := SlimProcessForm(reportMeta).Render(context.Background(), &rendered); err != nil {
					t.Fatal(err)
				}
				return rendered.String()
			},
		},
		{
			name: "full",
			render: func(reportMeta models.ReportMeta) string {
				var rendered strings.Builder
				if err := ProcessFormV2(reportMeta).Render(context.Background(), &rendered); err != nil {
					t.Fatal(err)
				}
				return rendered.String()
			},
		},
	}

	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			if body := form.render(models.ReportMeta{}); strings.Contains(body, `name="run_tests"`) {
				t.Fatalf("Run tests should be hidden without configured tests: %s", body)
			}
			if body := form.render(models.ReportMeta{HasConfiguredTests: true}); !strings.Contains(body, `name="run_tests"`) {
				t.Fatalf("Run tests should be shown when tests are configured: %s", body)
			}
		})
	}
}

// TestProcessFormOffersExperimentalSingleFileReport keeps the opt-in visible but
// clearly marked, and off by default.
func TestProcessFormOffersExperimentalSingleFileReport(t *testing.T) {
	var rendered strings.Builder
	if err := ProcessFormV2(models.ReportMeta{}).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render process form: %v", err)
	}
	body := rendered.String()

	if !strings.Contains(body, `name="single_file_report"`) {
		t.Fatal("process form is missing the single_file_report checkbox")
	}
	if strings.Contains(body, `name="single_file_report" value="true" checked`) {
		t.Fatal("single-file report must be off by default")
	}
	if !strings.Contains(body, "experimental") {
		t.Fatal("single-file report option should be labelled experimental")
	}
}
