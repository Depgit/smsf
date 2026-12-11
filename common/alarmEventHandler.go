// Copyright © 2026 Altran Technologies, a part of Capgemini Group.

//nolint:revive
package common

import (
	db "ViNGC/common/dbdriver"
	"ViNGC/common/env"
	faulthandler "ViNGC/common/faulthandler"
	"ViNGC/common/log"
	Alarm "ViNGC/common/rest/AlarmHandler/models"
	"fmt"
	"sync"
)

var (
	// ActiveAlarmMap stores currently active alarms with their associated data.
	ActiveAlarmMap = make(map[string]interface{})
	// ActiveAlarmMaplock provides thread-safe access to the ActiveAlarmMap in concurrent environments.
	ActiveAlarmMaplock sync.RWMutex
)

// RaiseAlarmMissingMandatoryConfig raises an alarm when mandatory configuration
//
//	is missing for the specified service type.
func RaiseAlarmMissingMandatoryConfig(svcType string) {
	log.Enter(log.FUNCTIONAL, 0, 0, "RaiseAlarmMissingMandatoryConfig")
	defer func() { log.Exit(log.FUNCTIONAL, 0, 0, "RaiseAlarmMissingMandatoryConfig", nil) }()
	alarmTypeMissMandConf := string(Alarm.AlarmIDMissingMandatoryConfig) + ":" + svcType
	var metaDataMissManConf Alarm.MdMissingMandatoryConfig
	var IsAlarmPresent bool
	metaDataMissManConf.APIName = svcType
	ActiveAlarmMaplock.Lock()
	if _, IsAlarmPresent = ActiveAlarmMap[alarmTypeMissMandConf]; !IsAlarmPresent {
		go func() {
			_ = faulthandler.RaiseAlarm(Alarm.AlarmIDMissingMandatoryConfig, metaDataMissManConf)
		}()
		ActiveAlarmMap[alarmTypeMissMandConf] = metaDataMissManConf
	}
	ActiveAlarmMaplock.Unlock()
}

// ClearAlarmMissingMandatoryConfig clears the missing mandatory
//
//	configuration alarm for the specified service type.
func ClearAlarmMissingMandatoryConfig(svcType string) {
	log.Enter(log.FUNCTIONAL, 0, 0, "ClearAlarmMissingMandatoryConfig")
	defer func() { log.Exit(log.FUNCTIONAL, 0, 0, "ClearAlarmMissingMandatoryConfig", nil) }()
	alarmTypeMissMandConf := string(Alarm.AlarmIDMissingMandatoryConfig) + ":" + svcType
	var metaDataMissManConf Alarm.MdMissingMandatoryConfig
	var IsAlarmPresent bool
	metaDataMissManConf.APIName = svcType
	ActiveAlarmMaplock.Lock()
	if _, IsAlarmPresent = ActiveAlarmMap[alarmTypeMissMandConf]; IsAlarmPresent {
		delete(ActiveAlarmMap, alarmTypeMissMandConf)
	}
	go func() {
		_ = faulthandler.ClearAlarm(Alarm.AlarmIDMissingMandatoryConfig, metaDataMissManConf)
	}()
	ActiveAlarmMaplock.Unlock()
}

// RaiseAlarmNfConfigurationDown ...
func RaiseAlarmNfConfigurationDown(reason Alarm.PeerErrorDescription) {
	log.Enter(log.FUNCTIONAL, 0, 0, "RaiseAlarmNfConfigurationDown")
	defer func() { log.Exit(log.FUNCTIONAL, 0, 0, "RaiseAlarmNfConfigurationDown", nil) }()
	alarmTypeNfDown := string(Alarm.AlarmIDNfConfigurationDown)
	var metaDataNfDown Alarm.MdNfConfigurationDown
	var IsAlarmPresent bool
	nfcmName := env.GetString("NFCM_NF_CFG_ADDRESS", "localhost:8080")
	metaDataNfDown.ServiceURL = fmt.Sprintf("%v://%v/nnfcm-nfconfiguration/v2", GlbOamHTTPScheme, nfcmName)
	metaDataNfDown.Reason = reason
	ActiveAlarmMaplock.Lock()
	if _, IsAlarmPresent := ActiveAlarmMap[alarmTypeNfDown]; !IsAlarmPresent {
		ActiveAlarmMap[alarmTypeNfDown] = metaDataNfDown
	}
	ActiveAlarmMaplock.Unlock()
	if !IsAlarmPresent {
		go func() {
			_ = faulthandler.RaiseAlarm(Alarm.AlarmIDNfConfigurationDown, metaDataNfDown)
		}()
	}
}

