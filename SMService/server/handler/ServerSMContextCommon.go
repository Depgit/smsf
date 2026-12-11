package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"ViNGC/common/log"
	"ViNGC/common/rate"
	"ViNGC/smsf/common"

	db "ViNGC/common/dbdriver"
	"ViNGC/common/env"
	AlarmModels "ViNGC/common/rest/AlarmHandler/models"
	EventModels "ViNGC/common/rest/EventHandler/models"
	cfgcli "ViNGC/common/rest/NFConfiguration/client"
	cfgmodel "ViNGC/common/rest/NFConfiguration/models"
	nrfmodel "ViNGC/common/rest/NRFProxy/models"
	UeContextModels "ViNGC/common/rest/SMService/models"
	SM "ViNGC/common/rest/Statistics/models"
	timermodel "ViNGC/common/rest/TIMER/models"

	lumberjack "gopkg.in/natefinch/lumberjack.v2"
)

const (
	HTTPPEERNotResponding = "HTTP peer not responding :: Service=NFCM_NFConfiguration"
)

var (
	GCfgInfo  CfgInfo
	gPeerNode PeerNode

	MsgLimiter *rate.Limiter

	SmsfContextPostStatsChan chan SM.SmsfContextStatsOperations
	statsTime                = 5
	statsMap                 SM.SmsfContextStatsOperations
	statsMapLock             sync.Mutex
	statsRecived             = false
	instanceSeqNum           uint64
	seqNumLock               sync.Mutex
)

func InitLog(cfg CfgInfo) {
	log.Debug(log.FUNCTIONAL, nil, nil, "cfg value form InitLog %+v", cfg.LogCfg)
	var logfileCompress bool

	if cfg.LogCfg.LogFileCompress != nil {
		logfileCompress = *cfg.LogCfg.LogFileCompress
	}

	logCfg := &log.Handlertype{
		Name:       "SMSF",
		Instanceid: log.InstanceIdtype(cfg.InstanceID),
		Tenantid:   log.TenantIdtype(common.OperatorID.TenantID),
		Identifiers: log.Identifierstype{
			PrimaryIdentifier:   "supi",
			SecondaryIdentifier: "plmnId",
		},
		Config: log.Configtype{
			Level:     log.Leveltype(cfg.LogCfg.LogLevel),
			ConfigEnv: string(cfg.LogCfg.LogEnv),

			VMEnvConfig: &lumberjack.Logger{
				Filename:   cfg.LogCfg.LogFile,
				MaxSize:    int(cfg.LogCfg.LogFileSize),
				MaxBackups: int(cfg.LogCfg.LogFileBackup),
				MaxAge:     int(cfg.LogCfg.LogFileAge),
				Compress:   logfileCompress,
			},
		},
	}
	log.Debug(log.FUNCTIONAL, nil, nil, "logCfg value form InitLog %+v", logCfg)
	err := log.Initializelogger(logCfg)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, nil, nil,
			"Logger initialization failed: service=SMSF instanceID=%s err=%+v",
			cfg.InstanceID, err)
	}
}

