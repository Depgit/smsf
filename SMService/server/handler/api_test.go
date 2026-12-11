package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"ViNGC/common/rate"
	cfgClient "ViNGC/common/rest/NFConfiguration/client"
	cfgModels "ViNGC/common/rest/NFConfiguration/models"
	nrfClient "ViNGC/common/rest/NRFProxy/client"
	nrfModels "ViNGC/common/rest/NRFProxy/models"
	sdmClient "ViNGC/common/rest/SDM/client"
	"ViNGC/common/rest/SMService/models"
	StatsModels "ViNGC/common/rest/Statistics/models"
	udsfClient "ViNGC/common/rest/UDSF/client"
	uecmClient "ViNGC/common/rest/UECM/client"
	baseClient "ViNGC/common/rest/client"
	"ViNGC/smsf/common"

	"github.com/gorilla/mux"
)

const testSupi = "imsi-001010000000001"

func TestMain(m *testing.M) {
	_ = os.Setenv("PLATFORM", "VM")
	_ = os.Setenv("OAUTH2_SUPPORT", "NO")
	_ = os.Setenv("NO_PROXY", "*")
	_ = os.Setenv("no_proxy", "*")
	os.Exit(m.Run())
}

type fakePeers struct {
	mu                 sync.Mutex
	contexts           map[string]json.RawMessage
	udmRegistrationURI string
	registrationBody   map[string]interface{}
	udmDeregistration  string
}

func newFakePeers(initial map[string]json.RawMessage) *fakePeers {
	return &fakePeers{contexts: initial}
}

