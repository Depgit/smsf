package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	db "ViNGC/common/dbdriver"
	"ViNGC/common/env"
	"ViNGC/common/log"
	EventModels "ViNGC/common/rest/EventHandler/models"
	cfgCli "ViNGC/common/rest/NFConfiguration/client"
	cfgmodel "ViNGC/common/rest/NFConfiguration/models"
	nrfclient "ViNGC/common/rest/NRFProxy/client"
	nrfmodel "ViNGC/common/rest/NRFProxy/models"
	udmSdmClient "ViNGC/common/rest/SDM/client"
	SMServiceModels "ViNGC/common/rest/SMService/models"
	statsCli "ViNGC/common/rest/Statistics/client"
	timerClient "ViNGC/common/rest/TIMER/client"
	udsfClient "ViNGC/common/rest/UDSF/client"
	udmUecmClient "ViNGC/common/rest/UECM/client"
	udmUecmModels "ViNGC/common/rest/UECM/models"
	baseClient "ViNGC/common/rest/client"
	oauth2EncDec "ViNGC/common/rest/oauth2/form"
	"ViNGC/common/util"
	"ViNGC/smsf/common"
)

const (
	NewClientFailure = "NewClient() failed: %v"

	Yes = "YES"
)

func PostSmsfCfgChangeClient(cli *cfgCli.Client) (err error) {
	log.Debug(log.FUNCTIONAL, nil, nil, "PostSmsfCfgChangeClient: registering for cfg change notifications")

	notifyURI := GCfgInfo.SelfHTTPBasePathOam + "/smsfcfgchangeNotification"
	subscription := cfgmodel.ConfigDataSubscriptions{
		CallbackReference: notifyURI,
		MonitoredResourceUris: []string{
			"/services",
			"/timer",
			"/httpConfig",
			"/logging",
			"/nwConfig",
			"/roamOutProfileConfig",
		},
		NfType:             cfgmodel.NfTypeSmsf,
		OperatorIdentifier: cfgmodel.OperatorIdentifier(common.OperatorID),
		ServiceName:        cfgmodel.ServiceNameSmsf,
	}
	resp, err := cli.CreateSubscriptions(context.Background(), nil, subscription)
	if err != nil {
		log.Error(log.CONFIGURATIONAL, nil, nil,
			"PostSmsfCfgChangeClient: subscription request failed, notifyURI=%v err=%v",
			notifyURI, err)
		return err
	}
	log.Debug(log.CONFIGURATIONAL, nil, nil,
		"PostSmsfCfgChangeClient: subscription response statusCode=%v", resp.StatusCode)
	return nil
}

/*********** UDSF PEER INFO*******************/

func getUdsfClient() (cli *udsfClient.Client) {
	peerInfo, exist := GetUdsfPeer()
	if !exist {
		Addr := GCfgInfo.PeerAddrs[string(cfgmodel.ServiceNameUdsf)]
		BasePath := "/nudsf"
		var config baseClient.Config
		config.BaseURL = fmt.Sprintf(common.GlbOamHTTPScheme+"://%v%v", Addr, BasePath)
		cfg := &config
		peerInfo.UdsfCli = udsfClient.NewEmptyClient(common.UdsfClient, cfg)
		SetUdsfPeer(peerInfo)
	}
	return peerInfo.UdsfCli
}

func GetUdsfPeer() (peerInfo UdsfPeerInfo, exist bool) {
	exist = false
	peerInfo = gPeerNode.UdsfPeerInfo
	if peerInfo.UdsfCli != nil {
		exist = true
	}
	return
}

func SetUdsfPeer(peerInfo UdsfPeerInfo) {
	gPeerNode.UdsfPeerInfo = peerInfo
}

func selectStatsClient() (cli *statsCli.Client) {
	peerInfo, exist := GetStatsPeer()
	log.Debug(log.FUNCTIONAL, nil, nil, "selectStatsClient : peerInfo = %v, exist = %v", peerInfo, exist)
	if !exist {
		Addr := GCfgInfo.PeerAddrs[string(cfgmodel.ServiceNameStatistics)]
		var config baseClient.Config
		config.BaseURL = fmt.Sprintf("%v://%v/nnfcm-statistics/v2", common.GlbOamHTTPScheme, Addr)
		cfg := &config
		peerInfo.StatsCli = statsCli.NewEmptyClient(common.NfsClient, cfg)
		SetStatsPeer(peerInfo)
	}
	return peerInfo.StatsCli
}

