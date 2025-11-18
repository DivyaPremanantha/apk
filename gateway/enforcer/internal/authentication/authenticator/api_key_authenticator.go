package authenticator

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/wso2/apk/gateway/enforcer/internal/dto"
	"github.com/wso2/apk/gateway/enforcer/internal/requestconfig"
)

// APIKeyAuthenticator is the main authenticator.
type APIKeyAuthenticator struct {
	mandatory bool
}

// NewAPIKeyAuthenticator creates a new APIKeyAuthenticator.
func NewAPIKeyAuthenticator(mandatory bool) *APIKeyAuthenticator {
	return &APIKeyAuthenticator{mandatory: mandatory}
}

const (
	// APIKeyAuthType is the APIKey authentication type.
	APIKeyAuthType = "apikey"
	// API key prefix
	APIKeyPrefix = "chk_"
	// Default API key header
	DefaultAPIKeyHeader = "api-key"
)

// Authenticate performs the authentication.
func (authenticator *APIKeyAuthenticator) Authenticate(rch *requestconfig.Holder) AuthenticationResponse {
	fmt.Println("=== API KEY AUTHENTICATOR CALLED ===")
	
	// Try direct API key validation from headers first
	if apiKey := authenticator.getAPIKeyFromRequest(rch); apiKey != "" {
		fmt.Printf("Found API key in headers: %s\n", maskAPIKey(apiKey))
		
		// Validate API key format (starts with chk_ and has minimum length)
		if authenticator.isValidAPIKeyFormat(apiKey) {
			fmt.Println("API key format is valid, attempting to validate...")
			
			// Decode and validate the API key
			if keyData, err := authenticator.decodeAPIKey(apiKey); err == nil {
				fmt.Printf("Decoded API key data: %+v\n", keyData)
				
				// Validate checksum
				if !authenticator.validateChecksum(apiKey, keyData) {
					fmt.Println("API key checksum validation failed")
					return AuthenticationResponse{
						Authenticated:               false,
						MandatoryAuthentication:     authenticator.mandatory,
						ErrorCode:                   InvalidCredentials,
						ErrorMessage:                "Invalid API key checksum",
						ContinueToNextAuthenticator: false,
					}
				}
				
				// Extract key information from decoded data
				keyType := "PRODUCTION" // Default
				if kt, ok := keyData["keytype"].(string); ok {
					keyType = kt
				} else if kt, ok := keyData["type"].(string); ok {
					keyType = kt
				}
				
				// Extract application UUID (required for subscription validation)
				var appInfo *dto.ApplicationInfo
				if appUUID, ok := keyData["applicationUUID"].(string); ok && appUUID != "" {
					appInfo = &dto.ApplicationInfo{
						UUID: appUUID,
					}
				} else if appID, ok := keyData["applicationId"].(float64); ok {
					appInfo = &dto.ApplicationInfo{
						ID:   appID,
						UUID: "", // Will need to look up by ID
					}
				}
				
				// If no application info found, authentication fails
				if appInfo == nil {
					fmt.Println("API key missing application information")
					return AuthenticationResponse{
						Authenticated:               false,
						MandatoryAuthentication:     authenticator.mandatory,
						ErrorCode:                   InvalidCredentials,
						ErrorMessage:                "Invalid API key - missing application info",
						ContinueToNextAuthenticator: false,
					}
				}
				
				apiKeyInfo := dto.APIKeyAuthenticationInfo{
					Keytype:     keyType,
					Application: appInfo,
					Valid:       true,
				}
				
				// Set authentication info
				rch.APIKeyAuthenticationInfo = &apiKeyInfo
				rch.AuthenticatedAuthenticationType = APIKeyAuthType
				
				fmt.Printf("API key authentication successful - KeyType: %s, AppUUID: %s\n", keyType, appInfo.UUID)
				
				return AuthenticationResponse{
					Authenticated:               true,
					MandatoryAuthentication:     authenticator.mandatory,
					ContinueToNextAuthenticator: false,
				}
			} else {
				fmt.Printf("Failed to decode API key: %v\n", err)
				return AuthenticationResponse{
					Authenticated:               false,
					MandatoryAuthentication:     authenticator.mandatory,
					ErrorCode:                   InvalidCredentials,
					ErrorMessage:                "Invalid API key format",
					ContinueToNextAuthenticator: false,
				}
			}
		} else {
			fmt.Println("API key format is invalid")
		}
	}
	
	// Fall back to external processing metadata authentication
	if rch != nil && rch.ExternalProcessingEnvoyMetadata != nil && rch.ExternalProcessingEnvoyMetadata.AuthenticationData != nil {
		if rch.ExternalProcessingEnvoyMetadata.AuthenticationData.SucessData != nil && len(rch.ExternalProcessingEnvoyMetadata.AuthenticationData.SucessData) > 0 {
			apiKeyAuthenticationSucessData, exists := rch.ExternalProcessingEnvoyMetadata.AuthenticationData.SucessData["apikey-payload"]
			if exists {
				apiKeyInfo := extractAPIKeyAuthenticationInfo(apiKeyAuthenticationSucessData, nil)
				rch.APIKeyAuthenticationInfo = &apiKeyInfo
				rch.AuthenticatedAuthenticationType = APIKeyAuthType
				return AuthenticationResponse{Authenticated: true, MandatoryAuthentication: authenticator.mandatory, ContinueToNextAuthenticator: false}
			}
		} else if rch.ExternalProcessingEnvoyMetadata.AuthenticationData.FailedData != nil && len(rch.ExternalProcessingEnvoyMetadata.AuthenticationData.FailedData) > 0 {
			apiKeyAuthenticationFailedData, exists := rch.ExternalProcessingEnvoyMetadata.AuthenticationData.FailedData["apikey-failed"]
			if exists {
				apiKeyInfo := extractAPIKeyAuthenticationInfo(nil, apiKeyAuthenticationFailedData)
				rch.APIKeyAuthenticationInfo = &apiKeyInfo
				rch.AuthenticatedAuthenticationType = APIKeyAuthType
				return AuthenticationResponse{Authenticated: false, MandatoryAuthentication: authenticator.mandatory, ErrorCode: InvalidCredentials, ErrorMessage: InvalidCredentialsMessage, ContinueToNextAuthenticator: false}
			}
		}

	}
	return AuthenticationResponse{Authenticated: false, MandatoryAuthentication: authenticator.mandatory, ErrorCode: MissingCredentials, ErrorMessage: MissingCredentialsMesage, ContinueToNextAuthenticator: !authenticator.mandatory}
}