// ClearAlarmNfConfigurationDown ...
func ClearAlarmNfConfigurationDown() {
	log.Enter(log.FUNCTIONAL, 0, 0, "ClearAlarmNfConfigurationDown")
	defer func() { log.Exit(log.FUNCTIONAL, 0, 0, "ClearAlarmNfConfigurationDown", nil) }()
	alarmTypeNfDown := string(Alarm.AlarmIDNfConfigurationDown)
	ActiveAlarmMaplock.Lock()
	var IsAlarmPresent bool
	if _, IsAlarmPresent = ActiveAlarmMap[alarmTypeNfDown]; IsAlarmPresent {
		delete(ActiveAlarmMap, alarmTypeNfDown)
	}
	var metaDataNfDown Alarm.MdNfConfigurationDown
	nfcmName := env.GetString("NFCM_NF_CFG_ADDRESS", "localhost:8080")
	metaDataNfDown.ServiceURL = fmt.Sprintf("%v://%v/nnfcm-nfconfiguration/v2", GlbOamHTTPScheme, nfcmName)
	go func() {
		_ = faulthandler.ClearAlarm(Alarm.AlarmIDNfConfigurationDown, metaDataNfDown)
	}()
	ActiveAlarmMaplock.Unlock()

}

// RaiseAlarmDbInitFailed ...
func RaiseAlarmDbInitFailed(err error) {
	log.Enter(log.FUNCTIONAL, 0, 0, "RaiseAlarmDbInitFailed")
	defer func() { log.Exit(log.FUNCTIONAL, 0, 0, "RaiseAlarmDbInitFailed", nil) }()
	var IsAlarmPresent bool
	var metaData Alarm.MdDbInitFailed
	switch err {
	case db.ErrDbInitFailed:
		metaData.Reason = Alarm.DbInitFailReasonDbBucketCreationFailed
	case db.ErrDbConnFailed:
		metaData.Reason = Alarm.DbInitFailReasonDbConnectionFailed
	default:
		return
	}

	ActiveAlarmMaplock.Lock()
	if _, IsAlarmPresent = ActiveAlarmMap[string(Alarm.AlarmIDDbInitFailed)]; !IsAlarmPresent {
		ActiveAlarmMap[string(Alarm.AlarmIDDbInitFailed)] = metaData
	}
	ActiveAlarmMaplock.Unlock()
	if !IsAlarmPresent {
		go func() {
			_ = faulthandler.RaiseAlarm(Alarm.AlarmIDDbInitFailed, metaData)
		}()
	}
}

// ClearAlarmDbInitFailed ...
func ClearAlarmDbInitFailed() {
	log.Enter(log.FUNCTIONAL, 0, 0, "ClearAlarmDbInitFailed")
	defer func() { log.Exit(log.FUNCTIONAL, 0, 0, "ClearAlarmDbInitFailed", nil) }()
	var IsAlarmPresent bool
	var metaData Alarm.MdDbInitFailed
	ActiveAlarmMaplock.Lock()
	if _, IsAlarmPresent = ActiveAlarmMap[string(Alarm.AlarmIDDbInitFailed)]; IsAlarmPresent {
		delete(ActiveAlarmMap, string(Alarm.AlarmIDDbInitFailed))
	}
	go func() {
		_ = faulthandler.ClearAlarm(Alarm.AlarmIDDbInitFailed, metaData)
	}()
	ActiveAlarmMaplock.Unlock()
}
