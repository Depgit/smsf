package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"ViNGC/common/log"
	EventModels "ViNGC/common/rest/EventHandler/models"
	SM "ViNGC/common/rest/Statistics/models"
	udsfCli "ViNGC/common/rest/UDSF/client"
	udsfModels "ViNGC/common/rest/UDSF/models"
	"ViNGC/smsf/common"
)

func QueryUdsfData(goCtxt context.Context, resp http.ResponseWriter, key string, stats SM.SmsfContextStatsOperations,
	cli *udsfCli.Client) (respBody interface{}, err error) {
	lockduration := "0"

	spanC, goCtxt := log.StartSpanFromContext(goCtxt, "Consumer: QueryNfDataItems")
	defer log.FinishSpan(spanC)

	headerParam := make(map[string][]string, 0)

	response, err := cli.QueryNfDataItems(goCtxt, key, &lockduration, headerParam)
	if err != nil {
		respDesp := "failed while calling udsf client for QueryNfDataItems"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NfTypeUdsf),
			string(EventModels.ServiceNamenudsfDr), respDesp)
		gPeerNode.UdsfPeerInfo.UdsfCli = nil
		log.Error(log.FUNCTIONAL, key, nil,
			"[QueryUdsfData] UDSF QueryNfDataItems request failed for key=%v: error=%v. "+
				"Possible cause: UDSF peer not responding or network timeout. "+
				"Resetting UDSF client and returning HTTP 500 to caller.",
			key, err)
		PblmDetailCause(resp, "failed ", "Internal Server Error", http.StatusInternalServerError)
		stats.HTTP[string(SM.SmsfHTTPStatNameUdsfTimeOut)] = 1
		SmsfContextStats(&stats)
		return respBody, err
	}
	log.Debug(log.FUNCTIONAL, key, nil, "Response from Client for Query= %+v", response)
	switch response.StatusCode {
	case http.StatusOK:
		var udsfResp udsfModels.ResponseData
		udsfResp = response.Body.(udsfModels.ResponseData)
		if udsfResp.RespCode == "NoError" && len(udsfResp.Data) > 0 {
			if udsfResp.Data[0].Key == key {
				return udsfResp.Data[0].Value, nil
			}
			log.Error(log.FUNCTIONAL, key, nil,
				"[QueryUdsfData] UDSF response key mismatch for requested key=%v: "+
					"expectedKey=%v, receivedKey=%v. Data integrity issue — cannot safely use mismatched record.",
				key, key, udsfResp.Data[0].Key)
		} else {
			log.Error(log.FUNCTIONAL, key, nil,
				"[QueryUdsfData] UDSF returned unexpected response code for key=%v: "+
					"expectedRespCode=NoError, receivedRespCode=%v. "+
					"UDSF may have encountered an internal error. Returning HTTP 500 to caller.",
				key, udsfResp.RespCode)
		}
		err = errors.New("failed in Query data from UDSF")
		PblmDetailCause(resp, "error", "Failed from UDSF", http.StatusInternalServerError)
		stats.HTTP[string(SM.SmsfHTTPStatNameUdsfFailed)] = 1
		SmsfContextStats(&stats)
		return nil, err

	case http.StatusNotFound:
		log.Event(log.FUNCTIONAL, key, nil, "Data not found in UDSF")
		err = errors.New("not found in UDSF")
		return nil, err

	default:
		log.Error(log.FUNCTIONAL, key, nil,
			"[QueryUdsfData] Unexpected HTTP status from UDSF QueryNfDataItems for key=%v: "+
				"statusCode=%v, status=%v. Expected 200 OK or 404 NotFound. "+
				"Returning upstream status to caller.",
			key, response.StatusCode, http.StatusText(response.StatusCode))
		err = errors.New("error returned from udsf")
		PblmDetailCause(resp, "Error returned from UDSF", "Failed from UDSF", response.StatusCode)
		stats.HTTP[string(SM.SmsfHTTPStatNameUdsfFailed)] = 1
		SmsfContextStats(&stats)
		return nil, err
	}
}

