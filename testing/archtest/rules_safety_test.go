package archtest

import "testing"

func TestSafetyRulesRejectViolations(t *testing.T) {
	cases := []struct{ rule, path, bad, good string }{
		{"H-1", "database/query.go", "func Read(q orm.Query) { q.Find(nil) }", "func Read(q orm.Query) { q.Limit(10).Find(nil) }"},
		{"H-2", "contracts/files/port.go", "func Open() []byte { return nil }; func Import(rows []Row) {}; type Row struct{}", "func Open() io.Reader { return nil }; func Import(rows io.Reader) {}"},
		{"H-3", "database/store.go", "var lock sync.Mutex; type Store struct { lock sync.RWMutex }", "func Work() { var lock sync.Mutex; lock.Lock(); lock.Unlock() }"},
		{"H-4", "database/query.go", "func Query(name string) string { return \"SELECT * FROM \" + name }", "func Query() string { return \"SELECT * FROM \" + \"core_items\" }"},
		{"H-5", "contracts/security/port.go", "type Credentials struct { Password string; Secret string; Token string; Key string }", "type CredentialReference struct { ID string }"},
		{"H-6", "database/clock.go", "func Current() time.Time { return time.Now() }", "func Current(now func() time.Time) time.Time { return now() }"},
	}
	for _, tc := range cases {
		for _, valid := range []bool{false, true} {
			t.Run(tc.rule+map[bool]string{true: "/valid", false: "/violation"}[valid], func(t *testing.T) {
				body := tc.bad
				if valid {
					body = tc.good
				}
				a := parseFixture(t, map[string]string{tc.path: "package fixture\nimport (\"io\";\"sync\";\"time\";\"github.com/goravel/framework/contracts/database/orm\")\n" + body}, true)
				a.checkSafety()
				assertRuleFinding(t, a, tc.rule, !valid)
			})
		}
	}
}

func TestStreamingRuleCoversAuditedUploadAndReportShapes(t *testing.T) {
	a := parseFixture(t, map[string]string{"contracts/files.go": "package contracts\ntype FileUpload struct { Data []byte }\ntype ReportRow struct{}\ntype ReportSource interface { Rows() []ReportRow }"}, true)
	a.checkSafety()
	found := map[string]bool{}
	for _, f := range a.findings {
		if f.Rule == "H-2" {
			found[f.Symbol] = true
		}
	}
	if !found["FileUpload"] || !found["ReportSource"] {
		t.Fatalf("audit shapes missing: %+v", a.findings)
	}
	b := parseFixture(t, map[string]string{"contracts/files.go": "package contracts\nimport (\"io\"; \"iter\")\ntype FileUpload struct { Body io.Reader }\ntype ReportRow struct{}\ntype ReportSource interface { Rows() iter.Seq2[ReportRow, error] }"}, true)
	b.checkSafety()
	assertRuleFinding(t, b, "H-2", false)
}

func TestSafetyClockIsAdvisoryAndObserveIsExempt(t *testing.T) {
	a := parseFixture(t, map[string]string{"database/clock.go": "package database\nimport \"time\"\nfunc Now() time.Time { return time.Now() }"}, true)
	a.checkSafety()
	assertRuleFinding(t, a, "H-6", true)
	for _, f := range a.findings {
		if f.Rule == "H-6" && !f.Warning {
			t.Fatal("clock diagnostic must remain advisory")
		}
	}
	b := parseFixture(t, map[string]string{"observe/clock.go": "package observe\nimport \"time\"\nfunc Now() time.Time { return time.Now() }"}, true)
	b.checkSafety()
	assertRuleFinding(t, b, "H-6", false)
}

func TestSafetyProcessLocalMutexNeedsDocumentedException(t *testing.T) {
	a := parseFixture(t, map[string]string{"database/local.go": "package database\nimport \"sync\"\nvar mu sync.Mutex"}, true)
	a.allow = []exception{{Rule: "H-3", Path: "database/local.go", Reason: "process-local connection pool cache", Owner: "core", RemovalStep: "21"}}
	a.checkSafety()
	assertRuleFinding(t, a, "H-3", false)
}

func TestInferredPackageMutexNeedsProcessLocalException(t *testing.T) {
	a := parseFixture(t, map[string]string{"database/local.go": "package database\nimport \"sync\"\nvar mu = sync.Mutex{}"}, true)
	a.checkSafety()
	assertRuleFinding(t, a, "H-3", true)
}

func TestSafetySQLConcatenationIsFollowedThroughLocalVariables(t *testing.T) {
	a := parseFixture(t, map[string]string{"database/query.go": "package database\ntype query interface{Raw(string)}\nfunc Read(q query, value string) { where := \"id = \" + value; q.Raw(where) }"}, true)
	a.checkSafety()
	assertRuleFinding(t, a, "H-4", true)
}

func TestSafetySQLValuesRespectIdentifierScope(t *testing.T) {
	cases := []struct {
		name, body string
		want       bool
	}{
		{"other function local", `func helper(value string) { where := "id = " + value; _ = where }; func Read(q query, where string) { q.Raw(where) }`, false},
		{"shadow cannot conceal interpolation", `func Read(q query, value string) { where := "id = " + value; { where := "id = ?"; _ = where }; q.Raw(where) }`, true},
		{"unrelated shadow interpolation", `func Read(q query, value string) { where := "id = ?"; { where := "id = " + value; _ = where }; q.Raw(where) }`, false},
		{"closure cannot clear interpolation", `func Read(q query, value string) { where := "id = " + value; _ = func() { where = "id = ?" }; q.Raw(where) }`, true},
		{"parameter shadows global", `var input string; var where = "id = " + input; func Read(q query, where string) { q.Raw(where) }`, false},
		{"closure parameter shadows outer", `func Read(q query, input string) { where := "id = " + input; _ = where; _ = func(where string) { q.Raw(where) } }`, false},
		{"same variable parameterized", `func Read(q query, value string) { where := "id = " + value; where = "id = ?"; q.Raw(where) }`, false},
	}
	for _, typed := range []bool{true, false} {
		for _, tc := range cases {
			t.Run(tc.name+map[bool]string{true: "/typed", false: "/syntax"}[typed], func(t *testing.T) {
				a := parseFixture(t, map[string]string{"database/query.go": "package database\ntype query interface { Raw(string) }\n" + tc.body}, true)
				if !typed {
					a.files[0].pkg.TypesInfo = nil
				}
				a.checkSafety()
				assertRuleFinding(t, a, "H-4", tc.want)
			})
		}
	}
}

func TestSafetySecretSettingsRequireTransportRegressionEvidence(t *testing.T) {
	files := map[string]string{"settings/secret.go": "package settings\ntype Definition struct{ Secret bool }; var Definitions = []Definition{{Secret:true}}"}
	a := parseFixture(t, files, true)
	a.checkSafety()
	assertRuleFinding(t, a, "H-5", true)
	files["ui/transport/secret_test.go"] = "package transport\nimport \"testing\"\nfunc TestSecretSettingsNeverReachPayload(t *testing.T) { payload:=RenderSettings(); if ContainsSecret(payload) { t.Fatal(\"secret leaked\") } }"
	b := parseFixture(t, files, true)
	b.checkSafety()
	assertRuleFinding(t, b, "H-5", false)
}
