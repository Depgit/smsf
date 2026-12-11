// Copyright © 2026 Altran Technologies, a part of Capgemini Group.

// Package cfgnotification handles configuration change notifications for AUSF SoR Protection service.
package cfgnotification

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"

	"ViNGC/common/encdec"
	"ViNGC/common/log"
	cfgcli "ViNGC/common/rest/NFConfiguration/client"
	NFCfgModels "ViNGC/common/rest/NFConfiguration/models"
)

// CfgSubscriptionType ...
type CfgSubscriptionType string

// SubscriptionType ...
const (
	SubscriptionTypeSubscribe        CfgSubscriptionType = "SUBSCRIBE"
	SubscriptionTypeRefreshSubscribe CfgSubscriptionType = "RESUBSCRIBE"
	SubscriptionTypeUnSubscribe      CfgSubscriptionType = "UNSUBSCRIBE"
)

// NfcmSubscriptionHandler function handles subscription services based on subscription type
//
// Input:
//   - cli: Pointer to config client
//   - SubscriptionType: type(subscribe/resubscribe/unsubscribe)
//   - cfgSubsData: The data to be used for subscription handling
//
// Return:
//   - cErr: custom error if any
func NfcmSubscriptionHandler(cli *cfgcli.Client, subsType CfgSubscriptionType,
	cfgSubsData NFCfgModels.ConfigDataSubscriptions) (data NFCfgModels.ConfigDataSubscriptions, cErr error) {
	log.Enter(log.FUNCTIONAL, nil, nil, "NfcmSubscriptionHandler")
	defer func() { log.Exit(log.FUNCTIONAL, nil, nil, "NfcmSubscriptionHandler", cErr) }()
	switch subsType {
	case SubscriptionTypeSubscribe:
		// nolint:exhaustruct
		nfcmSubs := NFCfgModels.ConfigDataSubscriptions{
			CallbackReference:     cfgSubsData.CallbackReference,
			MonitoredResourceUris: cfgSubsData.MonitoredResourceUris,
			ServiceName:           cfgSubsData.ServiceName,
			OperatorIdentifier:    cfgSubsData.OperatorIdentifier,
			ExpiryTimer:           "",
			SubscriptionID:        "",
		}
		resp, err := cli.CreateSubscriptions(context.TODO(), nil, nfcmSubs)
		if err != nil {
			errMsg := fmt.Sprintf("op=nfcmSubscription, error=%v", err)
			cErr = errors.New(errMsg)
			return data, cErr
		}
		if resp.StatusCode != http.StatusCreated {
			errMsg := fmt.Sprintf("op=nfcmSubscription, recvRespCode=%v, expected=201", resp.StatusCode)
			cErr = errors.New(errMsg)
			return data, cErr
		}
		data = resp.Body.(NFCfgModels.ConfigDataSubscriptions)
		return data, nil

	case SubscriptionTypeRefreshSubscribe:
		resp, err := cli.ModifyConfigSubscriptions(context.TODO(),
			cfgSubsData.SubscriptionID, nil, cfgSubsData)
		if err != nil {
			errMsg := fmt.Sprintf("op=nfcmRefreshSubscription, error=%v", err)
			cErr = errors.New(errMsg)
			return data, cErr
		}
		if resp.StatusCode != http.StatusOK {
			errMsg := fmt.Sprintf("op=nfcmRefreshSubscription, recvRespCode=%v, expected=204", resp.StatusCode)
			cErr = errors.New(errMsg)
			return data, cErr
		}
		log.Info(log.FUNCTIONAL, "nil", "nil", "NfcmSubscriptionHandler :: respCode=%+v, respBody=%+v",
			resp.StatusCode, resp.Body)

		data = resp.Body.(NFCfgModels.ConfigDataSubscriptions)
		if data.SubscriptionID != cfgSubsData.SubscriptionID {
			errMsg := fmt.Sprintf("op=nfcmRefreshSubscription, recvSubsIde=%v, expectedSubsId=%v",
				data.SubscriptionID, cfgSubsData.SubscriptionID)
			cErr = errors.New(errMsg)
			return data, cErr
		}
		return data, nil
	case SubscriptionTypeUnSubscribe:
		log.Debug(log.FUNCTIONAL, nil, nil, "SubscriptionTypeUnSubscribe =%+v", SubscriptionTypeUnSubscribe)
	}
	return data, nil
}

// DecryptLicenseParam ...
// Input:
//   - encryptedData: Name of an API whose calling
//
// Return:
//   - LicenseParam : licenseParam
//   - err: return error if any
func DecryptLicenseParam(encryptedData []byte) (NFCfgModels.LicenseParam, error) {
	var (
		licenseParam NFCfgModels.LicenseParam
		err          error
	)
	log.Enter(log.FUNCTIONAL, nil, nil, "DecryptLicenseParam")

	defer func() {
		log.Exit(log.FUNCTIONAL, nil, nil, "DecryptLicenseParam", err)
	}()
	decData, err := encdec.Decrypt(encryptedData)
	if err != nil {
		log.Error(log.FUNCTIONAL, 0, 0, "failed to decrypt data")
		return licenseParam, err
	}
	err = json.Unmarshal(decData, &licenseParam)
	if err != nil {
		log.Error(log.FUNCTIONAL, 0, 0, "failed to unmarshal into licenseParam struct")
		return licenseParam, err
	}
	return licenseParam, nil
}

// ProcessChngItemNGetLicParam ...
// Input:
//   - changeItemArray: []ChangeItems
//
// Return:
//   - LicenseParam : licenseParam
//   - err: return error if any
func ProcessChngItemNGetLicParam(changeItemArray []NFCfgModels.ChangeItem) (NFCfgModels.LicenseParam, error) {
	var (
		err          error
		licenseParam NFCfgModels.LicenseParam
	)
	log.Enter(log.FUNCTIONAL, nil, nil, "ProcessChngItemNGetLicParam")

	defer func() {
		log.Exit(log.FUNCTIONAL, nil, nil, "ProcessChngItemNGetLicParam", err)
	}()

	for _, changeItems := range changeItemArray {
		strVal, ok := (changeItems.NewValue).(string)
		if !ok {
			log.Error(log.FUNCTIONAL, 0, 0, "type assertion failed")
			return licenseParam, err
		}
		byteData, err := hex.DecodeString(strVal)
		if err != nil {
			log.Error(log.FUNCTIONAL, 0, 0, "strToByte conversion failed")
			return licenseParam, err
		}
		licenseParam, err = DecryptLicenseParam(byteData)
		if err != nil {
			return licenseParam, err
		}
	}
	return licenseParam, nil

}

// GetLocalIP returns the non loopback local IP of the host.
func GetLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		log.Error(log.FUNCTIONAL, nil, nil, "net.InterfaceAddrs nil=%+v", err)
		return ""
	}
	for _, address := range addrs {
		// check the address type and if it is not a loopback the display it
		if ipnet, ok := address.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				log.Debug(log.FUNCTIONAL, nil, nil, "Valid IPV4Addr found =%+v", ipnet.IP.String())
				return ipnet.IP.String()
			} else if ipnet.IP.IsGlobalUnicast() {
				ipv6Addr := fmt.Sprintf("[%v]", ipnet.IP.String())
				log.Debug(log.FUNCTIONAL, nil, nil, "Valid IPV6Addr found =%+v", ipv6Addr)
				return ipv6Addr
			}
		}
	}
	return ""
}