func StoreUdsfData(goCtxt context.Context, resp http.ResponseWriter, key string, data []byte,
	stats SM.SmsfContextStatsOperations, cli *udsfCli.Client) (respBody interface{}, err error) {

	spanC, goCtxt := log.StartSpanFromContext(goCtxt, "Consumer: CreateOrReplaceNfDataItems")
	defer log.FinishSpan(spanC)

	headerParam := make(map[string][]string, 0)

	var value interface{}
	if err = json.Unmarshal(data, &value); err != nil {
		log.Error(log.FUNCTIONAL, key, nil, "failed to decode UDSF value before storing: %v", err)
		PblmDetailCause(resp, "failed to serialize UE context", "Internal Server Error", http.StatusInternalServerError)
		return nil, err
	}
	response, err := cli.PutNfDataItems(goCtxt, headerParam, []udsfModels.Data{{Key: key, Value: value}})
	if err != nil {
		respDesp := "failed while calling udsf client for CreateOrReplaceNfDataItems"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NfTypeUdsf),
			string(EventModels.ServiceNamenudsfDr), respDesp)
		gPeerNode.UdsfPeerInfo.UdsfCli = nil
		log.Error(log.FUNCTIONAL, key, nil,
			"[StoreUdsfData] UDSF CreateOrReplaceNfDataItems request failed for key=%v: error=%v. "+
				"Possible cause: UDSF peer not responding or network timeout. "+
				"Resetting UDSF client and returning HTTP 500 to caller.",
			key, err)
		PblmDetailCause(resp, "failed ", "Internal Server Error", http.StatusInternalServerError)
		stats.HTTP[string(SM.SmsfHTTPStatNameUdsfTimeOut)] = 1
		SmsfContextStats(&stats)
		return respBody, err
	}
	log.Debug(log.FUNCTIONAL, key, nil, "Response from Client for Store= %+v", response)

	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		log.Debug(log.FUNCTIONAL, key, nil, "UDSF store succeeded for key=%v, statusCode=%v", key, response.StatusCode)
		return response.Body, nil
	default:
		log.Error(log.FUNCTIONAL, key, nil,
			"[StoreUdsfData] Unexpected HTTP status from UDSF CreateOrReplaceNfDataItems for key=%v: "+
				"statusCode=%v, status=%v. Expected 200/201/204. Returning upstream status to caller.",
			key, response.StatusCode, http.StatusText(response.StatusCode))
		err = errors.New("error returned from udsf")
		PblmDetailCause(resp, "Error returned from UDSF", "Failed from UDSF", response.StatusCode)
		stats.HTTP[string(SM.SmsfHTTPStatNameUdsfFailed)] = 1
		SmsfContextStats(&stats)
		return nil, err
	}
}

func DeleteUdsfData(goCtxt context.Context, resp http.ResponseWriter, key string,
	stats SM.SmsfContextStatsOperations, cli *udsfCli.Client) (err error) {

	spanC, goCtxt := log.StartSpanFromContext(goCtxt, "Consumer: DeleteNfDataItems")
	defer log.FinishSpan(spanC)

	headerParam := make(map[string][]string, 0)

	response, err := cli.RemoveNfDataItems(goCtxt, key, nil, headerParam)
	if err != nil {
		respDesp := "failed while calling udsf client for DeleteNfDataItems"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NfTypeUdsf),
			string(EventModels.ServiceNamenudsfDr), respDesp)
		gPeerNode.UdsfPeerInfo.UdsfCli = nil
		log.Error(log.FUNCTIONAL, key, nil,
			"[DeleteUdsfData] UDSF DeleteNfDataItems request failed for key=%v: error=%v.",
			key, err)
		PblmDetailCause(resp, "failed to delete UE context from UDSF", "Internal Server Error",
			http.StatusInternalServerError)
		stats.HTTP[string(SM.SmsfHTTPStatNameUdsfFailed)] = 1
		SmsfContextStats(&stats)
		return err
	}
	log.Debug(log.FUNCTIONAL, key, nil, "Response from Client for Delete= %+v", response)

	switch response.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		log.Debug(log.FUNCTIONAL, key, nil, "UDSF delete succeeded for key=%v, statusCode=%v", key, response.StatusCode)
		return nil
	case http.StatusNotFound:
		log.Event(log.FUNCTIONAL, key, nil, "UDSF record already absent for key=%v (idempotent delete)", key)
		return nil
	default:
		log.Error(log.FUNCTIONAL, key, nil,
			"[DeleteUdsfData] Unexpected HTTP status from UDSF DeleteNfDataItems for key=%v: statusCode=%v.",
			key, response.StatusCode)
		err = errors.New("error returned from udsf delete")
		PblmDetailCause(resp, "Error returned from UDSF delete", "Failed from UDSF", response.StatusCode)
		stats.HTTP[string(SM.SmsfHTTPStatNameUdsfFailed)] = 1
		SmsfContextStats(&stats)
		return err
	}
}