func GetCfg() (err error) {
	log.Brief(log.CONFIGURATIONAL, nil, nil, "GetCfg")

	gPeerNode.UdmSdmPeerInfo = make(map[string]UdmSdmPeerInfo)
	gPeerNode.UdmUecmPeerInfo = make(map[string]UdmUecmPeerInfo)

	cli, _ := GetNfcmCfgClient()

	err = queryServicesAPI(cli)
	if err != nil {
		return err
	}
	common.ClearAlarmNfConfigurationDown()
	common.ClearAlarmMissingMandatoryConfig("services")
	err = getTimerConfig(cli)
	if err != nil {
		return err
	}
	common.ClearAlarmNfConfigurationDown()
	common.ClearAlarmMissingMandatoryConfig("timerConfig")
	err = getHTTPConfig(cli)
	if err != nil {
		return err
	}
	common.ClearAlarmNfConfigurationDown()
	common.ClearAlarmMissingMandatoryConfig("httpConfig")
	err = getLogConfig(cli)
	if err != nil {
		return err
	}
	common.ClearAlarmNfConfigurationDown()
	common.ClearAlarmMissingMandatoryConfig("logging")
	err = getNwkConfig(cli)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, nil, nil,
			"Network config fetch failed: func=getNwkConfig tenantID=%s serviceID=%s err=%v",
			common.OperatorID.TenantID, common.OperatorID.ServiceID, err)
		return err
	}
	common.ClearAlarmNfConfigurationDown()
	common.ClearAlarmMissingMandatoryConfig("nwConfig")

	var roamOutProfileConfig cfgmodel.RoamOutProfileConfig
	roamOutProfileConfig, err = common.GetRoamOutConfig(cli)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, nil, nil, "getRoamOutConfig() failed: %v", err)
		apiParams := []string{"RoamOutPlmnIDList"}
		apiName := "GetRoamOutConfig"
		common.RaiseMissingCondConfigEvent(apiName, apiParams)
		roamOutProfileConfig.RoamOutPlmnIDList = make([]cfgmodel.PlmnID, 0)
	}
	log.Debug(log.FUNCTIONAL, nil, nil, "RoamOutProfileConfig: %v", roamOutProfileConfig)
	GCfgInfo.RoamOutConfig = roamOutProfileConfig

	if err = PostSmsfCfgChangeClient(cli); err != nil {
		return err
	}
	log.Brief(log.CONFIGURATIONAL, nil, nil, "Cfg received FromNfcm")
	return nil
}

func SetInMemoryFlagVal(value bool) {
	GCfgInfo.IsInMemoryStorageEnabled = value
}

func GetInMemoryFlagVal() bool {
	return GCfgInfo.IsInMemoryStorageEnabled
}

func SetInstanceID(value string) {
	GCfgInfo.InstanceID = value
}

func GetInstanceID() string {
	return GCfgInfo.InstanceID
}

func queryServicesAPI(cli *cfgcli.Client) error {
	nfType := []cfgmodel.NfType{
		cfgmodel.NfTypeUdsf,
		cfgmodel.NfTypeNfcm,
		cfgmodel.NfTypeTimer,
		cfgmodel.NfTypeUdm,
		cfgmodel.NfTypeSmsf,
	}

	getConfig, err := cli.QueryServices(context.Background(), nfType, common.OperatorID, nil)
	log.Debug(log.CONFIGURATIONAL, nil, nil, "QueryServices resp received from Nnfc : %v", getConfig)
	if err != nil {
		respDesp := "failed while calling NFCM client for QueryServices"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NetworkFunctionNfcm),
			string(EventModels.MicroServicennfcmNfconfiguration), respDesp)
		var reason AlarmModels.PeerErrorDescription
		reason.Description = "Failed to fetch Service Info"
		reason.ErrorCode = AlarmModels.PeerErrorCodeTimeout
		common.RaiseAlarmNfConfigurationDown(reason)

		return err
	}
	if getConfig.StatusCode != http.StatusOK {
		common.RaiseAlarmMissingMandatoryConfig("services")
		err = errors.New("failed in QueryServices from NFCM")
		return err
	}

	conf := getConfig.Body.(cfgmodel.ServicesInfoMap)
	log.Debug(log.FUNCTIONAL, nil, nil, "QueryServices resp received from Nnfc : %v", conf)
	GCfgInfo.OperatorIdentifier = conf.OperatorIdentifier

	if _, ok := conf.ServicesInfo[string(cfgmodel.NfTypeSmsf)]; ok {
		GCfgInfo.SelfAddr =
			conf.ServicesInfo[string(cfgmodel.NfTypeSmsf)].ServiceNames[string(cfgmodel.ServiceNameSmsf)]
		val, _ := db.IncrementPort(GCfgInfo.SelfAddr)
		GCfgInfo.SelfHTTPBasePath = common.GlbSbiHTTPScheme + "://" + val + "/nsmsf-sms/v2"
		GCfgInfo.SelfHTTPBasePathOam = common.GlbOamHTTPScheme + "://" + GCfgInfo.SelfAddr + "/nsmsf-sms/v2"
		delete(conf.ServicesInfo[string(cfgmodel.NfTypeSmsf)].ServiceNames, string(cfgmodel.ServiceNameSmsf))
	} else {
		return errors.New("failed in getting NfTypeSmsf from ServiceInfo")
	}

	GCfgInfo.PeerAddrs = make(map[string]string)
	for _, nfStr := range nfType {
		for key, val := range conf.ServicesInfo[(string)(nfStr)].ServiceNames {
			GCfgInfo.PeerAddrs[key] = val
		}
	}
	log.Debug(log.FUNCTIONAL, nil, nil, "Peer service config :: peerAddrs=%+v", GCfgInfo.PeerAddrs)
	return nil
}

