package main

import (
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/mavry/mavry/daemon/internal/agent"
	"github.com/mavry/mavry/daemon/internal/appfactory"
	"github.com/mavry/mavry/daemon/internal/apps"
	"github.com/mavry/mavry/daemon/internal/bootstrap"
	"github.com/mavry/mavry/daemon/internal/events"
	"github.com/mavry/mavry/daemon/internal/httpapi"
	"github.com/mavry/mavry/daemon/internal/store/sqlite"
	"github.com/mavry/mavry/daemon/internal/tasks"
	"github.com/mavry/mavry/daemon/internal/terminal"
	"github.com/mavry/mavry/daemon/internal/workbench"
	"github.com/mavry/mavry/daemon/internal/workspace"
)

func main() {
	config, cleanup, err := buildConfig(readEnv)
	if err != nil {
		log.Fatal(err)
	}
	defer cleanup()

	listener, err := net.Listen("tcp", config.Addr)
	if err != nil {
		log.Fatal(err)
	}

	if path := os.Getenv("MAVRYD_LISTENER_INFO"); path != "" {
		info := bootstrap.BuildListenerInfo(listener.Addr(), config.Token)
		if err := bootstrap.WriteListenerInfo(path, info); err != nil {
			log.Fatal(err)
		}
	}

	server := &http.Server{
		Handler: httpapi.NewServer(config),
	}

	log.Printf("mavryd listening on %s", listener.Addr().String())
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

type envLookup func(string) string

func readEnv(key string) string {
	return os.Getenv(key)
}

func buildConfig(env envLookup) (httpapi.Config, func(), error) {
	config := httpapi.DefaultConfig()
	if value := env("MAVRYD_ADDR"); value != "" {
		config.Addr = value
	}
	config.Token = env("MAVRYD_TOKEN")

	cleanup := func() {}
	if path := env("MAVRYD_DB_PATH"); path != "" {
		db, err := sqlite.Open(path)
		if err != nil {
			return httpapi.Config{}, cleanup, err
		}
		hub := events.NewHub()
		config.EventHub = hub
		config.AgentService = agent.NewService(db.Agent, hub)
		config.WorkspaceService = workspace.NewService(db.Workspace)
		config.WorkbenchService = workbench.NewService(db.Workbench)
		config.TaskService = tasks.NewService(db.Tasks)
		config.TerminalService = terminal.NewService(db.Terminals)
		config.AppService = apps.NewService(apps.Config{Store: db.Apps})
		config.AppFactoryService = appfactory.NewService(appfactory.Config{AppService: config.AppService, Store: db.AppFactory})
		cleanup = func() {
			config.AppService.Shutdown(time.Now().UTC())
			config.TerminalService.Shutdown(time.Now().UTC())
			_ = db.Close()
		}
	}

	return config, cleanup, nil
}
