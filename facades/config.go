package facades

import (
	"github.com/goravel/framework/contracts/config"
)

func Config() config.Config {
	return ConfigFor("core")
}

// ConfigFor forwards configuration reads and attributes Add calls to owner.
// Views retain their original application and config, including when acquired
// before GuardConfigWrites activates that application's ownership policy.
func ConfigFor(owner string) config.Config {
	app := App()
	return &configView{Config: app.MakeConfig(), application: app, owner: owner}
}