func extractAPIKeyAuthenticationInfo(authenticationData *dto.AuthenticationSuccessData, authenticationFailureData *dto.AuthenticationFailureData) dto.APIKeyAuthenticationInfo {
	apiKeyAuthenticationInfo := dto.APIKeyAuthenticationInfo{}
	if authenticationData != nil {
		keyType, exists := authenticationData.Claims["keytype"]
		if exists {
			if keyTypeStr, ok := keyType.(string); ok {
				apiKeyAuthenticationInfo.Keytype = keyTypeStr
			}
		}
		issuedTime, exists := authenticationData.Claims["iat"]
		if exists {
			if issuedTimeFloat, ok := issuedTime.(float64); ok {
				apiKeyAuthenticationInfo.IssuedTime = int64(issuedTimeFloat)
			}
		}
		expiryTime, exists := authenticationData.Claims["exp"]
		if exists {
			if expiryTimeFloat, ok := expiryTime.(float64); ok {
				apiKeyAuthenticationInfo.ExpiryTime = int64(expiryTimeFloat)
			}
		}
		permittedIP, exists := authenticationData.Claims["permittedIP"]
		if exists {
			if permittedIPStr, ok := permittedIP.(string); ok {
				apiKeyAuthenticationInfo.PermittedIP = strings.Split(permittedIPStr, ",")
			}
		}
		permittedReferer, exists := authenticationData.Claims["permittedReferer"]
		if exists {
			if permittedRefererStr, ok := permittedReferer.(string); ok {
				apiKeyAuthenticationInfo.PermittedReferer = strings.Split(permittedRefererStr, ",")
			}
		}
		application := authenticationData.Claims["application"]
		if application != nil {
			if applicationMap, ok := application.(map[string]interface{}); ok {
				apiKeyAuthenticationInfo.Application = &dto.ApplicationInfo{
					ID:   applicationMap["id"].(float64),
					UUID: applicationMap["uuid"].(string),
				}
			}
		}
	} else if authenticationFailureData != nil {
		apiKeyAuthenticationInfo.Valid = false
		apiKeyAuthenticationInfo.ValidationCode = authenticationFailureData.Code
		apiKeyAuthenticationInfo.ValidationMessage = authenticationFailureData.Message
	}
	return apiKeyAuthenticationInfo
}