func getTimerConfig(cli *cfgcli.Client) (err error) {
	timerCategory := []cfgmodel.TimerCategory{cfgmodel.TimerCategorySmsf}
	resp, err := cli.QueryTimerConfig(context.Background(), common.OperatorID, timerCategory, nil)
	log.Debug(log.FUNCTIONAL, 0, 0, "client Resp for getTimerConfig : %+v rrr : %+v", resp, err)
	if err != nil {
		var reason AlarmModels.PeerErrorDescription
		reason.Description = "Failed to fetch Timer Info"
		reason.ErrorCode = AlarmModels.PeerErrorCodeTimeout
		common.RaiseAlarmNfConfigurationDown(reason)
		return errors.New("failed in getTimerConfig from NFCM")
	}
	if resp.StatusCode != http.StatusOK {
		common.RaiseAlarmMissingMandatoryConfig("timerConfig")
		return errors.New("failed in getTimerConfig from NFCM")
	}
	timerInfo, _ := resp.Body.(cfgmodel.TimerConfig)
	StatsTimerVal := timerInfo.Timers[string(cfgmodel.TimerCategorySmsf)]
	StatsTime := int(StatsTimerVal[string(cfgmodel.SmsfTimersStatsCollectionInterval)])
	if StatsTime > 0 {
		statsTime = StatsTime
	}
	log.Debug(log.FUNCTIONAL, 0, 0, "timerTime : %+v", statsTime)
	return
}

func getHTTPConfig(cli *cfgcli.Client) (err error) {
	resp, err := cli.QueryHTTPConfig(context.TODO(), common.OperatorID, nil, nil)
	if err != nil {
		respDesp := "failed while calling NFCM client for QueryHTTPConfig"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NetworkFunctionNfcm),
			string(EventModels.MicroServicennfcmNfconfiguration), respDesp)
		var reason AlarmModels.PeerErrorDescription
		reason.Description = "Failed to fetch Http Info"
		reason.ErrorCode = AlarmModels.PeerErrorCodeTimeout
		common.RaiseAlarmNfConfigurationDown(reason)

		return
	}
	if resp.StatusCode != http.StatusOK {
		common.RaiseAlarmMissingMandatoryConfig("httpConfig")
		err = errors.New("failed in getHTTPConfig from NFCM")
		return err
	}

	httpInfo, _ := resp.Body.(cfgmodel.HTTPConfig)
	GCfgInfo.HTTPCfg = httpInfo.ServiceHTTPConf[string(cfgmodel.ServiceNameSmsf)]
	log.Debug(log.CONFIGURATIONAL, nil, nil, "Self HTTP config :: cfg=%+v", GCfgInfo.HTTPCfg)
	return
}

