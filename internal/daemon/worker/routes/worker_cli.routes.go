package worker_routes

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/raiashpanda007/orbit/internal/daemon"
	worker_controller "github.com/raiashpanda007/orbit/internal/daemon/worker/controllers"
)

// WorkerCli is the router behind ~/.orbit/worker.sock, for the orbit CLI on this machine.
func WorkerCli(daemonState *daemon.Daemon) chi.Router {
	router := chi.NewRouter()
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)
	controller := worker_controller.InitWorkerCLIController(*daemonState)

	router.Get("/node", controller.GetWorker)
	router.Put("/node", controller.UpdateWorker)
	router.Delete("/node", controller.DeleteWorker)
	router.Post("/node/kill", controller.KillWorker)
	router.Post("/node/shutdown", controller.ShutDownWorker)
	return router
}
