package ueauthenticationhttp

import (
	"net/http"
	"net/http/httputil"

	"ViNGC/common/log"
)

func RequestLogging(resp http.ResponseWriter, req *http.Request, routeName string) {
	log.Debug(log.CONFIGURATIONAL, 0, 0, "HTTP Request:: Method:%+v RouteName:%+v ClientIPAddr:%+v RequestURI:%+v", req.Method, routeName, req.RemoteAddr, req.RequestURI)

	for param, value := range req.URL.Query() {
		log.Debug(log.CONFIGURATIONAL, 0, 0, "Param:%v Value:%v", param, value)
	}

	requestDump, err := httputil.DumpRequest(req, true)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, 0, 0, "Error:%+v", err.Error)
	} else {
		log.Debug(log.CONFIGURATIONAL, 0, 0, "****REQUEST****")
		log.Debug(log.CONFIGURATIONAL, 0, 0, "%+v", string(requestDump))
	}

}