func getLogConfig(cli *cfgcli.Client) (err error) {
	resp, err := cli.QueryLogging(context.TODO(), common.OperatorID, nil, nil)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, nil, nil,
			"getLogConfig  received Error: %+v for operator ID: %+v", err, common.OperatorID)
		respDesp := "failed while calling NFCM client for QueryLogging"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NetworkFunctionNfcm),
			string(EventModels.MicroServicennfcmNfconfiguration), respDesp)
		var reason AlarmModels.PeerErrorDescription
		reason.Description = "Failed to fetch Logging Info"
		reason.ErrorCode = AlarmModels.PeerErrorCodeTimeout
		common.RaiseAlarmNfConfigurationDown(reason)

		return
	}
	if resp.StatusCode != http.StatusOK {
		common.RaiseAlarmMissingMandatoryConfig("logging")
		err = errors.New("failed in getLogConfig from NFCM")
		return err
	}

	logInfo, _ := resp.Body.(cfgmodel.LoggingConfig)
	GCfgInfo.LogCfg = logInfo.Logging[string(cfgmodel.ServiceNameSmsf)]
	log.Debug(log.CONFIGURATIONAL, nil, nil, "Self Log config :: cfg=%+v", GCfgInfo.LogCfg)
	return
}

func getNwkConfig(cli *cfgcli.Client) (err error) {
	resp, err := cli.QueryNwConf(context.TODO(), common.OperatorID, nil)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, nil, nil, "QueryNwConf resp received from Nnfc : %v and Err : %v", resp, err)
		respDesp := "failed while calling NFCM client for QueryNwConf"
		common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NetworkFunctionNfcm),
			string(EventModels.MicroServicennfcmNfconfiguration), respDesp)
		var reason AlarmModels.PeerErrorDescription
		reason.Description = "Failed to fetch NwConfig"
		reason.ErrorCode = AlarmModels.PeerErrorCodeTimeout
		common.RaiseAlarmNfConfigurationDown(reason)

		return
	}

	if resp.StatusCode != http.StatusOK {
		common.RaiseAlarmMissingMandatoryConfig("nwConfig")
		err = errors.New("failed in getNwkConfig from NFCM")
		return err
	}
	log.Debug(log.FUNCTIONAL, nil, nil, "Network config :: resp=%+v", resp)
	nwkInfo, _ := resp.Body.(cfgmodel.NwConfig)
	GCfgInfo.PlmnIDs = nwkInfo.PlmnIds
	log.Debug(log.CONFIGURATIONAL, nil, nil, "Network config :: cfg=%+v", GCfgInfo.PlmnIDs)
	return
}

func PblmDetailCause(resp http.ResponseWriter, detail string, cause string, code int) {
	var problemDetails UeContextModels.ProblemDetails
	setProblemDetails(&problemDetails, detail, cause, code)
	js, err := json.Marshal(problemDetails)
	if err != nil {
		http.Error(resp, detail, code)
		return
	}

	resp.Header().Set("Content-Type", "application/problem+json; charset=UTF-8")

	resp.WriteHeader(int(problemDetails.GetStatus()))
	_, err = resp.Write(js)
	if err != nil {
		http.Error(resp, "failed to write SMSF response as json", http.StatusMethodNotAllowed)
		return
	}
}

func setProblemDetails(problemDetails *UeContextModels.ProblemDetails, detail, cause string, code int) {
	problemDetails.SetDetail(detail)
	if cause != "" {
		problemDetails.SetCause(cause)
	}
	problemDetails.SetStatus(int32(code))
}

func PblmDetailWithoutCause(resp http.ResponseWriter, detail string, code int) {
	PblmDetailCause(resp, detail, "", code)
}

func ProblemDetailsResp(resp http.ResponseWriter, problemDetails UeContextModels.ProblemDetails) error {
	js, err := json.Marshal(problemDetails)
	if err != nil {
		http.Error(resp, problemDetails.GetDetail(), int(problemDetails.GetStatus()))
		return err
	}
	resp.Header().Set("Content-Type", "application/problem+json; charset=UTF-8")
	resp.WriteHeader(int(problemDetails.GetStatus()))
	_, err = resp.Write(js)
	if err != nil {
		http.Error(resp, "failed to write SMSF response as json", http.StatusMethodNotAllowed)
		return err
	}
	return nil
}

