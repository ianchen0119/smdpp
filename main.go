package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
)

// SM-DP+ server configuration
var (
	SMDP_HOST       = getEnv("SMDP_HOST", "localhost:8443")
	SMDP_ADDRESS    = getEnv("SMDP_ADDRESS", "testsmdpplus1.example.com")
	CERT_DIR        = getEnv("CERT_DIR", "./smdpp-data/certs")
	ASN1_HELPER_URL = getEnv("ASN1_HELPER_URL", "http://localhost:9999")
)

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	if os.Getenv("HTTP_TEST_MODE") == "1" {
		log.Println("Running in HTTP test mode (software eUICC simulation)")
		runHTTPTestMode()
		return
	}

	log.Println("Hardware mode not supported in this version")
}

// SoftEUICC represents a simulated eUICC for testing
type SoftEUICC struct {
	EID         string
	Certificate *x509.Certificate
	PrivateKey  *ecdsa.PrivateKey
	ECKAKey     *ecdsa.PrivateKey
	EUMCert     *x509.Certificate
}

// LoadSoftEUICC loads the test eUICC credentials
func LoadSoftEUICC(certDir string) (*SoftEUICC, error) {
	euicc := &SoftEUICC{}

	certPEM, err := os.ReadFile(certDir + "/eUICC/CERT_EUICC_ECDSA_NIST.pem")
	if err != nil {
		return nil, fmt.Errorf("failed to read eUICC cert: %w", err)
	}
	block, _ := pem.Decode(certPEM)
	euicc.Certificate, err = x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse eUICC cert: %w", err)
	}

	euicc.EID = euicc.Certificate.Subject.SerialNumber

	keyPEM, err := os.ReadFile(certDir + "/eUICC/SK_EUICC_ECDSA_NIST.pem")
	if err != nil {
		return nil, fmt.Errorf("failed to read eUICC key: %w", err)
	}
	block, _ = pem.Decode(keyPEM)
	key, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse eUICC key: %w", err)
	}
	euicc.PrivateKey = key

	eckaKeyPEM, err := os.ReadFile(certDir + "/eUICC/SK_EUICC_ECKA_NIST.pem")
	if err != nil {
		return nil, fmt.Errorf("failed to read ECKA key: %w", err)
	}
	block, _ = pem.Decode(eckaKeyPEM)
	eckaKey, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse ECKA key: %w", err)
	}
	euicc.ECKAKey = eckaKey

	eumCertPEM, err := os.ReadFile(certDir + "/eUICC/CERT_EUM_ECDSA_NIST.pem")
	if err != nil {
		return nil, fmt.Errorf("failed to read EUM cert: %w", err)
	}
	block, _ = pem.Decode(eumCertPEM)
	euicc.EUMCert, err = x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse EUM cert: %w", err)
	}

	return euicc, nil
}

// Sign creates an ECDSA signature in TR-03111 format
func (e *SoftEUICC) Sign(data []byte) ([]byte, error) {
	hash := sha256.Sum256(data)
	r, s, err := ecdsa.Sign(rand.Reader, e.PrivateKey, hash[:])
	if err != nil {
		return nil, err
	}

	sig := make([]byte, 64)
	rBytes := r.Bytes()
	sBytes := s.Bytes()
	copy(sig[32-len(rBytes):32], rBytes)
	copy(sig[64-len(sBytes):64], sBytes)
	return sig, nil
}

// GetOTPK returns the one-time public key in X9.62 uncompressed format
func (e *SoftEUICC) GetOTPK() []byte {
	pubKey := e.ECKAKey.PublicKey
	return elliptic.Marshal(pubKey.Curve, pubKey.X, pubKey.Y)
}

