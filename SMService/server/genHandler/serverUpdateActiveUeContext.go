package genHandler

import (
	SMSFServiceLogic "ViNGC/smsf/SMService/server/handler"
	"net/http"
)

func UpdateActiveUEContextAPI(w http.ResponseWriter, r *http.Request) {
	SMSFServiceLogic.UpdateActiveUEContextAPIServiceLogic(w, r)
}