func SmsfContextStatsInit() {
	SmsfContextPostStatsChan = make(chan SM.SmsfContextStatsOperations, FIVELAC)

	statsMapLock.Lock()
	statsMap.Activate = make(map[string]int64)
	statsMap.HTTP = make(map[string]int64)
	statsMap.UdmIntf = make(map[string]int64)
	statsMap.UdsfIntf = make(map[string]int64)
	statsMapLock.Unlock()

	for i := 0; i < 30; i++ {
		log.Debug(log.FUNCTIONAL, nil, nil, "Starting threadID(%d) against SmsfContextPostStatsChan", i)
		go SmsfContextStatsReder()
	}
	log.Debug(log.FUNCTIONAL, 0, 0, "Stats Timer Started at : %+v", time.Now())
	time.AfterFunc(time.Second*time.Duration(statsTime),
		func() {
			SmsfContextStatsTimerCb()
		})
}

func SmsfContextStatsReder() {
	var isErrFlag bool
	for {
		recStats := <-SmsfContextPostStatsChan
		statsMapLock.Lock()
		log.Debug(log.FUNCTIONAL, 0, 0, "received stats item on channel%+v", recStats)
		statsRecived = true
		for key, value := range recStats.Activate {
			statsMap.Activate[key] += value
			if value == common.MaxIntSixteen {
				isErrFlag = true
			}
		}
		for key, value := range recStats.HTTP {
			statsMap.HTTP[key] += value
		}
		for key, value := range recStats.UdmIntf {
			statsMap.UdmIntf[key] += value
		}
		for key, value := range recStats.UdsfIntf {
			statsMap.UdsfIntf[key] += value
		}
		if isErrFlag {
			break
		}
		statsMapLock.Unlock()
	}
}

func SmsfContextStatsTimerCb() {
	log.Debug(log.FUNCTIONAL, 0, 0, "Stats Timer callback at : %+v", time.Now())

	var stats SM.SmsfContextStatsOperations

	statsMapLock.Lock()
	if !statsRecived {
		log.Debug(log.FUNCTIONAL, 0, 0, "No stats is received in Map")
	} else {
		stats = statsMap
		log.Debug(log.FUNCTIONAL, 0, 0, "stats : %+v", stats)
		err := SmsfContextStatsWriter(&stats)
		if err != nil {
			log.Error(log.FUNCTIONAL, 0, 0,
				"Stats push failed: func=SmsfContextStatsWriter statsCount=activate:%d http:%d err=%+v",
				len(stats.Activate), len(stats.HTTP), err)
		} else {
			statsRecived = false
			statsMap.Activate = make(map[string]int64)
			statsMap.HTTP = make(map[string]int64)
			statsMap.UdmIntf = make(map[string]int64)
			statsMap.UdsfIntf = make(map[string]int64)
			log.Debug(log.FUNCTIONAL, 0, 0,
				"Successful in sending Stats to Nf statsMap : %+v, statsRecived : %+v ", statsMap, statsRecived)
		}
	}
	statsMapLock.Unlock()

	time.AfterFunc(time.Second*time.Duration(statsTime),
		func() {
			SmsfContextStatsTimerCb()
		})
}

func SmsfContextStats(stats *SM.SmsfContextStatsOperations) {
	SmsfContextPostStatsChan <- *stats
}