func runHTTPTestMode() {
	euicc, err := LoadSoftEUICC(CERT_DIR)
	if err != nil {
		log.Fatalf("Failed to load software eUICC: %v", err)
	}
	log.Printf("Loaded software eUICC with EID: %s", euicc.EID)

	httpClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}

	smdpURL := fmt.Sprintf("http://%s", SMDP_HOST)
	log.Printf("Connecting to SM-DP+ server at %s", smdpURL)
	log.Printf("Using ASN1 Helper at %s", ASN1_HELPER_URL)

	// === Step 1: InitiateAuthentication ===
	log.Println("\n=== Step 1: InitiateAuthentication ===")

	euiccInfo1, err := asn1Helper("/encode/euiccInfo1", map[string]interface{}{})
	if err != nil {
		log.Fatalf("Failed to encode EUICCInfo1: %v", err)
	}
	euiccInfo1Base64 := euiccInfo1["encoded"].(string)
	log.Printf("EUICCInfo1: %s", euiccInfo1Base64)

	euiccChallenge := make([]byte, 16)
	rand.Read(euiccChallenge)
	euiccChallengeB64 := base64.StdEncoding.EncodeToString(euiccChallenge)

	initAuthReq := map[string]string{
		"euiccChallenge": euiccChallengeB64,
		"euiccInfo1":     euiccInfo1Base64,
		"smdpAddress":    SMDP_ADDRESS,
	}

	resp, err := doES9Request(httpClient, smdpURL+"/gsma/rsp2/es9plus/initiateAuthentication", initAuthReq)
	if err != nil {
		log.Fatalf("InitiateAuthentication failed: %v", err)
	}

	var initAuthResp map[string]interface{}
	json.Unmarshal(resp, &initAuthResp)

	header := initAuthResp["header"].(map[string]interface{})
	status := header["functionExecutionStatus"].(map[string]interface{})
	if status["status"] != "Executed-Success" {
		log.Fatalf("InitiateAuthentication failed: %+v", status)
	}

	transactionId := initAuthResp["transactionId"].(string)
	serverSigned1B64 := initAuthResp["serverSigned1"].(string)
	log.Printf("✓ InitiateAuthentication succeeded, transactionId: %s", transactionId)

	serverSigned1, _ := base64.StdEncoding.DecodeString(serverSigned1B64)
	serverChallenge, err := extractServerChallenge(serverSigned1)
	if err != nil {
		log.Fatalf("Failed to extract serverChallenge: %v", err)
	}
	log.Printf("serverChallenge: %s", hex.EncodeToString(serverChallenge))

	// === Step 3: AuthenticateClient ===
	log.Println("\n=== Step 3: AuthenticateClient ===")

	euiccSigned1Resp, err := asn1Helper("/encode/euiccSigned1", map[string]interface{}{
		"transactionId":   transactionId,
		"serverAddress":   SMDP_ADDRESS,
		"serverChallenge": hex.EncodeToString(serverChallenge),
		"matchingId":      "TS48v1_A",
	})
	if err != nil {
		log.Fatalf("Failed to encode EuiccSigned1: %v", err)
	}

	euiccSigned1B64 := euiccSigned1Resp["encoded"].(string)
	euiccSigned1, _ := base64.StdEncoding.DecodeString(euiccSigned1B64)
	log.Printf("euiccSigned1 (%d bytes): %s", len(euiccSigned1), hex.EncodeToString(euiccSigned1))

	euiccSignature1, err := euicc.Sign(euiccSigned1)
	if err != nil {
		log.Fatalf("Failed to sign euiccSigned1: %v", err)
	}
	log.Printf("euiccSignature1: %s", hex.EncodeToString(euiccSignature1))

	authRespResult, err := asn1Helper("/encode/authenticateServerResponse", map[string]interface{}{
		"euiccSigned1":    hex.EncodeToString(euiccSigned1),
		"euiccSignature1": hex.EncodeToString(euiccSignature1),
	})
	if err != nil {
		log.Fatalf("Failed to encode AuthenticateServerResponse: %v", err)
	}

	authServerRespB64 := authRespResult["encoded"].(string)
	log.Printf("AuthenticateServerResponse length: %d", len(authServerRespB64))

	authClientReq := map[string]string{
		"transactionId":              transactionId,
		"authenticateServerResponse": authServerRespB64,
	}

	resp, err = doES9Request(httpClient, smdpURL+"/gsma/rsp2/es9plus/authenticateClient", authClientReq)
	if err != nil {
		log.Printf("AuthenticateClient request failed: %v", err)
		log.Printf("Response: %s", string(resp))
	}

	var authClientResp map[string]interface{}
	json.Unmarshal(resp, &authClientResp)

	if authClientResp["header"] != nil {
		header = authClientResp["header"].(map[string]interface{})
		status = header["functionExecutionStatus"].(map[string]interface{})
		if status["status"] == "Executed-Success" {
			log.Printf("✓ AuthenticateClient succeeded!")

			smdpSignature2B64 := authClientResp["smdpSignature2"].(string)
			smdpSignature2, _ := base64.StdEncoding.DecodeString(smdpSignature2B64)

			// === Step 4: GetBoundProfilePackage ===
			log.Println("\n=== Step 4: GetBoundProfilePackage ===")

			euiccOtpk := euicc.GetOTPK()
			log.Printf("euiccOtpk: %s", hex.EncodeToString(euiccOtpk))

			euiccSigned2Resp, err := asn1Helper("/encode/euiccSigned2", map[string]interface{}{
				"transactionId": transactionId,
				"euiccOtpk":     hex.EncodeToString(euiccOtpk),
			})
			if err != nil {
				log.Fatalf("Failed to encode EuiccSigned2: %v", err)
			}

			euiccSigned2B64 := euiccSigned2Resp["encoded"].(string)
			euiccSigned2, _ := base64.StdEncoding.DecodeString(euiccSigned2B64)
			log.Printf("euiccSigned2: %s", hex.EncodeToString(euiccSigned2))

			dataToSign := append(euiccSigned2, smdpSignature2...)
			euiccSignature2, err := euicc.Sign(dataToSign)
			if err != nil {
				log.Fatalf("Failed to sign euiccSigned2: %v", err)
			}

			prepRespResult, err := asn1Helper("/encode/prepareDownloadResponse", map[string]interface{}{
				"euiccSigned2":    hex.EncodeToString(euiccSigned2),
				"euiccSignature2": hex.EncodeToString(euiccSignature2),
			})
			if err != nil {
				log.Fatalf("Failed to encode PrepareDownloadResponse: %v", err)
			}

			prepDownloadRespB64 := prepRespResult["encoded"].(string)
			log.Printf("PrepareDownloadResponse encoded")

			getBPPReq := map[string]string{
				"transactionId":           transactionId,
				"prepareDownloadResponse": prepDownloadRespB64,
			}

			resp, err = doES9Request(httpClient, smdpURL+"/gsma/rsp2/es9plus/getBoundProfilePackage", getBPPReq)
			if err != nil {
				log.Printf("GetBoundProfilePackage request failed: %v", err)
				log.Printf("Response: %s", string(resp))
			}

			var getBPPResp map[string]interface{}
			json.Unmarshal(resp, &getBPPResp)

			if getBPPResp["header"] != nil {
				header = getBPPResp["header"].(map[string]interface{})
				status = header["functionExecutionStatus"].(map[string]interface{})
				if status["status"] == "Executed-Success" {
					log.Printf("✓ GetBoundProfilePackage succeeded!")

					if bpp, ok := getBPPResp["boundProfilePackage"].(string); ok {
						bppBytes, _ := base64.StdEncoding.DecodeString(bpp)
						log.Printf("BoundProfilePackage size: %d bytes", len(bppBytes))
					}

					log.Println("\n=== Step 5: Profile Installation (Simulated) ===")
					log.Printf("✓ Simulating successful profile installation...")

					log.Println("\n=== Step 6: HandleNotification ===")

					pirResult, err := asn1Helper("/encode/profileInstallationResult", map[string]interface{}{
						"transactionId":       transactionId,
						"notificationAddress": SMDP_ADDRESS,
						"success":             true,
					})
					if err != nil {
						log.Printf("Failed to encode ProfileInstallationResult: %v", err)
					} else {
						pirdB64 := pirResult["pirdEncoded"].(string)
						pird, _ := base64.StdEncoding.DecodeString(pirdB64)

						pirSignature, err := euicc.Sign(pird)
						if err != nil {
							log.Printf("Failed to sign PIRD: %v", err)
						} else {
							notification := buildNotification(pird, pirSignature)
							notificationB64 := base64.StdEncoding.EncodeToString(notification)

							handleNotifReq := map[string]string{
								"pendingNotification": notificationB64,
							}

							resp, err = doES9Request(httpClient, smdpURL+"/gsma/rsp2/es9plus/handleNotification", handleNotifReq)
							if err != nil {
								log.Printf("HandleNotification failed: %v", err)
							} else {
								log.Printf("✓ HandleNotification completed")
								log.Printf("Response: %s", string(resp))
							}
						}
					}
				} else {
					log.Printf("GetBoundProfilePackage failed: %+v", status)
				}
			}
		} else {
			log.Printf("AuthenticateClient failed: %+v", status)
			if statusCode, ok := status["statusCodeData"]; ok {
				log.Printf("Status code data: %+v", statusCode)
			}
		}
	} else {
		log.Printf("AuthenticateClient returned unexpected response: %s", string(resp))
	}

	log.Println("\n" + strings.Repeat("=", 60))
	log.Println("=== Software eUICC Simulation Complete ===")
	log.Println(strings.Repeat("=", 60))
}

