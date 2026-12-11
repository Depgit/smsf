package handler

import (
	"fmt"
	"regexp"

	"github.com/google/uuid"
)

const (
	FailedValidateParameter = "failed to validate the parameter(%v)"
	FailedTypeCaseParameter = "failed to typecase the parameter(%v)"
	MaxRelayServiceCode     = uint32(16777215)
)

func Validate(param string, value interface{}) (valid bool, err error) {
	switch param {
	case "NfInstanceId":
		stringVal, ok := value.(string)
		if !ok {
			return false, fmt.Errorf(FailedTypeCaseParameter, param)
		}
		if _, err := uuid.Parse(stringVal); err != nil {
			return false, fmt.Errorf(FailedValidateParameter, param)
		}
	case "RelayServiceCode":
		intVal, ok := value.(uint32)
		if !ok {
			return false, fmt.Errorf(FailedTypeCaseParameter, param)
		}
		if intVal > MaxRelayServiceCode {
			return false, fmt.Errorf(FailedValidateParameter, param)
		}
	case "sst":
		_, ok := value.(uint8)
		if !ok {
			return false, fmt.Errorf(FailedTypeCaseParameter, param)
		}
	case "Ipv6Addr":
		return handleIpv6Address(param, value)
	default:
		return handleDefaultCase(param, value)
	}
	return true, nil
}

func handleIpv6Address(param string, value interface{}) (bool, error) {
	stringVal, ok := value.(string)
	if !ok {
		return false, fmt.Errorf(FailedTypeCaseParameter, param)
	}

	matched, err := regexp.MatchString(
		`^((:|(0?|([1-9a-f][0-9a-f]{0,3}))):)((0?|([1-9a-f][0-9a-f]{0,3})):){0,6}(:|(0?|([1-9a-f][0-9a-f]{0,3})))$`,
		stringVal,
	)
	if err != nil || !matched {
		return false, fmt.Errorf(FailedValidateParameter, param)
	}

	matched, err = regexp.MatchString(
		`^((([^:]+:){7}([^:]+))|((([^:]+:)*[^:]+)?::(([^:]+:)*[^:]+)?))$`,
		stringVal,
	)
	if err != nil || !matched {
		return false, fmt.Errorf(FailedValidateParameter, param)
	}

	return true, nil
}

func handleDefaultCase(param string, value interface{}) (bool, error) {
	validateMap := map[string]string{
		"Supi": `^(imsi-[0-9]{5,15}|nai-.+|gci-.+|gli-.+)$`,
		"Suci": `^(suci-(0-[0-9]{3}-[0-9]{2,3}|[1-7]-.+)-[0-9]{1,4}-(0-0-.+|` +
			`[a-fA-F1-9]-([1-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])-[a-fA-F0-9]+)|.+)$`,
		"SupiOrSuci": `^(imsi-[0-9]{5,15}|nai-.+|gli-.+|gci-.+|` +
			`suci-(0-[0-9]{3}-[0-9]{2,3}|[1-7]-.+)-[0-9]{1,4}-(0-0-.+|` +
			`[a-fA-F1-9]-([1-9]|[1-9][0-9]|1[0-9]{2}|2[0-4][0-9]|25[0-5])-[a-fA-F0-9]+)|.+)$`,
		"Pei": `^(imei-[0-9]{15}|imeisv-[0-9]{16}|` +
			`mac((-[0-9a-fA-F]{2}){6})(-untrusted)?|eui((-[0-9a-fA-F]{2}){8}))$`,

		"Mcc":   `^\d{3}$`,
		"Mnc":   `^\d{2,3}$`,
		"CagId": `^[A-Fa-f0-9]{8}$`,
		"Nid":   `^[A-Fa-f0-9]{11}$`,

		"SupportedFeatures": `^[A-Fa-f0-9]*$`,
		"sd":                `^[A-Fa-f0-9]{6}$`,
		"TenantId":          `^[A-Za-z0-9]+$`,

		"traceRef":         `^[0-9]{3}[0-9]{2,3}-[A-Fa-f0-9]{6}$`,
		"routingIndicator": `^[0-9]{1,4}$`,
		"scope":            `^([a-zA-Z0-9_:-]+)( [a-zA-Z0-9_:-]+)*$`,

		"eventList":     `^[A-Fa-f0-9]+$`,
		"interfaceList": `^[A-Fa-f0-9]+$`,
		"neTypeList":    `^[A-Fa-f0-9]+$`,

		"Fqdn": `^([0-9A-Za-z]([-0-9A-Za-z]{0,61}[0-9A-Za-z])?\.)+[A-Za-z]{2,63}\.?$`,
		"Ipv4Addr": `^(([0-9]|[1-9][0-9]|1[0-9][0-9]|2[0-4][0-9]|25[0-5])\.){3}` +
			`([0-9]|[1-9][0-9]|1[0-9][0-9]|2[0-4][0-9]|25[0-5])$`,
	}

	regex, exists := validateMap[param]
	if !exists {
		return true, nil
	}

	stringVal, ok := value.(string)
	if !ok {
		return false, fmt.Errorf(FailedTypeCaseParameter, param)
	}

	if param == "sd" && stringVal == "" {
		return true, nil
	}

	matched, err := regexp.MatchString(regex, stringVal)
	if err != nil || !matched {
		return false, fmt.Errorf(FailedValidateParameter, param)
	}

	return true, nil
}
