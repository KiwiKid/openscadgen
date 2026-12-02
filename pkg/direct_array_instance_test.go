package pkg

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kiwikid/openscadgen/pkg/models"
)

func TestGenerateInstancesKeepsDirectArrayParam(t *testing.T) {
	tmpDir := t.TempDir()

	configContent := `[openscadgen]
name = "raw_spec"
version = "v0.1"
export_name_format = "{designFileName}_{specName}"

[[openscadgen.input_paths]]
path = "./raw_spec.scad"

[[openscadgen.instances]]
name = "m7"
params = { specName = "M7", spec = [["system", "ISO"], ["type", "nut_info"], ["diameter", 7.0], ["pitch", 1.0], ["width", 11.0], ["shape", "hex"]] }
direct_array_params = ["spec"]
`
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config.toml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "raw_spec.scad"), []byte("cube(1);"), 0644); err != nil {
		t.Fatalf("Failed to write scad file: %v", err)
	}

	config, _, err := LoadConfigFromFile(models.CmdFlags{ConfigFile: configPath})
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	instances, _, err := GenerateInstances(config, config.Design.ConfiguredInstanceConfig[0], config.Design.InputPaths[0])
	if err != nil {
		t.Fatalf("GenerateInstances failed: %v", err)
	}
	if len(instances) != 1 {
		t.Fatalf("Expected 1 generated instance, got %d", len(instances))
	}

	want := []interface{}{
		[]interface{}{"system", "ISO"},
		[]interface{}{"type", "nut_info"},
		[]interface{}{"diameter", 7.0},
		[]interface{}{"pitch", 1.0},
		[]interface{}{"width", 11.0},
		[]interface{}{"shape", "hex"},
	}
	if got := instances[0].Params["spec"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("spec = %#v, want %#v", got, want)
	}

	args, err := appendOpenSCADDefinitions(nil, instances[0].Params)
	if err != nil {
		t.Fatalf("appendOpenSCADDefinitions failed: %v", err)
	}
	wantSpec := `spec=[["system", "ISO"], ["type", "nut_info"], ["diameter", 7], ["pitch", 1], ["width", 11], ["shape", "hex"]]`
	found := false
	for _, arg := range args {
		if arg == wantSpec {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("OpenSCAD args do not contain %q: %#v", wantSpec, args)
	}
}