func GetStatsPeer() (peerInfo StatPeerInfo, exist bool) {
	exist = false
	peerInfo = gPeerNode.StatPeerInfo
	if peerInfo.StatsCli != nil {
		exist = true
	}
	return
}

func SetStatsPeer(peerInfo StatPeerInfo) {
	gPeerNode.StatPeerInfo = peerInfo
}

func selectTimerClient() (cli *timerClient.Client) {
	peerInfo, exist := GetTimerPeer()
	log.Debug(log.FUNCTIONAL, nil, nil, "selectTimerClient : peerInfo = %v, exist = %v", peerInfo, exist)
	if !exist {
		Addr := GCfgInfo.PeerAddrs[string(cfgmodel.ServiceNameTimer)]
		BasePath := "/ntimer/v1"
		var config baseClient.Config
		config.BaseURL = fmt.Sprintf(common.GlbOamHTTPScheme+"://%v%v", Addr, BasePath)
		cfg := &config
		peerInfo.TimerCli = timerClient.NewEmptyClient(common.TimerClient, cfg)
		log.Debug(log.FUNCTIONAL, nil, nil, "selectTimerClient : peerInfo = %v", peerInfo)
		SetTimerPeer(peerInfo)
	}
	return peerInfo.TimerCli
}

func GetTimerPeer() (peerInfo TimerPeerInfo, exist bool) {
	exist = false
	peerInfo = gPeerNode.TimerPeerInfo
	if peerInfo.TimerCli != nil {
		exist = true
	}
	return
}

func SetTimerPeer(peerInfo TimerPeerInfo) {
	gPeerNode.TimerPeerInfo = peerInfo
}

func GetNfcmCfgClient() (cli *cfgCli.Client, err error) {
	peerInfo, exist := GetCfgPeer()
	if !exist {
		Addr := env.GetString("NFCM_NF_CFG_ADDRESS", "localhost:8081")
		BasePath := "/nnfcm-nfconfiguration/v2"
		var config baseClient.Config
		config.BaseURL = fmt.Sprintf(common.GlbOamHTTPScheme+"://%v%v", Addr, BasePath)
		cfg := &config
		peerInfo.Cli = cfgCli.NewEmptyClient(common.NfcClient, cfg)
		SetCfgPeer(peerInfo)
	}
	return peerInfo.Cli, nil
}

func GetCfgPeer() (peerInfo CfgPeerInfo, exist bool) {
	exist = false
	peerInfo = gPeerNode.CfgPeerInfo
	if peerInfo.Cli != nil {
		exist = true
	}
	return
}

func SetCfgPeer(peerInfo CfgPeerInfo) {
	gPeerNode.CfgPeerInfo = peerInfo
}

/*********** UDM SDM PEER INFO — for Nudm_SDM GetSmsManagementSubscriptionData *******************/

