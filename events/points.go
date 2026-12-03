package events

import (
	"strconv"

	"github.com/gorazana/core/kernel/extension"
)

var (
	// Catalogue declares integration events by their contributing module, name, and version.
	Catalogue = extension.Define("core.events", extension.Options[Definition]{
		Key: func(d Definition) string { return Key(d.Name, d.Version) },
	})
	// Listeners declares subscriptions under their contributing module's name.
	Listeners = extension.Define("core.listeners", extension.Options[Listener]{
		Key: func(l Listener) string { return l.Name },
	})
)

// Key returns the catalogue identity for an event name and payload version.
func Key(name string, version int) string {
	return name + "@" + strconv.Itoa(version)
}

// Latest returns the highest version registered for the exact event name.
func Latest(src extension.Source, name string) (Definition, bool) {
	var latest Definition
	found := false
	for _, definition := range Catalogue.All(src) {
		if definition.Name == name && (!found || definition.Version > latest.Version) {
			latest = definition
			found = true
		}
	}
	return latest, found
}
