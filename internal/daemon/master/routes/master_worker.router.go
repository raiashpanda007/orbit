package master_routes

import (
	"log/slog"

	"github.com/go-chi/chi/v5"
	master_controllers "github.com/raiashpanda007/orbit/internal/daemon/master/controllers"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

func MasterWorkerRouter(store *types.STORE, sysError *system_error.SystemError, log *slog.Logger) chi.Router {
	ctrl := master_controllers.StartMasterWorkerController(store, sysError, log)
	router := chi.NewRouter()

	router.Post("/node", ctrl.SaveNode)
	router.Put("/node", ctrl.UpdateNode)
	router.Get("/health-check", ctrl.PingMaster)
	router.Get("/master", ctrl.GetMasterInfo)

	return router
}
