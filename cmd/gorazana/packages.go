package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/privateaccess"
)

const packageUsage = "gorazana add <package>... [--group <group>] [--dir .]\n  gorazana remove <key|package>... [--dir .]"

func packageCommand(command string, args []string) error {
	options, packages, err := parsePackageArguments(args)
	if err != nil {
		return err
	}
	options.Output = clioutput.Writer()
	switch command {
	case "add":
		remote, err := apppackages.PrivateDownloads(options.Dir, packages)
		if err != nil {
			return err
		}
		if err = privateaccess.Check(context.Background(), remote); err != nil {
			return err
		}
		return apppackages.Add(options, packages)
	case "remove":
		if options.Group != "" {
			return fmt.Errorf("--group is only available for gorazana add")
		}
		return apppackages.Remove(options, packages)
	default:
		return fmt.Errorf("unknown package command %q", command)
	}
}

func parsePackageArguments(args []string) (apppackages.Options, []string, error) {
	options := apppackages.Options{Dir: "."}
	packages := []string{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "--":
			packages = append(packages, args[index+1:]...)
			index = len(args)
		case arg == "--dir":
			index++
			if index == len(args) || args[index] == "" {
				return options, nil, fmt.Errorf("--dir requires an application directory")
			}
			options.Dir = args[index]
		case strings.HasPrefix(arg, "--dir="):
			options.Dir = strings.TrimPrefix(arg, "--dir=")
			if options.Dir == "" {
				return options, nil, fmt.Errorf("--dir requires an application directory")
			}
		case arg == "--group":
			index++
			if index == len(args) || args[index] == "" || strings.HasPrefix(args[index], "-") {
				return options, nil, fmt.Errorf("--group requires a group name")
			}
			options.Group = args[index]
		case strings.HasPrefix(arg, "--group="):
			options.Group = strings.TrimPrefix(arg, "--group=")
			if options.Group == "" {
				return options, nil, fmt.Errorf("--group requires a group name")
			}
		case strings.HasPrefix(arg, "-"):
			return options, nil, fmt.Errorf("unknown package option %s; usage: %s", arg, packageUsage)
		default:
			packages = append(packages, arg)
		}
	}
	if len(packages) == 0 {
		return options, nil, fmt.Errorf("at least one package is required; usage: %s", packageUsage)
	}
	return options, packages, nil
}
