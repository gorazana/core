package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/appui"
)

func TestCLIUIUseDispatchAndHelp(t *testing.T) {
	previous := installUI
	t.Cleanup(func() { installUI = previous })
	var called appui.Options
	installUI = func(ctx context.Context, options appui.Options) (appui.Result, error) {
		called = options
		return appui.Result{Changed: true, Commit: appui.ReactCommit}, nil
	}
	out, err := executeCLI(t, "", false, "ui", "use", "react", "--dir", "./store")
	if err != nil || called.Kit != "react" || called.Dir != "./store" || !strings.Contains(out, "React UI ready") {
		t.Fatalf("UI dispatch: %+v %q %v", called, out, err)
	}
	for _, args := range [][]string{{"help", "ui"}, {"ui", "use", "--help"}} {
		out, err = executeCLI(t, "", false, args...)
		if err != nil || !strings.Contains(out, "Usage") || !strings.Contains(out, "Examples") {
			t.Fatalf("UI help: %q %v", out, err)
		}
	}
	installUI = func(context.Context, appui.Options) (appui.Result, error) {
		return appui.Result{}, errors.New("fixture installation failure")
	}
	_, err = executeCLI(t, "", false, "ui", "use", "react")
	if err == nil || !strings.Contains(err.Error(), "fixture installation failure") {
		t.Fatalf("installation failure lost: %v", err)
	}
}

func TestCLIUIRejectsUnsupportedAndDeferredPreparation(t *testing.T) {
	for _, args := range [][]string{{"ui", "use", "vue"}, {"new", "store", "--ui", "vue"}, {"new", "store", "--ui="}} {
		_, err := executeCLI(t, "", false, args...)
		if err == nil || !strings.Contains(err.Error(), "available kit: react") {
			t.Fatalf("missing selector explanation for %v: %v", args, err)
		}
	}
	for _, args := range [][]string{{"new", "store", "--ui", "react", "--skip-frontend"}, {"new", "store", "--ui", "react", "--frontend", "skip"}} {
		_, err := executeCLI(t, "", false, args...)
		if err == nil || !strings.Contains(err.Error(), "prepared frontend") {
			t.Fatalf("missing UI preparation requirement for %v: %v", args, err)
		}
	}
}

func TestCLINewExplicitFalseParentFlagsSuppressWizard(t *testing.T) {
	for _, args := range [][]string{{"--quiet=false", "new"}, {"--no-ansi=false", "new"}, {"-vvv", "new"}} {
		out, err := executeCLI(t, "", true, args...)
		if err == nil || strings.Contains(out, "Application directory [") {
			t.Fatalf("flagged new prompted: %v %q %v", args, out, err)
		}
	}
}