func (p *fakePeers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/nudsf/v1/":
		p.serveUDSF(w, r)
	case strings.HasPrefix(r.URL.Path, "/nudm-sdm/v2/"):
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"moSmsSubscribed":true,"mtSmsSubscribed":true}`)
	case strings.HasPrefix(r.URL.Path, "/nudm-uecm/v1/"):
		p.serveUECM(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p *fakePeers) serveUDSF(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("keys")
	p.mu.Lock()
	defer p.mu.Unlock()

	switch r.Method {
	case http.MethodGet:
		value, found := p.contexts[key]
		w.Header().Set("Content-Type", "application/json")
		if !found {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"respCode":"NoError","data":[]}`)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"respCode": "NoError",
			"data": []interface{}{
				map[string]json.RawMessage{
					"key":   mustJSON(key),
					"value": value,
				},
			},
		})
	case http.MethodPut:
		var values []struct {
			Key   string          `json:"key"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&values); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for _, value := range values {
			p.contexts[value.Key] = value.Value
		}
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		delete(p.contexts, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (p *fakePeers) serveUECM(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if r.Method == http.MethodPut {
		p.udmRegistrationURI = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&p.registrationBody); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(p.registrationBody)
		return
	}
	if r.Method == http.MethodDelete {
		p.udmDeregistration = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func mustJSON(value interface{}) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func setupHandlerTest(t *testing.T, initial map[string]json.RawMessage) (*httptest.Server, *fakePeers) {
	t.Helper()
	peers := newFakePeers(initial)
	server := httptest.NewServer(h2c.NewHandler(peers, &http2.Server{}))
	t.Cleanup(server.Close)

	address := strings.TrimPrefix(server.URL, "http://")
	common.GlbSbiHTTPScheme = "http"
	common.GlbOamHTTPScheme = "http"
	common.OperatorID = cfgModels.OperatorIdentifier{TenantID: "test-tenant", ServiceID: "test-service"}

	GCfgInfo = CfgInfo{
		InstanceID: "123e4567-e89b-12d3-a456-426614174000",
		PlmnIDs:    []cfgModels.PlmnID{{Mcc: "001", Mnc: "01"}},
		PeerAddrs:  map[string]string{string(cfgModels.ServiceNameUdsf): address},
	}
	MsgLimiter = rate.NewLimiter("smsf-test", 1000, 1000)
	SmsfContextPostStatsChan = make(chan StatsModels.SmsfContextStatsOperations, 128)

	gPeerNode.UdsfPeerInfo = UdsfPeerInfo{}
	gPeerNode.UdmServiceAddr = address
	gPeerNode.UdmSdmPeerInfo = make(map[string]UdmSdmPeerInfo)
	gPeerNode.UdmUecmPeerInfo = make(map[string]UdmUecmPeerInfo)
	gPeerNode.NrfProxyPeerInfo = NrfProxyPeerInfo{}

	udsfCli, err := udsfClient.NewClient(common.UdsfClient, &baseClient.Config{BaseURL: server.URL + "/nudsf"})
	if err != nil {
		t.Fatal(err)
	}
	sdmCli, err := sdmClient.NewClient(common.UdmSDMClient, &baseClient.Config{BaseURL: server.URL + "/nudm-sdm/v2"})
	if err != nil {
		t.Fatal(err)
	}
	uecmCli, err := uecmClient.NewClient(common.UdmUECMClient, &baseClient.Config{BaseURL: server.URL + "/nudm-uecm/v1"})
	if err != nil {
		t.Fatal(err)
	}
	gPeerNode.UdsfPeerInfo = UdsfPeerInfo{UdsfCli: udsfCli}
	gPeerNode.UdmSdmPeerInfo[address] = UdmSdmPeerInfo{UdmSdmCli: sdmCli}
	gPeerNode.UdmUecmPeerInfo[address] = UdmUecmPeerInfo{UdmUecmCli: uecmCli}

	return server, peers
}

func invokeHandler(t *testing.T, handler http.HandlerFunc, method, contentType string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://smsf.test/nsmsf-sms/v2/ue-contexts/"+testSupi, body)
	req.Header.Set("Content-Type", contentType)
	req = mux.SetURLVars(req, map[string]string{"supi": testSupi})
	recorder := httptest.NewRecorder()
	handler(recorder, req)
	return recorder
}

func makeMultipartRequest(t *testing.T, jsonBody string, binaryBody []byte) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	jsonHeader := make(textproto.MIMEHeader)
	jsonHeader.Set("Content-Type", "application/json")
	jsonPart, err := writer.CreatePart(jsonHeader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(jsonPart, jsonBody); err != nil {
		t.Fatal(err)
	}

	binaryHeader := make(textproto.MIMEHeader)
	binaryHeader.Set("Content-Type", "application/vnd.3gpp.sms")
	binaryHeader.Set("Content-ID", "<pdu-1>")
	binaryPart, err := writer.CreatePart(binaryHeader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = binaryPart.Write(binaryBody); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body, writer.FormDataContentType()
}

func TestActivateUEContextAPI(t *testing.T) {
	server, peers := setupHandlerTest(t, map[string]json.RawMessage{})
	body := `{"supi":"` + testSupi + `","amfId":"amf-test","accessType":"3GPP_ACCESS"}`
	response := invokeHandler(t, ActivateUEContextAPIServiceLogic, http.MethodPut, "application/json", strings.NewReader(body))

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if got, want := response.Header().Get("Location"), "http://smsf.test/nsmsf-sms/v2/ue-contexts/"+testSupi; got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}

	peers.mu.Lock()
	defer peers.mu.Unlock()
	if got, want := peers.udmRegistrationURI, "/nudm-uecm/v1/"+testSupi+"/registrations/smsf-3gpp-access"; got != want {
		t.Fatalf("UDM registration path = %q, want %q", got, want)
	}
	if peers.registrationBody["smsfInstanceId"] != GCfgInfo.InstanceID {
		t.Fatalf("UDM registration instance ID = %v", peers.registrationBody["smsfInstanceId"])
	}
	if _, found := peers.contexts["SMSF:"+testSupi]; !found {
		t.Fatalf("activated context was not stored in UDSF at %s", server.URL)
	}
}

func TestDeactivateUEContextAPI(t *testing.T) {
	stored := mustJSON(map[string]interface{}{
		"supi":       testSupi,
		"amfId":      "amf-test",
		"accessType": "3GPP_ACCESS",
	})
	_, peers := setupHandlerTest(t, map[string]json.RawMessage{"SMSF:" + testSupi: stored})
	response := invokeHandler(t, DeactivateUEContextAPIServiceLogic, http.MethodDelete, "", nil)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusNoContent, response.Body.String())
	}
	if got, want := peers.udmDeregistration, "/nudm-uecm/v1/"+testSupi+"/registrations/smsf-3gpp-access"; got != want {
		t.Fatalf("UDM deregistration path = %q, want %q", got, want)
	}
	if _, found := peers.contexts["SMSF:"+testSupi]; found {
		t.Fatal("deactivated context remains in UDSF")
	}
}

func TestUpdateActiveUEContextAPI(t *testing.T) {
	stored := mustJSON(map[string]interface{}{
		"supi":       testSupi,
		"amfId":      "amf-test",
		"accessType": "3GPP_ACCESS",
		"ueTimeZone": "+00:00",
	})
	_, peers := setupHandlerTest(t, map[string]json.RawMessage{"SMSF:" + testSupi: stored})
	body := `[{"op":"replace","path":"/ueTimeZone","value":"+05:30"}]`
	response := invokeHandler(t, UpdateActiveUEContextAPIServiceLogic, http.MethodPatch,
		"application/json-patch+json", strings.NewReader(body))

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusNoContent, response.Body.String())
	}
	var updated map[string]interface{}
	if err := json.Unmarshal(peers.contexts["SMSF:"+testSupi], &updated); err != nil {
		t.Fatal(err)
	}
	if got := updated["ueTimeZone"]; got != "+05:30" {
		t.Fatalf("stored ueTimeZone = %v, want +05:30", got)
	}
}

func TestUplinkSMSAPI(t *testing.T) {
	stored := mustJSON(map[string]interface{}{"supi": testSupi, "accessType": "3GPP_ACCESS"})
	setupHandlerTest(t, map[string]json.RawMessage{"SMSF:" + testSupi: stored})
	body, contentType := makeMultipartRequest(t,
		`{"smsRecordId":"record-1","smsPayload":{"contentId":"pdu-1"}}`, []byte{0x01, 0x02, 0x03})
	response := invokeHandler(t, UplinkSMSAPIServiceLogic, http.MethodPost, contentType, body)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	var delivery models.SmsRecordDeliveryData
	if err := json.Unmarshal(response.Body.Bytes(), &delivery); err != nil {
		t.Fatal(err)
	}
	if delivery.SmsRecordId != "record-1" {
		t.Fatalf("smsRecordId = %q, want record-1", delivery.SmsRecordId)
	}
	if delivery.DeliveryStatus != models.SMS_DELIVERY_SMSF_ACCEPTED {
		t.Fatalf("deliveryStatus = %q, want %q", delivery.DeliveryStatus, models.SMS_DELIVERY_SMSF_ACCEPTED)
	}
}

func TestMtForwardSmsAPI(t *testing.T) {
	stored := mustJSON(map[string]interface{}{"supi": testSupi, "accessType": "3GPP_ACCESS"})
	setupHandlerTest(t, map[string]json.RawMessage{"SMSF:" + testSupi: stored})
	body, contentType := makeMultipartRequest(t,
		`{"smsPayload":{"contentId":"pdu-1"}}`, []byte{0x01, 0x02, 0x03})
	response := invokeHandler(t, MtForwardSmsAPIServiceLogic, http.MethodPost, contentType, body)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	mediaType, params, err := mime.ParseMediaType(response.Header().Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	if mediaType != "multipart/related" {
		t.Fatalf("response media type = %q, want multipart/related", mediaType)
	}

	reader := multipart.NewReader(response.Body, params["boundary"])
	part, err := reader.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	var delivery models.SmsDeliveryData
	if err = json.NewDecoder(part).Decode(&delivery); err != nil {
		t.Fatal(err)
	}
	if delivery.SmsPayload.ContentId != "smsf-delivery-report" {
		t.Fatalf("delivery report content ID = %q", delivery.SmsPayload.ContentId)
	}
	part, err = reader.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if got := normalizeContentID(part.Header.Get("Content-ID")); got != delivery.SmsPayload.ContentId {
		t.Fatalf("binary Content-ID = %q, JSON reference = %q", got, delivery.SmsPayload.ContentId)
	}
	binary, err := io.ReadAll(part)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(binary, []byte{0x01, 0x02, 0x03}) {
		t.Fatalf("binary report = %v, want echoed PDU placeholder", binary)
	}
}

func TestQueryServicesAPIRequest(t *testing.T) {
	var request *http.Request
	server := httptest.NewServer(h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request = r.Clone(context.Background())
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"operatorIdentifier":{"tenantId":"test-tenant","serviceID":"test-service"},"servicesInfo":{"SMSF":{"serviceNames":{"SMSF":"127.0.0.1:8080"}},"UDSF":{"serviceNames":{"UDSF":"127.0.0.1:8081"}}}}`)
	}), &http2.Server{}))
	defer server.Close()

	common.OperatorID = cfgModels.OperatorIdentifier{TenantID: "test-tenant", ServiceID: "test-service"}
	cfg := &baseClient.Config{BaseURL: server.URL + "/nnfcm-nfconfiguration/v2"}
	client, err := cfgClient.NewClient(common.NfcClient, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := queryServicesAPI(client); err != nil {
		t.Fatal(err)
	}
	if request == nil || request.URL.Path != "/nnfcm-nfconfiguration/v2/services" {
		t.Fatalf("NFCM path = %v", request)
	}
	nfTypes := strings.Join(request.URL.Query()["NfType"], ",")
	if !strings.Contains(nfTypes, string(cfgModels.NfTypeSmsf)) {
		t.Fatalf("NFCM NfType query = %q, expected SMSF", nfTypes)
	}
	if GCfgInfo.PeerAddrs[string(cfgModels.ServiceNameUdsf)] != "127.0.0.1:8081" {
		t.Fatalf("UDSF address from NFCM = %q", GCfgInfo.PeerAddrs[string(cfgModels.ServiceNameUdsf)])
	}
}

