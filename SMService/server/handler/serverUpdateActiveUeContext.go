package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"ViNGC/common/log"
	SMServiceModels "ViNGC/common/rest/SMService/models"
	SM "ViNGC/common/rest/Statistics/models"
	UeContextAdvServiceLogic "ViNGC/smsf/SMService/server/advHandler"

	"github.com/gorilla/mux"
)

func UpdateActiveUEContextAPIServiceLogic(resp http.ResponseWriter, req *http.Request) {
	log.Enter(log.FUNCTIONAL, nil, nil, "UpdateActiveUEContextAPIServiceLogic")
	var (
		ptr            interface{}
		problemDetails SMServiceModels.ProblemDetails
		stats          SM.SmsfContextStatsOperations
	)

	if !(InLimit(resp)) {
		return
	}

	spanP, goCtxt := log.StartSpanFromHttpReq(context.Context(nil), req, "Producer: UpdateActiveUEContext")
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
		log.Error(log.FUNCTIONAL, supi, nil, "UE context not found in UDSF for PATCH supi=%v", supi)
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

	ct := req.Header.Get("Content-Type")
	if ct != "application/json-patch+json" {
		log.Error(log.FUNCTIONAL, supi, nil, "PATCH request with wrong Content-Type: %v", ct)
		PblmDetailWithoutCause(resp, "Content-Type must be application/json-patch+json", http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	var patchOps []SMServiceModels.PatchItem
	if err := json.NewDecoder(req.Body).Decode(&patchOps); err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "failed decoding JSON Patch body: %v", err)
		PblmDetailWithoutCause(resp, "Malformed JSON Patch body", http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}
	log.Debug(log.FUNCTIONAL, supi, nil, "PATCH ops received: %+v", patchOps)

	for _, op := range patchOps {
		if op.Path == "/supi" {
			log.Error(log.FUNCTIONAL, supi, nil, "PATCH attempted to modify immutable field supi")
			setProblemDetails(&problemDetails, "Attribute 'supi' is not allowed to be modified",
				modificationNotAllowed, http.StatusForbidden)
			_ = ProblemDetailsResp(resp, problemDetails)
			SmsfContextStats(&stats)
			return
		}
	}

	updatedCtx := existingCtx
	for _, op := range patchOps {
		switch op.Path {
		case "/ueTimeZone":
			if op.Op.String != nil && *op.Op.String == "replace" {
				if val, ok := op.Value.(string); ok {
					updatedCtx.UeTimeZone = &val
				}
			}
		case "/accessType":
			if op.Op.String != nil && *op.Op.String == "replace" {
				if val, ok := op.Value.(string); ok {
					accessType := SMServiceModels.AccessType(val)
					if !accessType.IsValid() {
						PblmDetailWithoutCause(resp, "Invalid accessType", http.StatusBadRequest)
						SmsfContextStats(&stats)
						return
					}
					updatedCtx.AccessType = accessType
				}
			}
		default:
			log.Debug(log.FUNCTIONAL, supi, nil, "PATCH op on path %v (applied as best-effort)", op.Path)
		}
	}

	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameStoreTotal)] = 1
	updatedJSON, err := json.Marshal(updatedCtx)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "failed marshaling updated context for UDSF: %v", err)
		PblmDetailCause(resp, "failed to serialize updated UE context", systemfailure, http.StatusInternalServerError)
		stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameStoreFailed)] = 1
		SmsfContextStats(&stats)
		return
	}

	_, storeErr := StoreUdsfData(goCtxt, resp, ueID, updatedJSON, stats, clientUdsf)
	if storeErr != nil {
		log.Error(log.FUNCTIONAL, ueID, nil, "UDSF store failed for PATCH supi=%v: %v", supi, storeErr)
		stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameStoreFailed)] = 1
		SmsfContextStats(&stats)
		return
	}
	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameStoreSuccess)] = 1

	resp.WriteHeader(http.StatusNoContent)
	log.Debug(log.FUNCTIONAL, supi, nil, "PATCH UE context completed for supi=%v", supi)
	SmsfContextStats(&stats)

	UeContextAdvServiceLogic.UpdateActiveUEContextAPIAdvServiceLogic(resp, req, ptr)
}