func selectUdmSdmClient(ctx *context.Context) (cli *udmSdmClient.Client, err error) {
	log.Enter(log.FUNCTIONAL, nil, nil, "selectUdmSdmClient")
	defer func() { log.Exit(log.FUNCTIONAL, nil, nil, "selectUdmSdmClient", err) }()

	udmAddr, err := discoverUdmFromNrf(ctx, "nudm-sdm", "")
	if err != nil {
		log.Error(log.FUNCTIONAL, nil, nil,
			"selectUdmSdmClient: UDM SDM discovery failed, err=%v", err)
		common.RaiseNfDiscoveryFailedEvent(EventModels.PlmnID(GCfgInfo.PlmnIDs[0]),
			EventModels.NfTypeUdm, EventModels.ServiceNamenudmSdm)
		return cli, err
	}

	gPeerNode.UdmPeerInfoLock.RLock()
	sdmInfo, exist := gPeerNode.UdmSdmPeerInfo[udmAddr]
	gPeerNode.UdmPeerInfoLock.RUnlock()
	if exist {
		return sdmInfo.UdmSdmCli, nil
	}

	BasePath := "/nudm-sdm/v2"
	var config baseClient.Config
	config.BaseURL = fmt.Sprintf(common.GlbSbiHTTPScheme+"://%v%v", udmAddr, BasePath)
	if GCfgInfo.RoamOutConfig.SeppInfo != nil {
		config.ProxyAddr = GCfgInfo.RoamOutConfig.SeppInfo.SeppAddress.Fqdn
	}
	cfg := &config
	sdmInfo.UdmSdmCli = udmSdmClient.NewEmptyClient(common.UdmSDMClient, cfg)

	gPeerNode.UdmPeerInfoLock.Lock()
	gPeerNode.UdmSdmPeerInfo[udmAddr] = sdmInfo
	gPeerNode.UdmPeerInfoLock.Unlock()

	return sdmInfo.UdmSdmCli, nil
}

/*********** UDM UECM PEER INFO — for Nudm_UECM RegisterSmsf / DeregisterSmsf *******************/

func selectUdmUecmClient(ctx *context.Context) (cli *udmUecmClient.Client, err error) {
	log.Enter(log.FUNCTIONAL, nil, nil, "selectUdmUecmClient")
	defer func() { log.Exit(log.FUNCTIONAL, nil, nil, "selectUdmUecmClient", err) }()

	udmAddr, err := discoverUdmFromNrf(ctx, "nudm-uecm", "")
	if err != nil {
		log.Error(log.FUNCTIONAL, nil, nil,
			"selectUdmUecmClient: UDM UECM discovery failed, err=%v", err)
		common.RaiseNfDiscoveryFailedEvent(EventModels.PlmnID(GCfgInfo.PlmnIDs[0]),
			EventModels.NfTypeUdm, EventModels.ServiceNamenudmUecm)
		return cli, err
	}

	gPeerNode.UdmPeerInfoLock.RLock()
	uecmInfo, exist := gPeerNode.UdmUecmPeerInfo[udmAddr]
	gPeerNode.UdmPeerInfoLock.RUnlock()
	if exist {
		return uecmInfo.UdmUecmCli, nil
	}

	BasePath := "/nudm-uecm/v1"
	var config baseClient.Config
	config.BaseURL = fmt.Sprintf(common.GlbSbiHTTPScheme+"://%v%v", udmAddr, BasePath)
	if GCfgInfo.RoamOutConfig.SeppInfo != nil {
		config.ProxyAddr = GCfgInfo.RoamOutConfig.SeppInfo.SeppAddress.Fqdn
	}
	cfg := &config
	uecmInfo.UdmUecmCli = udmUecmClient.NewEmptyClient(common.UdmUECMClient, cfg)

	gPeerNode.UdmPeerInfoLock.Lock()
	gPeerNode.UdmUecmPeerInfo[udmAddr] = uecmInfo
	gPeerNode.UdmPeerInfoLock.Unlock()

	return uecmInfo.UdmUecmCli, nil
}

func smsfRegistrationPlmnID(reqCtx SMServiceModels.UeSmsContextData) (udmUecmModels.PlmnID, error) {
	if len(reqCtx.Guamis) > 0 {
		plmnID := reqCtx.Guamis[0].PlmnId
		return udmUecmModels.PlmnID{Mcc: plmnID.Mcc, Mnc: plmnID.Mnc}, nil
	}
	if len(GCfgInfo.PlmnIDs) > 0 {
		plmnID := GCfgInfo.PlmnIDs[0]
		if plmnID.Mcc != "" && plmnID.Mnc != "" {
			return udmUecmModels.PlmnID{Mcc: plmnID.Mcc, Mnc: plmnID.Mnc}, nil
		}
	}
	return udmUecmModels.PlmnID{}, errors.New("no PLMN available for UDM SMSF registration")
}

