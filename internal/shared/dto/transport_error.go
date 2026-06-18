package dto

import (
	transperr "bazis_test_task/internal/shared/transport_error"
	"bazis_test_task/models"
	"bazis_test_task/pkg/pointer"

	"github.com/go-openapi/strfmt"
)

func TransportErrorToModel(m transperr.TransportError) *models.TransportError {
	return &models.TransportError{
		Error:         m.Error(),
		Code:          pointer.P(int32(m.GetCode())),
		Message:       m.GetMessage(),
		Details:       m.GetDetails(),
		TransactionID: strfmt.UUID(m.GetTransactionID().String()),
	}
}
