package handler

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"ViNGC/common/log"
	SMServiceModels "ViNGC/common/rest/SMService/models"
	SM "ViNGC/common/rest/Statistics/models"
	UeContextAdvServiceLogic "ViNGC/smsf/SMService/server/advHandler"

	"github.com/gorilla/mux"
)

func UplinkSMSAPIServiceLogic(resp http.ResponseWriter, req *http.Request) {
	log.Enter(log.FUNCTIONAL, nil, nil, "UplinkSMSAPIServiceLogic")
	var (
		ptr            interface{}
		problemDetails SMServiceModels.ProblemDetails
		stats          SM.SmsfContextStatsOperations
	)
	if !(InLimit(resp)) {
		return
	}

	spanP, goCtxt := log.StartSpanFromHttpReq(context.Context(nil), req, "Producer: UplinkSMS")
	defer log.FinishSpan(spanP)

	stats.Activate = make(map[string]int64)
	stats.HTTP = make(map[string]int64)
	stats.UdmIntf = make(map[string]int64)
	stats.UdsfIntf = make(map[string]int64)

	vars := mux.Vars(req)
	supi := vars["supi"]

	valid, _ := Validate("Supi", supi)
	if !valid {
		log.Error(log.FUNCTIONAL, supi, nil, "invalid supi in UplinkSMS URL : %+v", supi)
		PblmDetailWithoutCause(resp, "Invalid supi", http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameQueryTotal)] = 1
	clientUdsf := getUdsfClient()
	ueID := "SMSF:" + supi
	_, queryErr := QueryUdsfData(goCtxt, resp, ueID, stats, clientUdsf)
	if queryErr != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "UE context not found for UplinkSMS supi=%v", supi)
		setProblemDetails(&problemDetails, "No active UE Context for SMS for this SUPI — Activate must be called first",
			contextnotfound, http.StatusNotFound)
		_ = ProblemDetailsResp(resp, problemDetails)
		SmsfContextStats(&stats)
		return
	}
	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameQuerySuccess)] = 1

	ct := req.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
		log.Error(log.FUNCTIONAL, supi, nil, "UplinkSMS: bad Content-Type=%v", ct)
		PblmDetailCause(resp, "Expected multipart/related Content-Type", smsPayloadMissing, http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	boundary := params["boundary"]
	mr := multipart.NewReader(req.Body, boundary)

	var smsRecordData SMServiceModels.SmsRecordData
	var binaryPayload []byte
	var binaryContentID string
	jsonParsed := false
	binaryParsed := false

	for {
		part, partErr := mr.NextPart()
		if partErr == io.EOF {
			break
		}
		if partErr != nil {
			log.Error(log.FUNCTIONAL, supi, nil, "UplinkSMS: error reading multipart: %v", partErr)
			PblmDetailCause(resp, "Failed to parse multipart body", smsPayloadError, http.StatusBadRequest)
			SmsfContextStats(&stats)
			return
		}

		partCT := part.Header.Get("Content-Type")
		if strings.Contains(partCT, "application/json") && !jsonParsed {
			if decErr := json.NewDecoder(part).Decode(&smsRecordData); decErr != nil {
				log.Error(log.FUNCTIONAL, supi, nil, "UplinkSMS: failed decoding SmsRecordData: %v", decErr)
				PblmDetailCause(resp, "Malformed SmsRecordData JSON part", smsPayloadError, http.StatusBadRequest)
				SmsfContextStats(&stats)
				return
			}
			jsonParsed = true
		} else if strings.Contains(partCT, "application/vnd.3gpp.sms") && !binaryParsed {
			binaryPayload, err = io.ReadAll(part)
			if err != nil {
				log.Error(log.FUNCTIONAL, supi, nil, "UplinkSMS: failed reading binary SMS payload: %v", err)
				PblmDetailCause(resp, "Failed to read binary SMS payload", smsPayloadError, http.StatusBadRequest)
				SmsfContextStats(&stats)
				return
			}
			binaryContentID = normalizeContentID(part.Header.Get("Content-ID"))
			binaryParsed = true
		}
	}

	if !jsonParsed || len(smsRecordData.SmsRecordId) == 0 {
		log.Error(log.FUNCTIONAL, supi, nil, "UplinkSMS: SmsRecordData JSON part missing or empty smsRecordId")
		PblmDetailCause(resp, "SmsRecordData JSON part missing", smsPayloadMissing, http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	if !binaryParsed || len(binaryPayload) == 0 {
		log.Error(log.FUNCTIONAL, supi, nil, "UplinkSMS: binary SMS PDU payload missing for supi=%v", supi)
		setProblemDetails(&problemDetails,
			"Binary body part referenced by smsPayload.contentId was not found in the multipart message",
			smsPayloadMissing, http.StatusBadRequest)
		_ = ProblemDetailsResp(resp, problemDetails)
		SmsfContextStats(&stats)
		return
	}
	if normalizeContentID(smsRecordData.SmsPayload.ContentId) == "" ||
		normalizeContentID(smsRecordData.SmsPayload.ContentId) != binaryContentID {
		PblmDetailCause(resp, "SmsRecordData smsPayload contentId does not match the binary part",
			smsPayloadError, http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	log.Debug(log.FUNCTIONAL, supi, nil,
		"UplinkSMS received: smsRecordId=%v payloadLen=%v", smsRecordData.SmsRecordId, len(binaryPayload))

	deliveryData := SMServiceModels.SmsRecordDeliveryData{
		SmsRecordId:    smsRecordData.SmsRecordId,
		DeliveryStatus: SMServiceModels.SMS_DELIVERY_SMSF_ACCEPTED,
	}
	respJSON, err := json.Marshal(deliveryData)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "UplinkSMS: failed marshaling SmsRecordDeliveryData: %v", err)
		PblmDetailCause(resp, "failed to serialize delivery data", systemfailure, http.StatusInternalServerError)
		SmsfContextStats(&stats)
		return
	}

	resp.Header().Set("Content-Type", "application/json; charset=UTF-8")
	resp.WriteHeader(http.StatusOK)
	_, _ = resp.Write(respJSON)

	log.Debug(log.FUNCTIONAL, supi, nil, "UplinkSMS completed for supi=%v", supi)
	SmsfContextStats(&stats)

	UeContextAdvServiceLogic.UplinkSMSAPIAdvServiceLogic(resp, req, ptr)
}
