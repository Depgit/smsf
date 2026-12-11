# \DeactivationOfSMSServiceAPI

All URIs are relative to *https://example.com/nsmsf-sms/v2*

Method | HTTP request | Description
------------- | ------------- | -------------
[**SMServiceDeactivation**](DeactivationOfSMSServiceAPI.md#SMServiceDeactivation) | **Delete** /ue-contexts/{supi} | Deactivate SMS Service for a given UE



## SMServiceDeactivation

> SMServiceDeactivation(ctx, supi).IfMatch(ifMatch).Execute()

Deactivate SMS Service for a given UE

### Example

```go
package main

import (
	"context"
	"fmt"
	"os"
	openapiclient "github.com/GIT_USER_ID/GIT_REPO_ID/nsmsf"
)

func main() {
	supi := "supi_example" // string | Subscriber Permanent Identifier (SUPI)
	ifMatch := "ifMatch_example" // string | Validator for conditional requests, as described in IETF RFC 9110 (optional)

	configuration := openapiclient.NewConfiguration()
	apiClient := openapiclient.NewAPIClient(configuration)
	r, err := apiClient.DeactivationOfSMSServiceAPI.SMServiceDeactivation(context.Background(), supi).IfMatch(ifMatch).Execute()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error when calling `DeactivationOfSMSServiceAPI.SMServiceDeactivation``: %v\n", err)
		fmt.Fprintf(os.Stderr, "Full HTTP response: %v\n", r)
	}
}
```

### Path Parameters


Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
**ctx** | **context.Context** | context for authentication, logging, cancellation, deadlines, tracing, etc.
**supi** | **string** | Subscriber Permanent Identifier (SUPI) | 

### Other Parameters

Other parameters are passed through a pointer to a apiSMServiceDeactivationRequest struct via the builder pattern


Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------

 **ifMatch** | **string** | Validator for conditional requests, as described in IETF RFC 9110 | 

### Return type

 (empty response body)

### Authorization

[oAuth2ClientCredentials](../README.md#oAuth2ClientCredentials)

### HTTP request headers

- **Content-Type**: Not defined
- **Accept**: application/json, application/problem+json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints)
[[Back to Model list]](../README.md#documentation-for-models)
[[Back to README]](../README.md)