func SmsfContextStatsWriter(stats *SM.SmsfContextStatsOperations) error {
	var err error
	StatsCli := selectStatsClient()
	stats.OperatorIdentifier = (SM.OperatorIdentifier)(common.OperatorID)
	getSmsfContextStats, err := StatsCli.PostSmsfContextStats(context.Background(), nil, stats)
	log.Debug(log.FUNCTIONAL, nil, nil, "PostSmsfContextStats resp received: %vand err %v", getSmsfContextStats, err)
	if err != nil {
		gPeerNode.StatPeerInfo.StatsCli = nil
		StatsCli = selectStatsClient()
		getSmsfContextStats, err := StatsCli.PostSmsfContextStats(context.Background(), nil, stats)
		log.Debug(log.FUNCTIONAL, nil, nil, "PostSmsfContextStats resp received: %vand err %v", getSmsfContextStats, err)
		if err != nil || getSmsfContextStats.StatusCode != http.StatusNoContent {
			respDesp := "failed while calling statistics client for PostSmsfContextStats"
			common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NetworkFunctionNfcm),
				string(EventModels.MicroServicennfcmStatistics), respDesp)
			gPeerNode.StatPeerInfo.StatsCli = nil
			log.Error(log.FUNCTIONAL, nil, nil, "PostSmsfContextStats failed for %v", getSmsfContextStats)
			if err == nil {
				err = errors.New("error : PostSmsfContextStats StatusCode != http.StatusNoContent")
			}
			return err
		}
	} else if getSmsfContextStats.StatusCode != http.StatusNoContent {
		log.Error(log.FUNCTIONAL, nil, nil,
			"PostSmsfContextStats unexpected response: operatorID=%+v expectedStatus=%d gotStatus=%d",
			stats.OperatorIdentifier, http.StatusNoContent, getSmsfContextStats.StatusCode)
		err = errors.New("error : PostSmsfContextStats StatusCode != http.StatusNoContent")
		return err
	}
	return err
}

func StartNfcmSubscriptionTimer(timerVal string) (err error) {
	log.Enter(log.FUNCTIONAL, nil, nil, "StartNfcmSubscriptionTimer")

	if len(timerVal) == 0 {
		return
	}
	var subsTime int
	timeV, err := time.Parse(time.RFC3339, timerVal)
	if err != nil {
		subsTime = 1800
	} else {
		currTime := time.Now()
		currSecs := int(currTime.Unix() + BASEEPOCTIME)
		timeVSecs := int(timeV.Unix() + BASEEPOCTIME)
		subsTime = timeVSecs - currSecs
	}
	var timerData timermodel.TimerData
	var timerResponse timermodel.TimerResponse
	timerData.DataContext = nil
	timerData.Recurring = false
	timerData.TimeToExpire = subsTime / TWO
	timerData.NotificationURI = GCfgInfo.SelfHTTPBasePathOam + "/TimerExpiry"
	timerData.TimerResponse = timerResponse

	err = StartTimer(timerData)
	return err
}

func StartTimer(timerData timermodel.TimerData) (cErr error) {
	log.Enter(log.FUNCTIONAL, nil, nil, "StartTimer")
	timerCli := selectTimerClient()

	for {
		cliResp, cliErr := timerCli.StartTimer(context.Background(), nil, timerData)
		log.Debug(log.FUNCTIONAL, nil, nil, "cliResp = %v, cliErr : %v", cliResp, cliErr)

		if cliErr != nil || cliResp.StatusCode != http.StatusCreated {
			log.Error(
				log.FUNCTIONAL,
				nil,
				nil,
				"Timer start failed | notificationURI=%s timeToExpire=%ds  err=%v | retrying in 5 sec",
				timerData.NotificationURI,
				timerData.TimeToExpire,
				cliErr,
			)
			time.Sleep(FIVE * time.Second)
		} else {
			break
		}
	}
	return nil
}

