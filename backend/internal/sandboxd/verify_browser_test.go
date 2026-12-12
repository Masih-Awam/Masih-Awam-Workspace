package sandboxd

import (
	"strings"
	"testing"
)

func TestVideoSysrootFontEnvReadsTheFontsUnderTheSysroot(t *testing.T) {
	env := videoSysrootFontEnv("/toolchains/video/sysroot")
	want := map[string]string{
		"FONTCONFIG_PATH":    "/toolchains/video/sysroot/etc/fonts",
		"FONTCONFIG_SYSROOT": "/toolchains/video/sysroot",
	}
	got := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (without FONTCONFIG_SYSROOT Chromium finds no font and dies on a page with an input)", k, got[k], v)
		}
	}
}
