package main

import (
	"embed"
	"io/fs"
	"log"

	"patool/internal/app"
)

//go:embed web/dist
var assets embed.FS

func main() {
	dist, err := fs.Sub(assets, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	server, err := app.NewAuthenticatedServer(dist, ".appdata")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Patool listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
