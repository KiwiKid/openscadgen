package pkg

import (
	"testing"

	"github.com/kiwikid/openscadgen/pkg/models"
)

func TestBuildReportMetaFlagsOldOpenSCAD(t *testing.T) {
	base := models.BuildReportMetaParams{Config: &models.Config{}}
	base.Config.OpenSCADVersion = "OpenSCAD version 2021.01"

	meta := BuildReportMeta(base, models.Results{})
	if !meta.OpenSCADOutOfDate {
		t.Fatal("expected old OpenSCAD to be flagged")
	}
	if meta.OpenSCADVersion != "2021.01" {
		t.Fatalf("OpenSCADVersion = %q; want 2021.01", meta.OpenSCADVersion)
	}
	if meta.OpenSCADMinimumVersion != OpenSCADMinimumVersionLabel() {
		t.Fatalf("OpenSCADMinimumVersion = %q", meta.OpenSCADMinimumVersion)
	}
}

func TestBuildReportMetaDetectsConfiguredTests(t *testing.T) {
	base := models.BuildReportMetaParams{Config: &models.Config{}}
	if meta := BuildReportMeta(base, models.Results{}); meta.HasConfiguredTests {
		t.Fatal("expected no configured tests")
	}

	base.Config.Design.Tests = []models.GeometryTest{{Type: "is-flat"}}
	if meta := BuildReportMeta(base, models.Results{}); !meta.HasConfiguredTests {
		t.Fatal("expected configured design test")
	}

	base.Config.Design.Tests = nil
	base.Instances = []models.InstanceConfig{{
		ExportImages: []models.ExportCameraCoordinates{{
			Tests: []models.GeometryTest{{Type: "color-in-bounding-box"}},
		}},
	}}
	if meta := BuildReportMeta(base, models.Results{}); !meta.HasConfiguredTests {
		t.Fatal("expected configured per-image test")
	}
}
