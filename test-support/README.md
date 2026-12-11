# SMSF local peer test

This runs the SMSF container with local mock NFCM (including Statistics), NRF proxy, UDSF, and UDM peers. The mock records every HTTP request and response as JSON in its container log. It uses synthetic data and does not connect to real NFCM/NRF/UDM/UDSF instances.

SMSF now includes `timer-category=SMSF` in its `/timer` query. The mock is permissive, so passing this mock test alone still does not prove that the real NFCM configuration is compatible.

Known limitation: the Go peer clients use HTTP/2 cleartext (h2c), while the
current Python mock server handles HTTP/1.1 only. A direct `urllib` request to
the mock can return `200`, but SMSF's h2c request can still fail with
`unexpected EOF`. Do not present this mock as a successful SMSF integration
test until the mock supports h2c or is replaced with an h2c-capable peer.

## Start

Run these commands from the `smsf` directory. They start only the mock and SMSF services on the existing `smsf-real_vingc_net` network:

```sh
docker compose -p smsf-real \
  -f ../Docker/docker-compose.yaml \
  -f test-support/smsf-mock-compose.yaml \
  up -d --build \
  smsf-mock-peers \
  service-enterprise1-slice1-smsf.ns-enterprise1.svc.cluster.local
```

The default SMSF image is `smsf:realtest-nfcmfix`. To use another local SMSF image, set `SMSF_IMAGE` for the command, for example:

```sh
SMSF_IMAGE=smsf:ver_5.4.2 docker compose -p smsf-real \
  -f ../Docker/docker-compose.yaml \
  -f test-support/smsf-mock-compose.yaml \
  up -d --build \
  smsf-mock-peers \
  service-enterprise1-slice1-smsf.ns-enterprise1.svc.cluster.local
```

Confirm the containers are running:

```sh
docker compose -p smsf-real \
  -f ../Docker/docker-compose.yaml \
  -f test-support/smsf-mock-compose.yaml ps
```

## See requests and responses

The mock log is the clearest view of what SMSF sends to its peers:

```sh
docker compose -p smsf-real \
  -f ../Docker/docker-compose.yaml \
  -f test-support/smsf-mock-compose.yaml \
  logs -f --tail=100 smsf-mock-peers
```

Each log entry includes `direction`, HTTP method, path/query, headers, body, and response status/body. SMS PDU content may be logged; use only synthetic subscriber and message data.

The SMSF application also writes its own log under `/home/coreData/ViNGC/logs/smsf/` on the host:

```sh
tail -f /home/coreData/ViNGC/logs/smsf/*.log
```

## Exercise all five APIs

Use the synthetic SUPI below. Activation creates state in the mock UDSF; run it before patch/send/deactivate. SMSF's OAM listener is mapped to host port `18080`; its SBI API listener is mapped to `18081`.

```sh
BASE=http://127.0.0.1:18081/nsmsf-sms/v2
SUPI=imsi-001010000000001
```

1. Activate SMS service (expected `201`):

```sh
curl -i -X PUT "$BASE/ue-contexts/$SUPI" \
  -H 'Content-Type: application/json' \
  -d '{"supi":"imsi-001010000000001","amfId":"123e4567-e89b-12d3-a456-426614174001","accessType":"3GPP_ACCESS"}'
```

2. Update the UE time zone (expected `204`):

```sh
curl -i -X PATCH "$BASE/ue-contexts/$SUPI" \
  -H 'Content-Type: application/json-patch+json' \
  -d '[{"op":"replace","path":"/ueTimeZone","value":"+05:30"}]'
```

3. Send an uplink SMS with a small synthetic PDU (expected `200`):

```sh
printf '\001\002\003' > /tmp/smsf-test-pdu.bin
curl -i -X POST "$BASE/ue-contexts/$SUPI/sendsms" \
  -F 'jsonData={"smsRecordId":"record-1","smsPayload":{"contentId":"pdu-1"}};type=application/json' \
  -F 'binaryPayload=@/tmp/smsf-test-pdu.bin;type=application/vnd.3gpp.sms;headers=Content-ID:<pdu-1>'
```

4. Send a downlink/MT SMS (expected `200`):

```sh
curl -i -X POST "$BASE/ue-contexts/$SUPI/send-mt-sms" \
  -F 'jsonData={"smsPayload":{"contentId":"pdu-1"}};type=application/json' \
  -F 'binaryPayload=@/tmp/smsf-test-pdu.bin;type=application/vnd.3gpp.sms;headers=Content-ID:<pdu-1>'
```

5. Deactivate SMS service (expected `204`):

```sh
curl -i -X DELETE "$BASE/ue-contexts/$SUPI"
```

Stop just these two containers when finished:

```sh
docker compose -p smsf-real \
  -f ../Docker/docker-compose.yaml \
  -f test-support/smsf-mock-compose.yaml \
  stop smsf-mock-peers service-enterprise1-slice1-smsf.ns-enterprise1.svc.cluster.local
```

These are integration-style tests against the real SMSF process and fake peers. They do not verify compatibility with real NFCM/NRF/UDM/UDSF.
