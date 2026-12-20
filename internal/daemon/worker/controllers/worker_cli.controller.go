package worker_controller

import "net/http"

type WorkerControllerInterface interface {
	UpdateWorker(res http.ResponseWriter, req *http.Request)
	KillWorker(res http.ResponseWriter, req *http.Request)   // THIS ONE WILL KILL ALL PROCESSES ON THIS NODE
	DeleteWorker(res http.ResponseWriter, req *http.Request) // THIS ONE KILLS AS WELL AS DELETE IT SELF FROM THE MASTER
	ShutDownWorker(res http.ResponseWriter, req *http.Request)
}
