package main

import "github.com/christopher/co/coordinator"

// App holds dependencies for the co CLI.
type App struct {
	Coord *coordinator.Coordinator
}
