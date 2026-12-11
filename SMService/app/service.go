package main

import (
	"ViNGC/common/dbdriver"
	svcops "ViNGC/common/svcops"
	smsfhttp "ViNGC/smsf/SMService/plugin/http"
	UeContextService "ViNGC/smsf/SMService/server/genHandler"
	"net/http"
	"net/http/httptest"
	"strings"
)

type Routes []Route

func NFHealthCheckHandler(resp http.ResponseWriter, req *http.Request) {
	resp.WriteHeader(http.StatusOK)
}

func IsOAuth2VlddReqd(req *http.Request) bool {
	switch req.RequestURI {
	case "/health":
		fallthrough
	case "/nsmsf-sms/v2/TimerExpiry":
		fallthrough
	case svcops.SvcCommonRestartURI:
		return false
	}
	return true
}

func HandleOAuth2Stats(req *http.Request) {
	return
}

var oamRoutes = Routes{
	{
		"NFHeartBeatHandler",
		strings.ToUpper("GET"),
		"/health",
		NFHealthCheckHandler,
	},
}

var sbiRoutes = Routes{
	{
		"ActivateUEContextAPI",
		strings.ToUpper("Put"),
		"/nsmsf-sms/v2/ue-contexts/{supi}",
		UeContextService.ActivateUEContextAPI,
	},

	{
		"UpdateActiveUEContextAPI",
		strings.ToUpper("Patch"),
		"/nsmsf-sms/v2/ue-contexts/{supi}",
		UeContextService.UpdateActiveUEContextAPI,
	},

	{
		"DeactivateUEContextAPI",
		strings.ToUpper("Delete"),
		"/nsmsf-sms/v2/ue-contexts/{supi}",
		UeContextService.DeactivateUEContextAPI,
	},

	{
		"UplinkSMSAPI",
		strings.ToUpper("Post"),
		"/nsmsf-sms/v2/ue-contexts/{supi}/sendsms",
		UeContextService.UplinkSMSAPI,
	},

	{
		"MtForwardSmsAPI",
		strings.ToUpper("Post"),
		"/nsmsf-sms/v2/ue-contexts/{supi}/send-mt-sms",
		UeContextService.MtForwardSmsAPI,
	},
}

func DefaultResponsePlugin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, req)

		for param, value := range rec.Header() {
			resp.Header()[param] = value
		}
		resp.WriteHeader(rec.Result().StatusCode)
		smsfhttp.DefaultRespPlugin(resp, req)
		resp.Write(rec.Body.Bytes())
	})
}

func CustomResponsePlugin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, req)
		for param, value := range rec.Header() {
			resp.Header()[param] = value
		}
		resp.WriteHeader(rec.Result().StatusCode)
		smsfhttp.CustomRespPlugin(resp, req)
		resp.Write(rec.Body.Bytes())
	})
}

func DefaultRequestPlugin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		smsfhttp.DefaultReqPlugin(resp, req)
		next.ServeHTTP(resp, req)
	})
}

func CustomRequestPlugin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		smsfhttp.CustomReqPlugin(resp, req)
		next.ServeHTTP(resp, req)
	})
}

func RequestLogger(next http.Handler, routeName string) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		defer dbdriver.CheckAndRecover()
		smsfhttp.RequestLogging(resp, req, routeName)
		next.ServeHTTP(resp, req)
	})
}

func ResponseLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, req)
		for param, value := range rec.Header() {
			resp.Header()[param] = value
		}
		resp.WriteHeader(rec.Result().StatusCode)
		smsfhttp.ResponseLogging(resp, req, rec.Result().StatusCode)
		resp.Write(rec.Body.Bytes())
	})
}