func asn1Helper(path string, data map[string]interface{}) (map[string]interface{}, error) {
	jsonData, _ := json.Marshal(data)
	resp, err := http.Post(ASN1_HELPER_URL+path, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ASN1 helper error: %s", string(body))
	}

	var result map[string]interface{}
	json.Unmarshal(body, &result)
	return result, nil
}

func doES9Request(client *http.Client, url string, payload interface{}) ([]byte, error) {
	jsonData, _ := json.Marshal(payload)
	log.Printf("Request to %s", url)

	req, _ := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Admin-Protocol", "gsma/rsp/v2.0.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	log.Printf("Response status: %d", resp.StatusCode)

	if resp.StatusCode >= 400 {
		return body, fmt.Errorf("server returned status %d", resp.StatusCode)
	}

	return body, nil
}

func extractServerChallenge(serverSigned1 []byte) ([]byte, error) {
	pos := 0
	if serverSigned1[pos] != 0x30 {
		return nil, fmt.Errorf("expected SEQUENCE")
	}
	pos++
	_, lenBytes := decodeLength(serverSigned1[pos:])
	pos += lenBytes

	for pos < len(serverSigned1) {
		tag := serverSigned1[pos]
		pos++
		length, lenBytes := decodeLength(serverSigned1[pos:])
		pos += lenBytes

		if tag == 0x84 {
			return serverSigned1[pos : pos+length], nil
		}
		pos += length
	}
	return nil, fmt.Errorf("serverChallenge not found")
}

func decodeLength(data []byte) (int, int) {
	if data[0] < 128 {
		return int(data[0]), 1
	}
	numBytes := int(data[0] & 0x7f)
	length := 0
	for i := 0; i < numBytes; i++ {
		length = (length << 8) | int(data[1+i])
	}
	return length, 1 + numBytes
}

func encodeLength(length int) []byte {
	if length < 128 {
		return []byte{byte(length)}
	} else if length < 256 {
		return []byte{0x81, byte(length)}
	}
	return []byte{0x82, byte(length >> 8), byte(length)}
}

func buildNotification(pird, signature []byte) []byte {
	var builder bytes.Buffer
	builder.Write(pird)
	builder.Write([]byte{0x5f, 0x37, byte(len(signature))})
	builder.Write(signature)

	inner := builder.Bytes()
	pir := []byte{0x30}
	pir = append(pir, encodeLength(len(inner))...)
	pir = append(pir, inner...)

	outer := []byte{0xbf, 0x25}
	outer = append(outer, encodeLength(len(pir))...)
	outer = append(outer, pir...)

	return outer
}
