package sandboxd

import (
	"reflect"
	"testing"
)

func TestVitestArgsMatchPinnedVitestCLI(t *testing.T) {
	const report = "/tmp/report.json"
	for name, args := range map[string][]string{
		"publish verification": vitestVerifyArgs(report),
		"test action":          vitestTestArgs(report),
	} {
		for _, arg := range args {
			if arg == "--fsModuleCache=false" {
				t.Errorf("%s includes an unsupported Vitest flag: %v", name, args)
			}
		}
	}
	if got, want := vitestVerifyArgs(report), []string{"run", "--pool=threads", "--no-isolate", "--reporter=default", "--reporter=json", "--outputFile.json=" + report}; !reflect.DeepEqual(got, want) {
		t.Fatalf("publish verification args = %v, want %v", got, want)
	}
	if got, want := vitestTestArgs(report), []string{"run", "--pool=threads", "--no-isolate", "--reporter=json", "--outputFile=" + report}; !reflect.DeepEqual(got, want) {
		t.Fatalf("test action args = %v, want %v", got, want)
	}
}
