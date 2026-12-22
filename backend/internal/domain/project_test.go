package domain

import "testing"

func TestValidProjectID(t *testing.T) {
	for _, valid := range []string{"a", "proj-1", "App_2026"} {
		if !ValidProjectID(valid) {
			t.Errorf("expected ValidProjectID(%q) = true", valid)
		}
	}
	for _, invalid := range []string{"", "-bad", "_bad", "bad/id", "bad id"} {
		if ValidProjectID(invalid) {
			t.Errorf("expected ValidProjectID(%q) = false", invalid)
		}
	}
}

func TestValidProjectKind(t *testing.T) {
	for _, valid := range []string{"frontend", "backend", "fullstack", "database", "design"} {
		if !ValidProjectKind(valid) {
			t.Errorf("expected ValidProjectKind(%q) = true", valid)
		}
	}
	for _, invalid := range []string{"", "mobile", "unknown"} {
		if ValidProjectKind(invalid) {
			t.Errorf("expected ValidProjectKind(%q) = false", invalid)
		}
	}
}

func TestValidateAvailableStack(t *testing.T) {
	cases := []struct {
		kind, stack, fw string
		wantErr         bool
	}{
		{"frontend", "react", "", false},
		{"frontend", "vue", "", true},
		{"backend", "nodejs", "", false},
		{"backend", "nodejs", "express", false},
		{"backend", "nodejs", "fastify", false},
		{"backend", "nodejs", "nestjs", false},
		{"backend", "nodejs", "hapi", false},
		{"backend", "nodejs", "koa", true},
		{"backend", "go", "", true},
		{"database", "sqlite", "", false},
		{"database", "postgres", "", false},
		{"database", "mysql", "", false},
		{"database", "mariadb", "", false},
		{"database", "oracle", "", true},
		{"fullstack", "nextjs", "", false},
		{"fullstack", "react", "", true},
	}
	for _, tc := range cases {
		err := ValidateAvailableStack(tc.kind, tc.stack, tc.fw)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateAvailableStack(%q,%q,%q) err=%v wantErr=%v", tc.kind, tc.stack, tc.fw, err, tc.wantErr)
		}
	}
}
