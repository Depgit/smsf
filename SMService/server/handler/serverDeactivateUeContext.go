package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"ViNGC/common/log"
	EventModels "ViNGC/common/rest/EventHandler/models"
	SMServiceModels "ViNGC/common/rest/SMService/models"
	SM "ViNGC/common/rest/Statistics/models"
	UeContextAdvServiceLogic "ViNGC/smsf/SMService/server/advHandler"
	"ViNGC/smsf/common"

	"github.com/gorilla/mux"
)

func DeactivateUEContextAPIServiceLogic(resp http.ResponseWriter, req *http.Request) {
	log.Enter(log.FUNCTIONAL, nil, nil, "DeactivateUEContextAPIServiceLogic")
	var (
		ptr            interface{}
		problemDetails SMServiceModels.ProblemDetails
		stats          SM.SmsfContextStatsOperations
	)

	if !(InLimit(resp)) {
		return
	}

	spanP, goCtxt := log.StartSpanFromHttpReq(context.Context(nil), req, "Producer: DeactivateUEContext")
	defer log.FinishSpan(spanP)

	stats.Activate = make(map[string]int64)
	stats.HTTP = make(map[string]int64)
	stats.UdmIntf = make(map[string]int64)
	stats.UdsfIntf = make(map[string]int64)

	vars := mux.Vars(req)
	supi := vars["supi"]

	valid, _ := Validate("Supi", supi)
	if !valid {
		log.Error(log.FUNCTIONAL, supi, nil, "invalid supi in URL : %+v", supi)
		PblmDetailWithoutCause(resp, "Invalid supi", http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	clientUdsf := getUdsfClient()
	ueID := "SMSF:" + supi

	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameQueryTotal)] = 1
	existingBody, queryErr := QueryUdsfData(goCtxt, resp, ueID, stats, clientUdsf)
	if queryErr != nil {

		log.Error(log.FUNCTIONAL, supi, nil, "UE context not found in UDSF for supi=%v", supi)
		setProblemDetails(&problemDetails, "No UE Context for SMS exists for this SUPI", contextnotfound, http.StatusNotFound)
		_ = ProblemDetailsResp(resp, problemDetails)
		SmsfContextStats(&stats)
		return
	}
	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameQuerySuccess)] = 1

	var existingCtx SMServiceModels.UeSmsContextData
	if tmp, mErr := json.Marshal(existingBody); mErr == nil {
		_ = json.Unmarshal(tmp, &existingCtx)
	}
	log.Debug(log.FUNCTIONAL, supi, nil, "existing context for Deactivate supi=%v : %+v", supi, existingCtx)

	if !existingCtx.AccessType.IsValid() {
		log.Error(log.FUNCTIONAL, supi, nil, "Invalid accessType in stored UE context: %q", existingCtx.AccessType)
		PblmDetailWithoutCause(resp, "Invalid accessType in stored UE context", http.StatusInternalServerError)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmTotal)] = 1
	uecmClient, err := selectUdmUecmClient(&goCtxt)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "NewClient() for UDM UECM failed in Deactivate: %v", err)
		PblmDetailWithoutCause(resp, "NewClient() failed", http.StatusExpectationFailed)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	spanC, goCtxt := log.StartSpanFromContext(goCtxt, "Consumer: DeregisterSmsf")
	defer log.FinishSpan(spanC)

	uecmResp, err := deregisterSmsfWithUdm(goCtxt, uecmClient, supi, existingCtx.AccessType)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "Error from UDM UECM DeregisterSmsf: %v", err)
		respDesp := "Failed while calling UDM UECM client for DeregisterSmsf"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NfTypeUdm),
			string(EventModels.ServiceNamenudmUecm), respDesp)
		setProblemDetails(&problemDetails, "SMSF deregistration with UDM failed", "", http.StatusGatewayTimeout)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	if uecmResp.StatusCode != http.StatusNoContent {
		log.Error(log.FUNCTIONAL, supi, nil, "DeregisterSmsf returned unexpected status from UDM UECM: %v", uecmResp.StatusCode)
		setProblemDetails(&problemDetails, "UDM UECM DeregisterSmsf failed", "", uecmResp.StatusCode)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	log.Debug(log.FUNCTIONAL, supi, nil, "DeregisterSmsf UDM UECM resp status=%v", uecmResp.StatusCode)
	stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmSuccess)] = 1

	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameDeleteTotal)] = 1
	delErr := DeleteUdsfData(goCtxt, resp, ueID, stats, clientUdsf)
	if delErr != nil {
		log.Error(log.FUNCTIONAL, ueID, nil, "UDSF delete failed for supi=%v: %v", supi, delErr)
		stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameDeleteFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameDeleteSuccess)] = 1

	resp.WriteHeader(http.StatusNoContent)
	log.Debug(log.FUNCTIONAL, supi, nil, "Deactivate UE context completed for supi=%v", supi)
	SmsfContextStats(&stats)

	UeContextAdvServiceLogic.DeactivateUEContextAPIAdvServiceLogic(resp, req, ptr)
}
