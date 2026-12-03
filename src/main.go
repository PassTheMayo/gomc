package main

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"main/src/command"
	"main/src/config"
	"main/src/server"
	"main/src/worldgen"
)

var conf *config.Config = config.New()

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// Read the configuration file.
	if err := conf.ReadFile("config.yml"); err != nil {
		panic(err)
	}

	log.Info("Successfully loaded configuration file")

	if conf.ViewDistance < 2 || conf.ViewDistance > 32 {
		panic(errors.New("view_distance must be between 2 and 32"))
	}

	if conf.SimulationDistance < 2 || conf.SimulationDistance > 32 {
		panic(errors.New("simulation_distance must be between 2 and 32"))
	}

	if conf.MaxPlayers < 1 {
		panic(errors.New("max_players must be at least 1"))
	}

	if conf.World.Generator != worldgen.NameTerrain && conf.World.Generator != worldgen.NameFlat {
		panic(errors.New("world.generator must be terrain or flat"))
	}

	if conf.OpPermissionLevel < command.LevelAll || conf.OpPermissionLevel > command.LevelOwners {
		panic(errors.New("op_permission_level must be between 0 and 4"))
	}

	for _, op := range conf.Operators {
		if op.Level < command.LevelAll || op.Level > command.LevelOwners {
			panic(fmt.Errorf("operator %s must have a level between 1 and 4", op.Name))
		}
	}

	// Open the world and prepare the spawn area.
	srv, err := server.New(conf, log)

	if err != nil {
		panic(err)
	}

	// Accept connections until the process is asked to stop.
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			log.Error("Server stopped accepting connections", "error", err)
			os.Exit(1)
		}
	}()

	// Run commands typed into the console, like vanilla's console handler.
	go func() {
		scanner := bufio.NewScanner(os.Stdin)

		for scanner.Scan() {
			srv.RunConsoleCommand(scanner.Text())
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	select {
	case <-signals:
	case <-srv.Stopping():
	}

	log.Info("Shutting down")

	if err := srv.Shutdown(); err != nil {
		log.Error("Failed to save the world", "error", err)
		os.Exit(1)
	}
}
