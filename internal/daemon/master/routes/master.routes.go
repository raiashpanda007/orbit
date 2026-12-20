package master_routes

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	master_controllers "github.com/raiashpanda007/orbit/internal/daemon/master/controllers"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

func setNewChiRouter() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	return r
}
func MasterWorkerRouter(store *types.STORE, sysError *system_error.SystemError, log *slog.Logger) chi.Router {
	ctrl := master_controllers.StartMasterWorkerController(store, sysError, log)
	router := setNewChiRouter()

	router.Post("/node", ctrl.SaveNode)
	router.Put("/node", ctrl.UpdateNode)
	router.Get("/master/ping", ctrl.PingMaster)
	router.Get("/master", ctrl.GetMasterInfo)

	return router
}

func MasterCliWorkerRouter(store *types.STORE, sysError *system_error.SystemError, log *slog.Logger) chi.Router {
	ctrl := master_controllers.InitMasterCLIController(store, sysError, log, context.Background())

	router := setNewChiRouter()
	router.Get("/master", ctrl.GetMasterInfo)
	router.Get("/nodes", ctrl.GetNode)
	router.Get("/nodes/{nodeID}", ctrl.GetNode)
	router.Put("/nodes/{nodeID}", ctrl.UpdateNode)
	router.Post("/nodes/", ctrl.DiscoverNodes)
	router.Delete("nodes/{nodeID}", ctrl.DeleteNode)
	return router
}