// getAPIKeyFromRequest extracts the API key from request headers
func (authenticator *APIKeyAuthenticator) getAPIKeyFromRequest(rch *requestconfig.Holder) string {
	if rch == nil || rch.Request == nil || rch.Request.GetRequestHeaders() == nil || 
	   rch.Request.GetRequestHeaders().GetHeaders() == nil || 
	   rch.Request.GetRequestHeaders().GetHeaders().Headers == nil {
		return ""
	}
	
	// Check for API key in common headers
	apiKeyHeaders := []string{DefaultAPIKeyHeader, "x-api-key", "apikey"}
	
	for _, header := range rch.Request.GetRequestHeaders().GetHeaders().Headers {
		headerKey := strings.ToLower(header.Key)
		for _, apiKeyHeader := range apiKeyHeaders {
			if headerKey == apiKeyHeader {
				return string(header.RawValue)
			}
		}
	}
	
	return ""
}

// isValidAPIKeyFormat validates the API key format
func (authenticator *APIKeyAuthenticator) isValidAPIKeyFormat(apiKey string) bool {
	// API key should start with chk_ and be at least 10 characters
	return strings.HasPrefix(apiKey, APIKeyPrefix) && len(apiKey) > 10
}

// validateChecksum validates the API key checksum (last 6 characters)
func (authenticator *APIKeyAuthenticator) validateChecksum(apiKey string, keyData map[string]interface{}) bool {
	if len(apiKey) < 11 {
		return false
	}
	
	// Extract the checksum from the API key (last 6 characters)
	providedChecksum := apiKey[len(apiKey)-6:]
	
	// Get the encoded data section (between prefix and checksum)
	encodedData := apiKey[4 : len(apiKey)-6]
	
	// Calculate expected checksum from the encoded data
	// The checksum should be the first 6 characters of the SHA-256 hash of the encoded data
	hash := sha256.Sum256([]byte(encodedData))
	expectedChecksum := hex.EncodeToString(hash[:])[:6]
	
	fmt.Printf("Checksum validation - Provided: %s, Expected: %s\n", providedChecksum, expectedChecksum)
	
	return providedChecksum == expectedChecksum
}

// decodeAPIKey decodes the API key and returns the key data
func (authenticator *APIKeyAuthenticator) decodeAPIKey(apiKey string) (map[string]interface{}, error) {
	// API key format: chk_<base64_encoded_data><6_char_checksum>
	// Remove prefix (4 chars) and checksum (6 chars)
	if len(apiKey) < 11 {
		return nil, fmt.Errorf("API key too short")
	}
	
	encodedData := apiKey[4 : len(apiKey)-6]
	
	// Base64 decode
	decodedBytes, err := base64.StdEncoding.DecodeString(encodedData)
	if err != nil {
		return nil, fmt.Errorf("failed to decode API key: %w", err)
	}
	
	// Parse JSON
	var keyData map[string]interface{}
	if err := json.Unmarshal(decodedBytes, &keyData); err != nil {
		return nil, fmt.Errorf("failed to parse API key data: %w", err)
	}
	
	return keyData, nil
}

// maskAPIKey masks the API key for logging
func maskAPIKey(apiKey string) string {
	if len(apiKey) <= 10 {
		return "***"
	}
	return apiKey[:4] + "..." + apiKey[len(apiKey)-6:]
}

// generateAPIKeyHash generates a SHA256 hash of the API key
func generateAPIKeyHash(apiKey string) string {
	hash := sha256.Sum256([]byte(apiKey))
	return hex.EncodeToString(hash[:])
}
