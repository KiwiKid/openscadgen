package templates

import (
	"context"
	"strings"
	"testing"

	"github.com/kiwikid/openscadgen/pkg/models"
)

func TestOpenSCADNavWidgetWarnsWhenOutOfDate(t *testing.T) {
	var b strings.Builder
	err := OpenSCADNavWidget(OpenSCADNavView{
		Available:      true,
		Version:        "2021.01",
		MinimumVersion: "2024",
		OutOfDate:      true,
	}).Render(context.Background(), &b)
	if err != nil {
		t.Fatalf("render nav widget: %v", err)
	}
	body := b.String()
	for _, want := range []string{
		"OpenSCAD out of date",
		"older than the supported minimum (2024 or newer)",
		"Download current OpenSCAD",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("nav widget is missing %q:\n%s", want, body)
		}
	}
}

func TestReportShowsOpenSCADOutOfDateBanner(t *testing.T) {
	var b strings.Builder
	err := Report("view", &models.Config{}, nil, t.TempDir(), nil, nil, nil, models.ReportMeta{
		OpenSCADVersion:        "2021.01",
		OpenSCADOutOfDate:      true,
		OpenSCADMinimumVersion: "2024",
	}, 0, nil).Render(context.Background(), &b)
	if err != nil {
		t.Fatalf("render report: %v", err)
	}
	body := b.String()
	for _, want := range []string{
		"OpenSCAD is out of date",
		"older than the supported minimum (2024 or newer)",
		"Download current OpenSCAD",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("report is missing %q:\n%s", want, body)
		}
	}
}
