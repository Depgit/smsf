package main

import (
	"os"
	"strings"
	"time"

	"ViNGC/common/env"
	"ViNGC/common/faulthandler"
	k8H "ViNGC/common/k8"
	"ViNGC/common/log"
	"ViNGC/common/pki"
	"ViNGC/common/rate"
	EventModels "ViNGC/common/rest/EventHandler/models"
	CfgModels "ViNGC/common/rest/NFConfiguration/models"
	smsfGenHandler "ViNGC/smsf/SMService/server/genHandler"
	service "ViNGC/smsf/SMService/server/handler"
	"ViNGC/smsf/common"
	smsfCommon "ViNGC/smsf/common"

	oAuth2Validate "ViNGC/common/rest/oauth2/validation"
	svcops "ViNGC/common/svcops"

	UUID "github.com/google/uuid"
	lumberjack "gopkg.in/natefinch/lumberjack.v2"
)

var oamCallbackRoutes Routes

func init() {
	var (
		serviceSt      EventModels.MdServiceState
		selfInstanceID string
		inMemoryFlag   bool
	)
	log.InitOpenTracer("Nsmsf-SMService")

	service.InitOperatorIdentifier()
	initDefaultLog()

	log.Brief(log.CONFIGURATIONAL, 0, 0, "All Environment Variables: %+v", os.Environ())

	err := k8H.InitConnectionManager(common.UdsfClient,
		common.NfsClient,
		common.NfcClient,
		common.TimerClient,
		common.NrfProxyClient,
		common.UdmSDMClient,
		common.UdmUECMClient,
		common.AlarmClient,
		common.EventClient)

	if err != nil {
		log.Error(log.CONFIGURATIONAL, "", "", "failed to initialize connection manager with err :[%+v]", err)
		os.Exit(1)
	}

	opID := common.OperatorID.TenantID + "-" + common.OperatorID.ServiceID
	svcStr := string(CfgModels.NfTypeSmsf) + "-" + string(CfgModels.ServiceNameSmsf)
	perr := pki.TLSHelperInit(strings.ToLower(svcStr), opID)
	if nil != perr {
		log.Error(log.CONFIGURATIONAL, "", "", "TLS initialize err:[%+v]", perr)
		panic(perr)
	}

	sbiProtocol := env.GetString("SBI_DOMAIN_TLS_ENABLED", "false")
	oamProtocol := env.GetString("OAM_DOMAIN_TLS_ENABLED", "false")

	if sbiProtocol == "true" {
		common.GlbSbiHTTPScheme = "https"
	}
	if oamProtocol == "true" {
		common.GlbOamHTTPScheme = "https"
	}

	log.Sysconf(log.FUNCTIONAL, nil, nil, "SBI_DOMAIN_SCHEME: %+v", common.GlbSbiHTTPScheme)
	log.Sysconf(log.FUNCTIONAL, nil, nil, "OAM_DOMAIN_SCHEME: %+v", common.GlbOamHTTPScheme)

	common.InitFaultManager(string(CfgModels.ServiceNameSmsf))

	log.Brief(log.FUNCTIONAL, nil, nil, "Nsmsf-SMService service status :: status=init")

	getCfgFromNfcmRetry()
	cli, _ := service.GetNfcmCfgClient()
	domainInfo, errClient := service.GetTLSConfigInfo(cli)
	if errClient != nil {
		log.Info(log.FUNCTIONAL, "", "", "Error in GetTLSConfigInfo: %v", errClient)
	}
	if err := smsfCommon.SetTLSConfigInfo(domainInfo); err != nil {
		log.Info(log.FUNCTIONAL, "", "", "Error in SetTLSConfigInfo: %v", err)
	}

	if inMemoryFlag, _ = env.GetBool("EXCLUDE_NRF_NSSF", false); inMemoryFlag {
		selfInstanceID = UUID.New().String()
	} else {
		selfInstanceID = service.NrfGetProxyParams()
	}
	service.SetInMemoryFlagVal(inMemoryFlag)
	service.SetInstanceID(selfInstanceID)
	service.GCfgInfo.UID = UUID.New().String()

	smsfCommon.ValidateOAuthReq = env.GetString("OAUTH2_SUPPORT", "NO")

	if smsfCommon.ValidateOAuthReq == "YES" {
		var plmnIDList []CfgModels.PlmnID
		plmnIDList = append(plmnIDList, service.GCfgInfo.RoamOutConfig.RoamOutPlmnIDList...)
		plmnIDList = append(plmnIDList, service.GCfgInfo.PlmnIDs...)
		oAuth2Validate.InitOAuthParams(selfInstanceID)
		snssai := make([]CfgModels.Snssai, 0)
		oAuth2Validate.InitOAuthPlmnSlices(plmnIDList, snssai)
	}

	var cfg service.CfgInfo
	cfg = service.GCfgInfo
	service.SmsfContextStatsInit()
	cfg.InstanceID = service.GetInstanceID()
	service.InitLog(cfg)
	addCallbacks()
	addSvcOpRoutes()
	ChangeServerConfig(cfg.SelfAddr, cfg.HTTPCfg)
	log.Brief(log.FUNCTIONAL, nil, nil, "Nsmsf-SMService service status :: status=active")
	serviceSt.State = EventModels.ServiceStateActive
	faulthandler.RaiseEvent(EventModels.EventIDServiceState, serviceSt)

	limit, _ := env.GetInt("RATE_LIMIT", 5000)
	burst, _ := env.GetInt("RATE_BURST", 6000)
	service.MsgLimiter = rate.NewLimiter("HTTP", uint32(limit), uint32(burst))
}

