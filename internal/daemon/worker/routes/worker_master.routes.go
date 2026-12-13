package worker_routes

import (
	"log/slog"

	"github.com/go-chi/chi/v5"
	worker_master_controller "github.com/raiashpanda007/orbit/internal/daemon/worker/controllers"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

func WorkerMaster(store *types.STORE, log *slog.Logger, sysError *system_error.SystemError, discoverChan chan<- bool) chi.Router {
	router := chi.NewRouter()
	controller := worker_master_controller.MasterController(store, log, sysError, discoverChan)

	router.Post("/master", controller.SaveMasterInfo)
	router.Post("/node", controller.SaveMasterInfo)
	router.Put("/update", controller.UpdateNode)
	router.Get("/worker/ping", controller.HealthCheck)
	return router
}
