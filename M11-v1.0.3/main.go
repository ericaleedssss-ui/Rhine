package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/app"
	"netease-music-mygo/internal/automix"
)

// The portable release build sets this from mygo.json.
var releaseVersion string

func main() {
	if automix.IsHelper(os.Args) {
		automix.RunHelper()
		return
	}
	if releaseVersion != "" {
		mygo.App.SetVersion(releaseVersion)
		refreshInstalledVersion(releaseVersion)
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
