package genHandler

import (
	SMSFServiceLogic "ViNGC/smsf/SMService/server/handler"
	"net/http"
)

func UplinkSMSAPI(w http.ResponseWriter, r *http.Request) {
	SMSFServiceLogic.UplinkSMSAPIServiceLogic(w, r)
}