func registerSmsfWithUdm(ctx context.Context, cli *udmUecmClient.Client, supi string,
	accessType SMServiceModels.AccessType, registration udmUecmModels.SmsfRegistration,
) (*udmUecmClient.Response, error) {
	switch accessType {
	case SMServiceModels.AccessType3GppAccess:
		return cli.Model3GppSmsfRegistration(ctx, supi, nil, registration)
	case SMServiceModels.NON_3_GPP_ACCESS:
		return cli.Non3GppSmsfRegistration(ctx, supi, nil, registration)
	default:
		return nil, fmt.Errorf("unsupported SMSF access type %q", accessType)
	}
}

func deregisterSmsfWithUdm(ctx context.Context, cli *udmUecmClient.Client, supi string,
	accessType SMServiceModels.AccessType,
) (*udmUecmClient.Response, error) {
	switch accessType {
	case SMServiceModels.AccessType3GppAccess:
		return cli.Model3GppSmsfDeregistration(ctx, nil, nil, supi, nil)
	case SMServiceModels.NON_3_GPP_ACCESS:
		return cli.Non3GppSmsfDeregistration(ctx, nil, nil, supi, nil)
	default:
		return nil, fmt.Errorf("unsupported SMSF access type %q", accessType)
	}
}

func GetNrfProxyClient() (cli *nrfclient.Client, err error) {
	log.Enter(log.FUNCTIONAL, nil, nil, "GetNrfProxyClient")
	defer func() { log.Exit(log.FUNCTIONAL, nil, nil, "GetNrfProxyClient", err) }()

	if gPeerNode.NrfProxyPeerInfo.Cli != nil {
		cli = gPeerNode.NrfProxyPeerInfo.Cli
		return cli, nil
	}
	nrfProxyName := env.GetString("SMSF_NRF_PROXY_ADDRESS", GCfgInfo.PeerAddrs[string(cfgmodel.ServiceNameNrfproxy)])
	addrArr := util.SplitStringAtLastOccurence(nrfProxyName, ":")
	if len(addrArr) >= common.TWO {
		portInt, _ := strconv.Atoi(addrArr[1])
		portInt++
		port := strconv.Itoa(portInt)
		nrfProxyName = addrArr[0] + ":" + port
	}
	apiRootStr := common.GlbSbiHTTPScheme + "://" + nrfProxyName
	gPeerNode.NrfProxyPeerInfo.HTTPInfo.APIRoot = apiRootStr
	var config baseClient.Config
	config.BaseURL = fmt.Sprintf("%v://%v/nnrfproxy-nf/v1", common.GlbSbiHTTPScheme, nrfProxyName)
	cfg := &config
	cli = nrfclient.NewEmptyClient(common.NrfProxyClient, cfg)
	gPeerNode.NrfProxyPeerInfo.Cli = cli
	log.Brief(log.FUNCTIONAL, nil, nil, "nrf-proxy selected :: name=%v", nrfProxyName)
	return cli, nil
}

