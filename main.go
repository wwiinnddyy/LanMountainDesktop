package main

import (
	"log"

	"github.com/LanMountain/LanMountainDesktop/internal/app"
)

func main() {
	log.SetFlags(log.Ltime)
	application := app.New()
	if err := application.Run(); err != nil {
		log.Fatal(err)
	}
}
