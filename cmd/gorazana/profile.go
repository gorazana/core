package main

import (
	"fmt"

	"github.com/gorazana/core/internal/appinit"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/profiles"
)

func createProfileApp(o appinit.Options, profile string) error {
	return installProfile(o, profile, appinit.Create, apppackages.Add)
}

func installProfile(o appinit.Options, name string, create func(appinit.Options) error, add func(apppackages.Options, []string) error) error {
	p, err := profiles.Load(name)
	if err != nil {
		return err
	}
	o.Version = p.Core
	if err := create(o); err != nil {
		return err
	}
	if err := add(apppackages.Options{Dir: o.Dir, Output: clioutput.Writer()}, p.Packages); err != nil {
		return fmt.Errorf("install profile %s in %s: %w", name, o.Dir, err)
	}
	return nil
}