func discoverUdmFromNrf(ctx *context.Context, udmServiceName string,
	routingInd string) (udmServiceAddr string, err error) {
	log.Enter(log.FUNCTIONAL, nil, nil, "discoverUdmFromNrf")
	defer func() {
		log.Exit(log.FUNCTIONAL, nil, nil, "discoverUdmFromNrf", err)
	}()
	if GetInMemoryFlagVal() {
		udmServiceAddr = GCfgInfo.PeerAddrs[string(cfgmodel.ServiceNameUdm)]
		udmServiceAddr, _ = db.IncrementPort(udmServiceAddr)
		SetUdmServiceAddr(udmServiceAddr)
		return udmServiceAddr, err
	}

	if udmServiceAddr = GetUdmServiceAddr(); udmServiceAddr == "" {
		nrfCli, err := GetNrfProxyClient()
		if err != nil {
			errMsg := fmt.Sprintf("Discover UDM=Failed, serviceName=%v, reason=%+v", udmServiceName, err)
			log.Error(log.FUNCTIONAL, nil, nil,
				"discoverUdmFromNrf: NRF proxy client creation failed, serviceName=%v, err=%v",
				udmServiceName, err)
			err = errors.New(errMsg)
			return udmServiceAddr, err
		}

		var targetPlmnList []nrfmodel.PlmnID
		for _, plmnID := range GCfgInfo.PlmnIDs {
			targetPlmnList = append(targetPlmnList, nrfmodel.PlmnID(plmnID))
		}

		searchNfParams := nrfclient.SearchNfInstancesOpts{
			RequesterNfType: nrfmodel.NfTypeSmsf,
			ServiceNames:    []nrfmodel.ServiceName{nrfmodel.ServiceName(udmServiceName)},
			TargetNfType:    nrfmodel.NfTypeUdm,
			TargetPlmnList:  targetPlmnList,
		}

		if routingInd != "" {
			searchNfParams.RoutingIndicator = &routingInd
		}

		spanC, goCtxt := log.StartSpanFromContext(*ctx, "Consumer: SearchNfInstances")
		defer log.FinishSpan(spanC)

		resp, err := nrfCli.SearchNfInstances(goCtxt, &searchNfParams, nil)
		if err != nil {
			respDesp := "failed while calling nrf client for SearchNfInstances"
			log.Error(log.FUNCTIONAL, nil, nil,
				"discoverUdmFromNrf: SearchNfInstances failed, serviceName=%v, err=%v",
				udmServiceName, err)
			common.RaiseHTTPPeerNotRespondingEvent(string(EventModels.NfTypeUdm),
				string(EventModels.MicroServicenausfNrfproxy), respDesp)
			errMsg := fmt.Sprintf("op=discoverUdmFromNrf, error=%v", err)
			err = errors.New(errMsg)
			return udmServiceAddr, err
		}
		if resp.StatusCode != http.StatusOK {
			errMsg := fmt.Sprintf("op=discoverUdmFromNrf, recvRespCode=%v, expected=200", resp.StatusCode)
			log.Error(log.FUNCTIONAL, nil, nil,
				"discoverUdmFromNrf: unexpected HTTP response, serviceName=%v, recvRespCode=%v, expected=200",
				udmServiceName, resp.StatusCode)
			err = errors.New(errMsg)
			return udmServiceAddr, err
		}
		data := resp.Body.(nrfmodel.SearchResult)
		log.Debug(log.FUNCTIONAL, nil, nil, "discoverUdmFromNrf :: respBody=%+v", data)
		if len(data.NfInstances) == 0 {
			errMsg := fmt.Sprintf("op=discoverUdmFromNrf, udmServiceName=%v, reason=empty search result from NRF",
				udmServiceName)
			log.Error(log.FUNCTIONAL, nil, nil,
				"discoverUdmFromNrf: empty NF instances in search result, serviceName=%v", udmServiceName)
			err = errors.New(errMsg)
			return udmServiceAddr, err
		}

		for _, nfService := range data.NfInstances[0].NfServices {
			if string(nfService.ServiceName) == udmServiceName {
				switch {
				case len(nfService.Fqdn) != 0:
					udmServiceAddr = nfService.Fqdn
				case len(nfService.IPEndPoints) != 0:
					if nfService.IPEndPoints[0].Ipv6Address != "" {
						udmServiceAddr = "[" + nfService.IPEndPoints[0].Ipv6Address + "]:" +
							strconv.FormatUint(uint64(nfService.IPEndPoints[0].Port), TEN)
					} else {
						udmServiceAddr = nfService.IPEndPoints[0].Ipv4Address + ":" +
							strconv.FormatUint(uint64(nfService.IPEndPoints[0].Port), TEN)
					}
				default:
					errMsg := "op=discoverUdmFromNrf,reason=neither Fqdn nor IP Endpoints in search result"
					log.Error(log.FUNCTIONAL, nil, nil,
						"discoverUdmFromNrf: no valid endpoint found for UDM service, serviceName=%v",
						udmServiceName)
					err = errors.New(errMsg)
					return udmServiceAddr, err
				}
				SetUdmServiceAddr(udmServiceAddr)
			}
		}
		if len(udmServiceAddr) == 0 {
			errMsg := fmt.Sprintf("op=discoverUdmFromNrf, udmServiceName=%v, reason=serviceName not present", udmServiceName)
			log.Error(log.FUNCTIONAL, nil, nil,
				"discoverUdmFromNrf: UDM service name not found in NRF response, serviceName=%v", udmServiceName)
			err = errors.New(errMsg)
			return udmServiceAddr, err
		}
	}

	log.Debug(log.FUNCTIONAL, nil, nil, "discoverUdmFromNrf :: udmServiceName=%v, udmServiceAddr=%v",
		udmServiceName, udmServiceAddr)

	discoverAccessFromNrf(ctx, udmServiceName, nrfmodel.NfTypeUdm)

	return udmServiceAddr, nil
}

