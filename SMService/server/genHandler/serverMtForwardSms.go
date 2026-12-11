package genHandler

import (
	SMSFServiceLogic "ViNGC/smsf/SMService/server/handler"
	"net/http"
)

func MtForwardSmsAPI(w http.ResponseWriter, r *http.Request) {
	SMSFServiceLogic.MtForwardSmsAPIServiceLogic(w, r)
}