func TestGetTimerConfigRequestsSmsfCategory(t *testing.T) {
	var request *http.Request
	server := httptest.NewServer(h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request = r.Clone(context.Background())
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"operatorIdentifier":{"tenantId":"test-tenant","serviceID":"test-service"},"timers":{"SMSF":{"StatsCollectionInterval":20}}}`)
	}), &http2.Server{}))
	defer server.Close()

	common.OperatorID = cfgModels.OperatorIdentifier{TenantID: "test-tenant", ServiceID: "test-service"}
	cfg, err := cfgClient.NewClient(common.NfcClient, &baseClient.Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := getTimerConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if request == nil {
		t.Fatal("NFCM did not receive a timer configuration request")
	}
	if got := request.URL.Query()["timer-category"]; len(got) != 1 || got[0] != string(cfgModels.TimerCategorySmsf) {
		t.Fatalf("timer-category query = %v, want [%s]", got, cfgModels.TimerCategorySmsf)
	}
}

func TestDiscoverUdmFromNrfRequest(t *testing.T) {
	var request *http.Request
	server := httptest.NewServer(h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request = r.Clone(context.Background())
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"nfInstances":[{"nfServices":[{"serviceName":"nudm-sdm","fqdn":"udm.example.test"}]}]}`)
	}), &http2.Server{}))
	defer server.Close()

	GCfgInfo.PlmnIDs = []cfgModels.PlmnID{{Mcc: "001", Mnc: "01"}}
	SetUdmServiceAddr("")
	cfg := &baseClient.Config{BaseURL: server.URL + "/nnrfproxy-nf/v1"}
	nrfCli, err := nrfClient.NewClient(common.NrfProxyClient, cfg)
	if err != nil {
		t.Fatal(err)
	}
	gPeerNode.NrfProxyPeerInfo.Cli = nrfCli

	ctx := context.Background()
	address, err := discoverUdmFromNrf(&ctx, "nudm-sdm", "")
	if err != nil {
		t.Fatal(err)
	}
	if address != "udm.example.test" {
		t.Fatalf("UDM address = %q, want udm.example.test", address)
	}
	if request == nil || request.URL.Path != "/nnrfproxy-nf/v1/discover/nf-instances" {
		t.Fatalf("NRF path = %v", request)
	}
	query := request.URL.Query()
	if got := query.Get("requester-nf-type"); got != string(nrfModels.NfTypeSmsf) {
		t.Fatalf("requester-nf-type = %q", got)
	}
	if got := query.Get("target-nf-type"); got != string(nrfModels.NfTypeUdm) {
		t.Fatalf("target-nf-type = %q", got)
	}
	if got := query.Get("service-names"); got != "nudm-sdm" {
		t.Fatalf("service-names = %q", got)
	}
}
