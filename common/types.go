// Copyright © 2026 Altran Technologies, a part of Capgemini Group.

//nolint:revive
package common

// PeerClient Names.
const (
	UdsfClient     string = "client-udsf"
	NfcClient      string = "client-nfc"
	NfmClient      string = "client-nfm"
	NfsClient      string = "client-nfs"
	AmfUehClient   string = "client-amf-ueh"
	TimerClient    string = "client-timer"
	IDAlloClient   string = "client-idallocator"
	UdrDRClient    string = "client-udr-dr"
	AusfUEAUClient string = "client-ausf-ueau"
	AusfUPUClient  string = "client-ausf-upu"
	AusfSORClient  string = "client-ausf-sor"
	SmsfSMSClient  string = "client-smsf-sms"
	UdmSDMClient   string = "client-udm-sdm"
	UdmUEAUClient  string = "client-udm-ueau"
	UdmUECMClient  string = "client-udm-uecm"
	NrfProxyClient string = "client-nrfProxy"
	AlarmClient    string = "client-alarmhandler"
	EventClient    string = "client-eventhandler"
	MaxIntSixteen         = 9223372036854775807
	TWO                   = 2
	TEN                   = 10
	EIGHT                 = 8
	SIXTEEN               = 16
)

// These variables store authentication and connection configuration settings for the service,
// including OAuth validation, HTTP scheme, PKI status, and service/tenant identifiers.
var (
	// ValidateOAuthReq represents the OAuth request validation configuration.
	ValidateOAuthReq string
	// GlbOamHTTPScheme defines the global HTTP scheme used for communications.
	GlbOamHTTPScheme = "http"
	GlbSbiHTTPScheme = "http"
	// ServiceID represents the unique identifier for the service.
	ServiceID string
	// TenantID represents the unique identifier for the tenant.
	TenantID string
)
