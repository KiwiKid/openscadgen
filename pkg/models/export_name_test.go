package models

import "testing"

func TestMakeFileNameReplacementsSlashInValues(t *testing.T) {
	tests := []struct {
		name         string
		format       string
		params       map[string]interface{}
		globalParams map[string]interface{}
		instanceName string
		replacement  string
		want         string
	}{
		{
			name:   "fraction is one filename by default",
			format: "{designFileName}_{spec}",
			params: map[string]interface{}{"spec": "1/4"},
			want:   "part_1-4",
		},
		{
			name:   "backslash is replaced too",
			format: "{designFileName}_{spec}",
			params: map[string]interface{}{"spec": `1\4`},
			want:   "part_1-4",
		},
		{
			name:        "custom replacement",
			format:      "{designFileName}_{spec}",
			params:      map[string]interface{}{"spec": "5/16"},
			replacement: "_",
			want:        "part_5_16",
		},
		{
			name:        "explicit slash restores folder behaviour",
			format:      "{designFileName}_{spec}",
			params:      map[string]interface{}{"spec": "1/4"},
			replacement: "/",
			want:        "part_1/4",
		},
		{
			name:   "literal template slashes still make subfolders",
			format: "previews/{designFileName}_{mode}",
			params: map[string]interface{}{"mode": "a/b"},
			want:   "previews/part_a-b",
		},
		{
			name:         "instance names are sanitized",
			format:       "{designFileName}_{instanceName}",
			params:       map[string]interface{}{},
			instanceName: "left/right",
			want:         "part_left-right",
		},
		{
			name:         "global parameter values are sanitized",
			format:       "{designFileName}_{size}",
			params:       map[string]interface{}{},
			globalParams: map[string]interface{}{"size": "3/8"},
			want:         "part_3-8",
		},
		{
			name:   "repeated slashes do not collide with separator",
			format: "{designFileName}_{spec}",
			params: map[string]interface{}{"spec": "1//4"},
			want:   "part_1--4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MakeFileNameReplacements(tt.globalParams, tt.params, nil, tt.format, "v1", "part", "", tt.instanceName, "", tt.replacement)
			if got != tt.want {
				t.Fatalf("MakeFileNameReplacements() = %q, want %q", got, tt.want)
			}
		})
	}
}
