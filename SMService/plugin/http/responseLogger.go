package ueauthenticationhttp

import (
	"net/http"

	"ViNGC/common/log"
)

func ResponseLogging(resp http.ResponseWriter, req *http.Request, statusCode int) {
	log.Debug(log.CONFIGURATIONAL, 0, 0, "HTTP Response:: StatusCode:%+v", statusCode)

}
