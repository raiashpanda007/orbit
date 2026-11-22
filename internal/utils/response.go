package utils

import (
	"encoding/json"
	"net/http"

	"github.com/raiashpanda007/orbit/internal/types"
)

func WriteJSON(res http.ResponseWriter, status int, body any) error {
	res.Header().Set("Content-Type", "application/json; charset=utf-8")
	res.WriteHeader(status)
	return json.NewEncoder(res).Encode(body)
}

func SendSuccess(res http.ResponseWriter, status int, message string, data any) error {
	return WriteJSON(res, status, types.RESPONSE{Success: true, Message: message, Data: data})
}

func SendError(res http.ResponseWriter, status int, message string, err error) error {
	body := types.RESPONSE{Success: false, Message: message}
	if err != nil {
		body.Error = err.Error()
	}
	return WriteJSON(res, status, body)
}
