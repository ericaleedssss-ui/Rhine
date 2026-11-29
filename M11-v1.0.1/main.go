package main

import (
	"log"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/app"
)

// The portable release build sets this from mygo.json.
var releaseVersion string

func main() {
	if releaseVersion != "" {
		mygo.App.SetVersion(releaseVersion)
		refreshInstalledVersion(releaseVersion)
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
