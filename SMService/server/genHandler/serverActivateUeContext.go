package genHandler

import (
	SMSFServiceLogic "ViNGC/smsf/SMService/server/handler"
	"net/http"
)

func ActivateUEContextAPI(w http.ResponseWriter, r *http.Request) {
	SMSFServiceLogic.ActivateUEContextAPIServiceLogic(w, r)
}
