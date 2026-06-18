package response

import (
	"bazis_test_task/models"
	"net/http"
)

type HttpResponse interface {
	ErrorResponse(w http.ResponseWriter, r *http.Request, err *models.TransportError)
	WriteResponse(w http.ResponseWriter, r *http.Request, code int, resp any)
}