func InLimit(resp http.ResponseWriter) bool {
	action, _, _ := MsgLimiter.CheckLimit()

	switch action {
	case rate.BeyondBurst:
		log.Error(log.FUNCTIONAL, nil, nil, "HTTP msg not processed :: reason=BeyondBurst")
		PblmDetailCause(resp, "HTTP msg not processed :: reason=BeyondBurst",
			http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return false

	case rate.WithinBurst:
		log.Error(log.FUNCTIONAL, nil, nil, "HTTP msg not processed :: reason=WithinBurst")
		PblmDetailCause(resp, "HTTP msg not processed :: reason=WithinBurst",
			http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
		return false

	case rate.WithinLimit:
		return true

	default:
		log.Error(log.FUNCTIONAL, nil, nil, "HTTP msg not processed :: reason=UnknownLimitAction")
		PblmDetailCause(resp, "HTTP msg not processed :: reason=UnknownLimitAction",
			http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return false
	}
}

func NrfGetProxyParams() (nfInstanceID string) {
	log.Enter(log.NRFINTF, nil, nil, "Entering NrfGetProxyParams")
	defer func() {
		log.Debug(log.NRFINTF, nil, nil, "Exiting NrfGetProxyParams: NfInstanceID[%+v]", nfInstanceID)
	}()

	nrfCli, _ := GetNrfProxyClient()
	for {
		resp, err := nrfCli.GetNrfProxyParams(context.TODO(), nil)
		if nil != err {
			log.Debug(log.NRFINTF, nil, nil, "NrfProxy unreachable")
			time.Sleep(FIVE * time.Second)
			continue
		}
		log.Debug(log.NRFINTF, nil, nil, "Resp recv NrfGetProxyParams : %v", resp)

		if TWOHUNDRED != resp.StatusCode {
			errMsg := fmt.Sprintf("GetNrfProxyParams Failure [%+v]", resp.StatusCode)
			err = errors.New(errMsg)
			log.Error(log.NRFINTF, "", "", err.Error())
			time.Sleep(FIVE * time.Second)
			continue
		}
		nrfProxyParams := resp.Body.(nrfmodel.NrfProxyConfig)
		return nrfProxyParams.NfInstanceID
	}
}

func InitOperatorIdentifier() (err error) {
	common.OperatorID.TenantID = env.GetString("TENANT_ID", "enterprise1")
	common.OperatorID.ServiceID = env.GetString("SERVICE_ID", "slice1")
	log.Debug(log.FUNCTIONAL, nil, nil, "common.OperatorID = %+v", common.OperatorID)

	if common.OperatorID.TenantID != "" {
		if valid, _ := Validate("TenantId", common.OperatorID.TenantID); !valid {
			err = fmt.Errorf("TenantId is invalid")
			return err
		}
	} else {
		err = fmt.Errorf("tenantID is not received")
		return err
	}

	if common.OperatorID.ServiceID == "" {
		err = fmt.Errorf("serviceID is not received")
		return err
	}
	return nil
}

func GetTLSConfigInfo(cli *cfgcli.Client) (cfgmodel.DomainManager, error) {
	var (
		nErr error
		resp *cfgcli.Response
	)

	headerParam := map[string][]string{
		"serviceName": {string(cfgmodel.ServiceNameSmsf)},
	}
	resp, nErr = cli.QueryTLSConfig(context.TODO(), common.OperatorID, headerParam)
	if nErr != nil {
		return cfgmodel.DomainManager{}, nErr
	}
	if resp.StatusCode != http.StatusOK {
		errMsg := fmt.Sprintf("httpCode:%v expected:%v", resp.StatusCode, http.StatusOK)
		log.Error(log.FUNCTIONAL, "", "",
			"TLS config fetch failed: service=SMSF expectedStatus=%d gotStatus=%d",
			http.StatusOK, resp.StatusCode)
		return cfgmodel.DomainManager{}, fmt.Errorf("%s", errMsg)
	}
	domainInfo, isOK := resp.Body.(cfgmodel.DomainManager)
	if !isOK {
		errMsg := fmt.Sprintf("invalid type:%T expected:DomainManager", resp.Body)
		log.Error(log.FUNCTIONAL, "", "",
			"TLS config type assertion failed: expectedType=DomainManager gotType=%T — possible API contract mismatch",
			resp.Body)
		return cfgmodel.DomainManager{}, fmt.Errorf("%s", errMsg)
	}
	return domainInfo, nil
}
