package appui

import (
	"bytes"
	"strings"
	"testing"
)

func TestHostReviewParenthesizedUIIsNotDuplicated(t *testing.T) {
	source := hostProviderFixture(strings.Replace(hostProviderBody, "configureUI(app)", "(configureUI)(app)", 1))
	got, err := validateHostConfiguration(source)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(source, got) || bytes.Count(got, []byte("configureUI")) != 1 {
		t.Fatal("validation changed or duplicated UI call")
	}
}

func TestHostReviewRejectsConfigureUIShadow(t *testing.T) {
	for name, statement := range map[string]string{"variable": "configureUI := other", "type": "type configureUI func(any) error", "captured": "func(){ configureUI := other; configureUI(app) }()"} {
		t.Run(name, func(t *testing.T) {
			source := hostProviderFixture(strings.Replace(hostProviderBody, "module.Bind(app, registry)", "module.Bind(app, registry); "+statement, 1))
			if _, err := validateHostConfiguration(source); err == nil {
				t.Fatal("accepted shadowed UI configuration")
			}
		})
	}
}

func TestHostReviewRejectsOtherAppWrites(t *testing.T) {
	for name, statement := range map[string]string{"captured assignment": "func(){app=other}()", "range assignment": "for _, app = range applications {}", "local shadow": "if ready { app := other; use(app) }"} {
		t.Run(name, func(t *testing.T) {
			source := hostProviderFixture(strings.Replace(hostProviderBody, "module.Bind(app, registry)", "module.Bind(app, registry); "+statement, 1))
			if _, err := validateHostConfiguration(source); err == nil {
				t.Fatal("accepted unproved app identity")
			}
		})
	}
}