func discoverAccessFromNrf(ctx *context.Context, destServiceName string, destNfType nrfmodel.NfType) {
	ValidateOAuthReq := env.GetString("OAUTH2_SUPPORT", "NO")

	if ValidateOAuthReq == Yes {

		var accessTokenReq nrfmodel.AccessTokenReq
		var plmnID nrfmodel.PlmnID
		accessTokenReq.GrantType = "client_credentials"
		accessTokenReq.NfInstanceID = GetInstanceID()
		accessTokenReq.NfType = nrfmodel.NfTypeSmsf
		accessTokenReq.Scope = destServiceName
		accessTokenReq.TargetNfType = destNfType
		plmnID = nrfmodel.PlmnID(GCfgInfo.PlmnIDs[0])
		accessTokenReq.RequesterPlmn = &plmnID
		accessTokenReq.TargetPlmn = &plmnID

		mapValues, _ := oauth2EncDec.EncodeAuthReq(accessTokenReq)
		log.Debug(log.FUNCTIONAL, nil, nil, "discoverAccessTokenFromNrf :: destServiceName=%v, destNfType=%v, mapValue=%v",
			destServiceName, destNfType, mapValues)

		nrfCli, err := GetNrfProxyClient()

		if err != nil {
			log.Error(log.FUNCTIONAL, nil, nil,
				"discoverAccessFromNrf: NRF proxy client creation failed, serviceName=%v, err=%v",
				destServiceName, err)
			log.Brief(log.FUNCTIONAL, nil, nil, " GetNrfProxyCli=Failed, serviceName=%v, reason=%+v", destServiceName, err)
			return
		}

		spanC, goCtxt := log.StartSpanFromContext(*ctx, "Consumer: AccessTokenRequest")
		defer log.FinishSpan(spanC)

		resp, err := nrfCli.AccessTokenRequest(goCtxt, nil, nil, nil, mapValues)
		if err != nil {
			log.Error(log.FUNCTIONAL, nil, nil,
				"discoverAccessFromNrf: AccessTokenRequest failed, serviceName=%v, destNfType=%v, err=%v",
				destServiceName, destNfType, err)
			log.Brief(log.FUNCTIONAL, nil, nil, " GetAccessToken=Failed, serviceName=%v, reason=%+v",
				destServiceName, err)
			return
		}

		if resp.StatusCode != http.StatusOK {
			log.Error(log.FUNCTIONAL, nil, nil,
				"discoverAccessFromNrf: AccessTokenRequest returned non-200, serviceName=%v, statusCode=%v",
				destServiceName, resp.StatusCode)
			log.Brief(log.FUNCTIONAL, nil, nil, " GetAccessToken=Failed, serviceName=%v, statusCode=%+v",
				destServiceName, resp.StatusCode)
			return
		}

		data := resp.Body.(nrfmodel.AccessTokenRsp)
		log.Debug(log.FUNCTIONAL, nil, nil, "discoverAccesTokenFromNrf :: respBody=%+v", data)
		*ctx = context.WithValue(*ctx, baseClient.ContextAccessToken, data.AccessToken) //nolint
	}
}

func GetUdmServiceAddr() string {
	return gPeerNode.UdmServiceAddr
}

func SetUdmServiceAddr(udmAddr string) {
	gPeerNode.UdmServiceAddr = udmAddr
}

func SmsfSelfInstanceId() string {
	return GetInstanceID()
}

func apiRoot(req *http.Request) string {
	scheme := "http"
	if req.TLS != nil {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, req.Host)
}
