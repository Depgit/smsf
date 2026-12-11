package handler

import (
	"sync"

	cfgCli "ViNGC/common/rest/NFConfiguration/client"
	cfgmodel "ViNGC/common/rest/NFConfiguration/models"
	nrfCli "ViNGC/common/rest/NRFProxy/client"
	udmSdmCli "ViNGC/common/rest/SDM/client"
	statsCli "ViNGC/common/rest/Statistics/client"
	timerCli "ViNGC/common/rest/TIMER/client"
	udsfCli "ViNGC/common/rest/UDSF/client"
	udmUecmCli "ViNGC/common/rest/UECM/client"
)

type CfgInfo struct {
	InstanceID               string
	OperatorIdentifier       cfgmodel.OperatorIdentifier
	LogCfg                   cfgmodel.Logging
	SelfHTTPBasePath         string
	SelfHTTPBasePathOam      string
	SelfAddr                 string
	PlmnIDs                  []cfgmodel.PlmnID
	RoamOutConfig            cfgmodel.RoamOutProfileConfig
	PeerAddrs                map[string]string
	HTTPCfg                  cfgmodel.ServiceHTTPConfig
	NfcmSubsInfo             cfgmodel.ConfigDataSubscriptions
	IsInMemoryStorageEnabled bool
	UID                      string

	SmsfSetID string
}

const (
	usernotfound           = "USER_NOT_FOUND"
	contextnotfound        = "CONTEXT_NOT_FOUND"
	serviceNotAllowed      = "SERVICE_NOT_ALLOWED"
	smsPayloadMissing      = "SMS_PAYLOAD_MISSING"
	smsPayloadError        = "SMS_PAYLOAD_ERROR"
	mandatoryIeMissing     = "MANDATORY_IE_MISSING"
	modificationNotAllowed = "MODIFICATION_NOT_ALLOWED"
	upstreamservererror    = "UPSTREAM_SERVER_ERROR"
	networkfailure         = "NETWORK_FAILURE"
	systemfailure          = "SYSTEM_FAILURE"
	TWO                    = 2
	THREE                  = 3
	FIVE                   = 5
	EIGHT                  = 8
	TEN                    = 10
	SIXTEEN                = 16
	SEVENTEEN              = 17
	TWOHUNDRED             = 200
	TWOHUNDREDONE          = 201
	TWOHUNDREDFOUR         = 204
	FIVELAC                = 500000
	MAXSST                 = 255
	UDSFErrStr             = "failed while calling udsf client for "
	UDMUecmErrStr          = "failed while calling udm-uecm client for "
	UDMSdmErrStr           = "failed while calling udm-sdm client for "

	RelayServiceCode = 16777215

	BASEEPOCTIME = 0
)

type PeerNode struct {
	StatPeerInfo     StatPeerInfo
	UdsfPeerInfo     UdsfPeerInfo
	UdmUecmPeerInfo  map[string]UdmUecmPeerInfo
	UdmSdmPeerInfo   map[string]UdmSdmPeerInfo
	TimerPeerInfo    TimerPeerInfo
	CfgPeerInfo      CfgPeerInfo
	NrfProxyPeerInfo NrfProxyPeerInfo
	UdmPeerInfoLock  sync.RWMutex
	UdmServiceAddr   string
}

type HTTPInfo struct {
	APIRoot string
}

type StatPeerInfo struct {
	StatsCli *statsCli.Client
	HTTPInfo HTTPInfo
}

type UdsfPeerInfo struct {
	UdsfCli  *udsfCli.Client
	HTTPInfo HTTPInfo
}

type UdmUecmPeerInfo struct {
	UdmUecmCli *udmUecmCli.Client
	HTTPInfo   HTTPInfo
}

type UdmSdmPeerInfo struct {
	UdmSdmCli *udmSdmCli.Client
	HTTPInfo  HTTPInfo
}

type TimerPeerInfo struct {
	TimerCli *timerCli.Client
	HTTPInfo HTTPInfo
}

type CfgPeerInfo struct {
	Cli      *cfgCli.Client
	HTTPInfo HTTPInfo
}

type NrfProxyPeerInfo struct {
	Cli      *nrfCli.Client
	HTTPInfo HTTPInfo
}
