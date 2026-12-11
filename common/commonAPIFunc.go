// Copyright © 2026 Altran Technologies, a part of Capgemini Group.

//nolint:revive
package common

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"ViNGC/common/faulthandler"
	"ViNGC/common/log"
	"ViNGC/common/pki"
	AlarmModels "ViNGC/common/rest/AlarmHandler/models"
	EventModels "ViNGC/common/rest/EventHandler/models"
	cfgcli "ViNGC/common/rest/NFConfiguration/client"
	cfgmodel "ViNGC/common/rest/NFConfiguration/models"
)

// HTTPPEERNotResponding is the error message displayed when an HTTP peer
// fails to respond for the NFCM_NFConfiguration service.
const (
	// HTTPPEERNotResponding represents the error message when HTTP peer is not
	// responding for NFCM NFConfiguration service.
	HTTPPEERNotResponding = "HTTP peer not responding :: Service=NFCM_NFConfiguration"
)

var (
	// OperatorID represents the identifier for the operator in the configuration model.
	OperatorID cfgmodel.OperatorIdentifier
)

// GetRoamOutConfig retrieves the roaming out profile configuration using provided configuration client.
//
// Input:
//   - cli: nfcm-config service rest client
//
// Return:
//   - err: error if any
func GetRoamOutConfig(cli *cfgcli.Client) (cfgmodel.RoamOutProfileConfig, error) {

	var roamOutProfileConfig cfgmodel.RoamOutProfileConfig
	resp, err := cli.GetRoamOutProfile(context.TODO(), OperatorID, nil)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, nil, nil, "GetRoamOutProfile resp received from Nfcm : %v and Err : %v", resp, err)
		log.Brief(log.FUNCTIONAL, log.HTTPPeerNotResponding, nil, HTTPPEERNotResponding)
		return roamOutProfileConfig, err
	}

	if resp.StatusCode != http.StatusOK {
		err = errors.New("failed in getRoamOutConfig from NFCM")
		return roamOutProfileConfig, err
	}
	log.Debug(log.FUNCTIONAL, nil, nil, "RoamOut config :: resp=%+v", resp)
	roamOutProfileConfig, _ = resp.Body.(cfgmodel.RoamOutProfileConfig)
	log.Debug(log.CONFIGURATIONAL, nil, nil, "RoamOut config :: cfg=%+v", roamOutProfileConfig)
	return roamOutProfileConfig, err
}

// InitFaultManager initializes the fault manager for the specified service name.
// Return:
//   - null
func InitFaultManager(svcName string) {
	// Initialising FaultHandler functionality to raise or clear Alarm/Events
	faulthandler.InitAlarmHandlerClient(AlarmClient)
	faulthandler.InitEventHandlerClient(EventClient)
	switch svcName {
	case string(cfgmodel.ServiceNameUeauthentication):
		faulthandler.InitAlarmEventCommonInfo(OperatorID.TenantID, OperatorID.ServiceID,
			string(AlarmModels.NfTypeAusf), string(AlarmModels.ServiceNamenausfAuth))
	case string(cfgmodel.ServiceNameUpuprotection):
		faulthandler.InitAlarmEventCommonInfo(OperatorID.TenantID, OperatorID.ServiceID,
			string(AlarmModels.NfTypeAusf), string(AlarmModels.ServiceNamenausfUpuprotection))
	case string(cfgmodel.ServiceNameSorprotection):
		faulthandler.InitAlarmEventCommonInfo(OperatorID.TenantID, OperatorID.ServiceID,
			string(AlarmModels.NfTypeAusf), string(AlarmModels.ServiceNamenausfSorprotection))
	}
	log.Info(log.CONFIGURATIONAL, 0, 0, "FaultManager initialzed successfully.")
}

