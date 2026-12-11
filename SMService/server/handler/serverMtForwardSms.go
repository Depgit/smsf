package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"

	"ViNGC/common/log"
	SMServiceModels "ViNGC/common/rest/SMService/models"
	SM "ViNGC/common/rest/Statistics/models"
	UeContextAdvServiceLogic "ViNGC/smsf/SMService/server/advHandler"

	"github.com/gorilla/mux"
)

func MtForwardSmsAPIServiceLogic(resp http.ResponseWriter, req *http.Request) {
	log.Enter(log.FUNCTIONAL, nil, nil, "MtForwardSmsAPIServiceLogic")
	var (
		ptr            interface{}
		problemDetails SMServiceModels.ProblemDetails
		stats          SM.SmsfContextStatsOperations
	)

	if !(InLimit(resp)) {
		return
	}

	spanP, goCtxt := log.StartSpanFromHttpReq(context.Context(nil), req, "Producer: MtForwardSms")
	defer log.FinishSpan(spanP)

	stats.Activate = make(map[string]int64)
	stats.HTTP = make(map[string]int64)
	stats.UdmIntf = make(map[string]int64)
	stats.UdsfIntf = make(map[string]int64)

	vars := mux.Vars(req)
	supi := vars["supi"]

	valid, _ := Validate("Supi", supi)
	if !valid {
		log.Error(log.FUNCTIONAL, supi, nil, "invalid supi in MtForwardSms URL : %+v", supi)
		PblmDetailWithoutCause(resp, "Invalid supi", http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	stats.UdsfIntf[string(SM.SmsfUdsfIntfStatNameQueryTotal)] = 1
	clientUdsf := getUdsfClient()
	ueID := "SMSF:" + supi
	_, queryErr := QueryUdsfData(goCtxt, resp, ueID, stats, clientUdsf)
	if queryErr != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "UE context not found for MtForwardSms supi=%v", supi)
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
		log.Error(log.FUNCTIONAL, supi, nil, "MtForwardSms: bad Content-Type=%v", ct)
		PblmDetailCause(resp, "Expected multipart/related Content-Type", smsPayloadMissing, http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	boundary := params["boundary"]
	mr := multipart.NewReader(req.Body, boundary)

	var smsData SMServiceModels.SmsData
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
			log.Error(log.FUNCTIONAL, supi, nil, "MtForwardSms: error reading multipart: %v", partErr)
			PblmDetailCause(resp, "Failed to parse multipart body", smsPayloadError, http.StatusBadRequest)
			SmsfContextStats(&stats)
			return
		}

		partCT := part.Header.Get("Content-Type")
		if strings.Contains(partCT, "application/json") && !jsonParsed {
			if decErr := json.NewDecoder(part).Decode(&smsData); decErr != nil {
				log.Error(log.FUNCTIONAL, supi, nil, "MtForwardSms: failed decoding SmsData: %v", decErr)
				PblmDetailCause(resp, "Malformed SmsData JSON part", smsPayloadError, http.StatusBadRequest)
				SmsfContextStats(&stats)
				return
			}
			jsonParsed = true
		} else if strings.Contains(partCT, "application/vnd.3gpp.sms") && !binaryParsed {
			binaryPayload, err = io.ReadAll(part)
			if err != nil {
				log.Error(log.FUNCTIONAL, supi, nil, "MtForwardSms: failed reading binary SMS payload: %v", err)
				PblmDetailCause(resp, "Failed to read binary SMS payload", smsPayloadError, http.StatusBadRequest)
				SmsfContextStats(&stats)
				return
			}
			binaryContentID = normalizeContentID(part.Header.Get("Content-ID"))
			binaryParsed = true
		}
	}

	if !jsonParsed {
		log.Error(log.FUNCTIONAL, supi, nil, "MtForwardSms: SmsData JSON part missing")
		PblmDetailCause(resp, "SmsData JSON part missing", smsPayloadMissing, http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	if !binaryParsed || len(binaryPayload) == 0 {
		log.Error(log.FUNCTIONAL, supi, nil, "MtForwardSms: binary SMS PDU payload missing for supi=%v", supi)
		setProblemDetails(&problemDetails,
			"Binary body part referenced by smsPayload.contentId was not found in the multipart message",
			smsPayloadMissing, http.StatusBadRequest)
		_ = ProblemDetailsResp(resp, problemDetails)
		SmsfContextStats(&stats)
		return
	}
	if normalizeContentID(smsData.SmsPayload.ContentId) == "" ||
		normalizeContentID(smsData.SmsPayload.ContentId) != binaryContentID {
		PblmDetailCause(resp, "SmsData smsPayload contentId does not match the binary part",
			smsPayloadError, http.StatusBadRequest)
		SmsfContextStats(&stats)
		return
	}

	log.Debug(log.FUNCTIONAL, supi, nil,
		"MtForwardSms received: contentId=%v payloadLen=%v", smsData.SmsPayload.ContentId, len(binaryPayload))

	const deliveryReportContentID = "smsf-delivery-report"
	deliveryData := SMServiceModels.SmsDeliveryData{
		SmsPayload: SMServiceModels.RefToBinaryData{ContentId: deliveryReportContentID},
	}
	deliveryJSON, err := json.Marshal(deliveryData)
	if err != nil {
		log.Error(log.FUNCTIONAL, supi, nil, "MtForwardSms: failed marshaling SmsDeliveryData: %v", err)
		PblmDetailCause(resp, "failed to serialize delivery data", systemfailure, http.StatusInternalServerError)
		SmsfContextStats(&stats)
		return
	}

	var buf bytes.Buffer
	respBoundary := "----SmsfMtSmsBoundary"
	mw := multipart.NewWriter(&buf)
	_ = mw.SetBoundary(respBoundary)

	jsonHeader := make(textproto.MIMEHeader)
	jsonHeader.Set("Content-Type", "application/json")
	jsonPart, _ := mw.CreatePart(jsonHeader)
	_, _ = jsonPart.Write(deliveryJSON)
	binaryHeader := make(textproto.MIMEHeader)
	binaryHeader.Set("Content-Type", "application/vnd.3gpp.sms")
	binaryHeader.Set("Content-ID", "<"+deliveryReportContentID+">")
	binaryPart, _ := mw.CreatePart(binaryHeader)
	// No UE delivery backend is connected yet; echo the request PDU as a contract-shaped placeholder.
	_, _ = binaryPart.Write(binaryPayload)
	_ = mw.Close()

	resp.Header().Set("Content-Type",
		fmt.Sprintf("multipart/related; boundary=%s; type=\"application/json\"", respBoundary))
	resp.WriteHeader(http.StatusOK)
	_, _ = resp.Write(buf.Bytes())

	log.Debug(log.FUNCTIONAL, supi, nil, "MtForwardSms completed for supi=%v", supi)
	SmsfContextStats(&stats)

	UeContextAdvServiceLogic.MtForwardSmsAPIAdvServiceLogic(resp, req, ptr)
}
