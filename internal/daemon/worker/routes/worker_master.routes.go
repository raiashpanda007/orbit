package worker_routes

import (
	"github.com/go-chi/chi/v5"
	"github.com/raiashpanda007/orbit/internal/daemon"
	worker_controller "github.com/raiashpanda007/orbit/internal/daemon/worker/controllers"
)

func WorkerMaster(daemonState *daemon.Daemon, discoverChan chan<- bool) chi.Router {
	router := chi.NewRouter()
	controller := worker_controller.MasterController(daemonState, discoverChan)

	router.Post("/master", controller.SaveMasterInfo)
	router.Post("/node", controller.SaveMasterInfo)
	router.Put("/update", controller.UpdateNode)
	router.Get("/worker/ping", controller.HealthCheck)
	router.Delete("/delete", controller.DeleteWorker)
	router.Patch("/kill", controller.KillWorker)
	return router
}