// RaiseHTTPPeerNotRespondingEvent raises an HTTP peer not responding event for the specified
//
//	network function type, service name, and reason description.
//
// Input:
//   - nfType string, svcName: string, reasonDesc string
//
// Return:
//   - null
func RaiseHTTPPeerNotRespondingEvent(nfType string, svcName string, reasonDesc string) {
	var httpPeerStruct EventModels.MdHTTPPeerFailure
	httpPeerStruct.NfType = nfType
	httpPeerStruct.SvcName = svcName
	httpPeerStruct.Reason.Description = reasonDesc
	httpPeerStruct.Reason.ErrorCode = EventModels.PeerErrorCodeTimeout
	_ = faulthandler.RaiseEvent(EventModels.EventIDHTTPPeerFailure, httpPeerStruct)
	log.Brief(log.FUNCTIONAL, nil, nil, "RaiseHTTPPeerNotRespondingEvent raised successfully!, Structure: %+v",
		httpPeerStruct)
}

// RaiseMissingCondConfigEvent raises a missing conditional configuration event for specified API name and parameters.
// Input:
//   - apiName string, apiParams []string
//
// Return:
//   - null
func RaiseMissingCondConfigEvent(apiName string, apiParams []string) {
	var missingCondStruct EventModels.MdMissingConditionalConfig
	missingCondStruct.APIParameters = make([]string, 0)
	missingCondStruct.APIName = apiName
	missingCondStruct.APIParameters = append(missingCondStruct.APIParameters, apiParams...)
	_ = faulthandler.RaiseEvent(EventModels.EventIDMissingConditionalConfig, missingCondStruct)
	log.Brief(log.FUNCTIONAL, nil, nil, "RaiseMissingCondConfigEvent raised successfully!, Structure: %+v",
		missingCondStruct)
}

// RaiseNfDiscoveryFailedEvent raises a network function discovery failed
// event for specified PLMN ID, target NF, and target service.
// Input:
//   - supi string
//
// Return:
//   - null
func RaiseNfDiscoveryFailedEvent(plmnID EventModels.PlmnID, targetNF interface{}, targetSvc interface{}) {
	var nfDiscoveryFailed EventModels.MdNfDiscoveryFailed
	nfDiscoveryFailed.PlmnID = &plmnID
	nfDiscoveryFailed.TargetNf = targetNF
	nfDiscoveryFailed.TargetService = targetSvc
	_ = faulthandler.RaiseEvent(EventModels.EventIDNfDiscoveryFailed, nfDiscoveryFailed)
	log.Brief(log.FUNCTIONAL, nil, nil, "RaiseNfDiscoveryFailedEvent raised successfully!, Structure: %+v",
		nfDiscoveryFailed)
}

// ConvertIntToU8 converts an integer to uint8.
func ConvertIntToU8(a int) uint8 {
	s, _ := strconv.ParseUint(strconv.Itoa(a), TEN, EIGHT)
	return uint8(s)
}

// ConvertIntToU16 converts an integer to uint16.
func ConvertIntToU16(a int) uint16 {
	s, _ := strconv.ParseUint(strconv.Itoa(a), TEN, SIXTEEN)
	return uint16(s)
}
func SetTLSConfigInfo(domainMgr cfgmodel.DomainManager) (sErr error) {
	isAnyHttpsDomain := false
	for i, domConf := range domainMgr.DomainConfigs {
		if domConf.ProtocolScheme == "https" {
			isAnyHttpsDomain = true
			sErr = pki.UpdateTLSConfig(domainMgr.DomainConfigs[i].Domain, domainMgr.DomainConfigs[i].ProtocolScheme,
				domainMgr.DomainConfigs[i].TLSVersions, domainMgr.DomainConfigs[i].CipheringSuites,
				domainMgr.DomainConfigs[i].Groups)
			if sErr != nil {
				return sErr
			}
		}
		if domConf.Domain == string(pki.DomainOAM) {
			GlbOamHTTPScheme = domConf.ProtocolScheme
		}
		if domConf.Domain == string(pki.DomainSBI) {
			GlbSbiHTTPScheme = domConf.ProtocolScheme
		}
	}
	if isAnyHttpsDomain {
		sErr = pki.InitializeWatcher()
	}
	return sErr
}
