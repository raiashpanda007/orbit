package master_routes

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/raiashpanda007/orbit/internal/daemon"
	master_controllers "github.com/raiashpanda007/orbit/internal/daemon/master/controllers"
)

func setNewChiRouter() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	return r
}
func MasterWorkerRouter(daemonState *daemon.Daemon) chi.Router {
	ctrl := master_controllers.StartMasterWorkerController(daemonState)
	router := setNewChiRouter()

	router.Post("/node", ctrl.SaveNode)
	router.Put("/node", ctrl.UpdateNode)
	router.Get("/master/ping", ctrl.PingMaster)
	router.Get("/master", ctrl.GetMasterInfo)

	return router
}

func MasterCliRouter(daemonState *daemon.Daemon) chi.Router {
	ctrl := master_controllers.InitMasterCLIController(daemonState)

	router := setNewChiRouter()
	router.Get("/master", ctrl.GetMasterInfo)
	router.Get("/nodes", ctrl.GetNode)
	router.Get("/nodes/{nodeID}", ctrl.GetNode)
	router.Put("/nodes/{nodeID}", ctrl.UpdateNode)
	router.Post("/nodes/", ctrl.DiscoverNodes)
	router.Delete("/nodes/{nodeID}", ctrl.DeleteNode)
	router.Post("/nodes/{nodeID}/kill", ctrl.KillNode)
	return router
}
