package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"ViNGC/common/log"
	EventModels "ViNGC/common/rest/EventHandler/models"
	UdmSdmModels "ViNGC/common/rest/SDM/models"
	SMServiceModels "ViNGC/common/rest/SMService/models"
	SM "ViNGC/common/rest/Statistics/models"
	UdmUecmModels "ViNGC/common/rest/UECM/models"
	UeContextAdvServiceLogic "ViNGC/smsf/SMService/server/advHandler"
	"ViNGC/smsf/common"

	"github.com/gorilla/mux"
)

func ActivateUEContextAPIServiceLogic(resp http.ResponseWriter, req *http.Request) {
	log.Enter(log.FUNCTIONAL, nil, nil, "receiving request from AMF to SMSF  ActivateUEContextAPIServiceLogic*************")
	var (
		ptr            interface{}
		problemDetails SMServiceModels.ProblemDetails
		stats          SM.SmsfContextStatsOperations
		reqCtx         SMServiceModels.UeSmsContextData
	)

	if !(InLimit(resp)) {
		return
	}

	spanP, goCtxt := log.StartSpanFromHttpReq(context.Context(nil), req, "Producer: ActivateUEContext")
	defer log.FinishSpan(spanP)

	stats.Activate = make(map[string]int64)
	stats.HTTP = make(map[string]int64)
	stats.UdmIntf = make(map[string]int64)
	stats.UdsfIntf = make(map[string]int64)

	stats.Activate[string(SM.SmsfStatNameActivateTotal)] = 1

	vars := mux.Vars(req)
	supi := vars["supi"]

	valid, _ := Validate("Supi", supi)
	if !valid {
		log.Error(log.FUNCTIONAL, supi, nil, "invalid supi in URL : %+v", supi)
		PblmDetailWithoutCause(resp, "Invalid supi", http.StatusBadRequest)
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	log.Debug(log.FUNCTIONAL, supi, nil, "SUPI: %+v", supi)

	if err := json.NewDecoder(req.Body).Decode(&reqCtx); err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "failed decoding UeSmsContextData body : %+v", err)
		PblmDetailWithoutCause(resp, "Malformed request body", http.StatusBadRequest)
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	reqCtx.Supi = supi
	log.Debug(log.FUNCTIONAL, supi, nil, "UeSmsContextData received : %+v", reqCtx)

	if reqCtx.AccessType == "" {
		log.Error(log.FUNCTIONAL, supi, nil, "accessType missing in request : %+v", reqCtx)
		setProblemDetails(&problemDetails, "Mandatory IE 'accessType' is missing", mandatoryIeMissing, http.StatusBadRequest)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	if !reqCtx.AccessType.IsValid() {
		PblmDetailWithoutCause(resp, "Invalid accessType", http.StatusBadRequest)
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	if reqCtx.AmfId == "" {
		log.Error(log.FUNCTIONAL, supi, nil, "amfId missing in request : %+v", reqCtx)
		setProblemDetails(&problemDetails, "Mandatory IE 'amfId' is missing", mandatoryIeMissing, http.StatusBadRequest)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	clientUdsf := getUdsfClient()
	ueID := "SMSF:" + supi

	existingBody, queryErr := QueryUdsfData(goCtxt, resp, ueID, stats, clientUdsf)
	isCreate := queryErr != nil

	if !isCreate {
		var existing SMServiceModels.UeSmsContextData
		if tmp, mErr := json.Marshal(existingBody); mErr == nil {
			_ = json.Unmarshal(tmp, &existing)
		}
		log.Debug(log.FUNCTIONAL, supi, nil, "existing UDSF context for supi=%v : %+v", supi, existing)
	}

	stats.UdmIntf[string(SM.SmsfUdmIntfStatNameSdmTotal)] = 1
	sdmClient, err := selectUdmSdmClient(&goCtxt)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "NewClient() for UDM SDM failed: %v", err)
		PblmDetailWithoutCause(resp, "NewClient() failed", http.StatusExpectationFailed)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameSdmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	spanC1, goCtxt := log.StartSpanFromContext(goCtxt, "Consumer: GetSmsManagementSubscriptionData")
	defer log.FinishSpan(spanC1)

	sdmResp, err := sdmClient.GetSmsMngtData(goCtxt, nil, nil, nil, supi, nil, nil)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "Error received from UDM SDM GetSmsManagementSubscriptionData %v", err)
		respDesp := "Failed while calling UDM SDM client for GetSmsManagementSubscriptionData"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NfTypeUdm), string(EventModels.ServiceNamenudmSdm), respDesp)

		setProblemDetails(&problemDetails, "GetSmsManagementSubscriptionData did not return valid data for corresponding subscriber",
			usernotfound, http.StatusGatewayTimeout)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.HTTP[string(SM.SmsfHttpStatNameSdmTimeOut)] = 1
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameSdmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	switch sdmResp.StatusCode {
	default:
		log.Error(log.FUNCTIONAL, supi, nil, "GetSmsManagementSubscriptionData code resp from UDM SDM : %v", sdmResp.StatusCode)
		setProblemDetails(&problemDetails, "udm sdm client GetSmsManagementSubscriptionData fail", "", sdmResp.StatusCode)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameSdmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	case http.StatusNotFound:
		log.Error(log.FUNCTIONAL, supi, nil, "supi not found at UDM : %v", supi)
		setProblemDetails(&problemDetails, "Subscriber not found in UDM", usernotfound, http.StatusNotFound)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameSdmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	case http.StatusOK:
		smsSubData := sdmResp.Body.(UdmSdmModels.SmsManagementSubscriptionData)
		log.Debug(log.FUNCTIONAL, supi, nil, "GetSmsManagementSubscriptionData resp received from UDM SDM : %+v", smsSubData)
		if !smsSubData.MoSmsSubscribed && !smsSubData.MtSmsSubscribed {
			log.Error(log.FUNCTIONAL, supi, nil, "SMS not subscribed for supi : %v", supi)
			setProblemDetails(&problemDetails, "SMS service is not allowed for this subscriber",
				serviceNotAllowed, http.StatusForbidden)
			_ = ProblemDetailsResp(resp, problemDetails)
			stats.UdmIntf[string(SM.SmsfUdmIntfStatNameSdmSuccess)] = 1
			stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
			SmsfContextStats(&stats)
			return
		}
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameSdmSuccess)] = 1
	}

	stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmTotal)] = 1
	uecmClient, err := selectUdmUecmClient(&goCtxt)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "NewClient() for UDM UECM failed: %v", err)
		PblmDetailWithoutCause(resp, "NewClient() failed", http.StatusExpectationFailed)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	registrationPlmnID, err := smsfRegistrationPlmnID(reqCtx)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "Unable to determine PLMN for UDM registration: %v", err)
		PblmDetailWithoutCause(resp, "PLMN configuration unavailable", http.StatusInternalServerError)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	smsfRegistration := UdmUecmModels.SmsfRegistration{
		SmsfInstanceID: SmsfSelfInstanceId(),
		PlmnID:         registrationPlmnID,
	}

	spanC2, goCtxt := log.StartSpanFromContext(goCtxt, "Consumer: RegisterSmsf")
	defer log.FinishSpan(spanC2)

	uecmResp, err := registerSmsfWithUdm(goCtxt, uecmClient, supi, reqCtx.AccessType, smsfRegistration)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "Error received from UDM UECM RegisterSmsf %v", err)
		respDesp := "Failed while calling UDM UECM client for RegisterSmsf"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NfTypeUdm), string(EventModels.ServiceNamenudmUecm), respDesp)

		setProblemDetails(&problemDetails, "SMSF registration with UDM failed", "", http.StatusGatewayTimeout)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.HTTP[string(SM.SmsfHttpStatNameUecmTimeOut)] = 1
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	switch uecmResp.StatusCode {
	default:
		log.Error(log.FUNCTIONAL, supi, nil, "RegisterSmsf code resp from UDM UECM : %v", uecmResp.StatusCode)
		setProblemDetails(&problemDetails, "udm uecm client RegisterSmsf fail", "", uecmResp.StatusCode)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound,
		http.StatusInternalServerError, http.StatusServiceUnavailable:
		log.Error(log.FUNCTIONAL, supi, nil, "RegisterSmsf code resp from UDM UECM : %v", uecmResp.StatusCode)
		setProblemDetails(&problemDetails, "udm uecm client RegisterSmsf fail", "", uecmResp.StatusCode)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	case http.StatusOK, http.StatusCreated:
		log.Debug(log.FUNCTIONAL, supi, nil, "RegisterSmsf accepted by UDM UECM, statusCode=%v", uecmResp.StatusCode)
		stats.UdmIntf[string(SM.SmsfUdmIntfStatNameUecmSuccess)] = 1
	}

	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameStoreTotal)] = 1

	ctxJSON, err := json.Marshal(reqCtx)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "failed marshaling UeSmsContextData for UDSF store, supi=%v: %v", supi, err)
		setProblemDetails(&problemDetails, "failed to serialize UE context", systemfailure, http.StatusInternalServerError)
		_ = ProblemDetailsResp(resp, problemDetails)
		stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameStoreFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	_, storeErr := StoreUdsfData(goCtxt, resp, ueID, ctxJSON, stats, clientUdsf)
	if storeErr != nil {
		log.Error(log.FUNCTIONAL, ueID, nil, "failed while calling udsf client for StoreUdsfData, supi=%v: %v", supi, storeErr)
		stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameStoreFailed)] = 1
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameStoreSuccess)] = 1

	if isCreate {
		resp.Header().Set("Content-Type", "application/json; charset=UTF-8")
		resp.Header().Set("Location", fmt.Sprintf("%s/nsmsf-sms/v2/ue-contexts/%s", apiRoot(req), supi))
		resp.WriteHeader(http.StatusCreated)
		_, err = resp.Write(ctxJSON)
	} else {
		resp.WriteHeader(http.StatusNoContent)
	}
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "failed to write UeSmsContextData response as json in ActivateUEContextAPIServiceLogic : %v", err)
		stats.Activate[string(SM.SmsfStatNameActivateFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	stats.Activate[string(SM.SmsfStatNameActivateSuccess)] = 1
	SmsfContextStats(&stats)
	log.Debug(log.FUNCTIONAL, supi, nil, "Response sent for ActivateUEContext : %+v", resp)

	UeContextAdvServiceLogic.ActivateUEContextAPIAdvServiceLogic(resp, req, ptr)
}
