package server

import (
	"testing"
)

// TestFormToCmdFlagsCarriesSingleFileReport guards the checkbox plumbing: the
// experimental single-file report is requested per processing run from the web
// form, so it must survive the form-to-flags mapping.
func TestFormToCmdFlagsCarriesSingleFileReport(t *testing.T) {
	if flags := formToCmdFlags(StartProcessingForm{SingleFileReport: true}); !flags.SingleFileReport {
		t.Fatal("formToCmdFlags dropped the single_file_report checkbox")
	}
	if flags := formToCmdFlags(StartProcessingForm{}); flags.SingleFileReport {
		t.Fatal("single_file_report must default to off")
	}
}
