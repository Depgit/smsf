package genHandler

import (
	SMSFServiceLogic "ViNGC/smsf/SMService/server/handler"
	"net/http"
)

func DeactivateUEContextAPI(w http.ResponseWriter, r *http.Request) {
	SMSFServiceLogic.DeactivateUEContextAPIServiceLogic(w, r)
}