func getCfgFromNfcmRetry() (cfg service.CfgInfo) {
	log.Debug(log.FUNCTIONAL, nil, nil, "getCfgFromNfcmRetry")
	for {
		err := service.GetCfg()
		if err == nil {
			return
		}
		log.Event(log.FUNCTIONAL, log.CfgFetchWithNfcmFailed, nil, "Failed to fetch configuration from NFCM :: error=%v", err)
		time.Sleep(5 * time.Second)
		log.Debug(log.FUNCTIONAL, nil, nil, "Retrying to communicate with nfcm")
	}
}

func initDefaultLog() {
	logCfg := &log.Handlertype{
		Name: "SMSFunction", Instanceid: "1", Tenantid: log.TenantIdtype(common.OperatorID.TenantID),
		Config: log.Configtype{Level: log.INFO,
			ConfigEnv: env.GetString("LOGENV", "VM"),
			VMEnvConfig: &lumberjack.Logger{
				Filename: env.GetString("LOGFILE", "/var/log/smsf/smsf.log"),
				MaxSize:  100, MaxAge: 28, MaxBackups: 3,
			},
		},
		Identifiers: log.Identifierstype{PrimaryIdentifier: "supi", SecondaryIdentifier: "plmnId"},
	}
	err := log.Initializelogger(logCfg)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, nil, nil, "Error in initializing logger from logpackage %+v", err)
	}
}

func addCallbacks() {
	oamCallbackRoutes = Routes{
		{
			"SmsfCfgChangeNotification",
			"POST",
			"/nsmsf-sms/v2/smsfcfgchangeNotification",
			smsfGenHandler.PostUeauthenticationConfChangeNotification,
		},
		{
			"TimerExpiry",
			"POST",
			"/nsmsf-sms/v2/TimerExpiry",
			smsfGenHandler.PostTimerExpiryNotificationAPI,
		},
	}
	oamRoutes = append(oamRoutes, oamCallbackRoutes...)
}

func addSvcOpRoutes() {
	svcOpRoutes := Routes{
		{
			"PostServiceOperations",
			"POST",
			svcops.SvcCommonPath,
			svcops.PostServiceOperations,
		},
	}
	oamRoutes = append(oamRoutes, svcOpRoutes...)
}
