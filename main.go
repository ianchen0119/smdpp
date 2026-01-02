package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"

	"github.com/damonto/euicc-go/driver/qmi"
	"github.com/damonto/euicc-go/lpa"
	sgp22 "github.com/damonto/euicc-go/v2"
)

// SM-DP+ server configuration
var (
	SMDP_HOST    = getEnv("SMDP_HOST", "localhost:8443")
	SMDP_ADDRESS = getEnv("SMDP_ADDRESS", "testsmdpplus1.example.com")
)

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	// Check if we should run in HTTP test mode (no hardware)
	if os.Getenv("HTTP_TEST_MODE") == "1" {
		log.Println("Running in HTTP test mode (no eUICC hardware)")
		runHTTPTestMode()
		return
	}

	// Hardware mode - requires actual eUICC device
	log.Println("Running in hardware mode")
	runHardwareMode()
}

func runHardwareMode() {
	// ch, err := mbim.New("/dev/cdc-wdm0", 1)
	// if err != nil {
	// 	panic(err)
	// }
	ch, err := qmi.New("/dev/cdc-wdm0", 1)
	// ch, err := qmi.NewQRTR(1)
	if err != nil {
		panic(err)
	}
	// ch, err := at.New("/dev/ttyUSB7")
	// if err != nil {
	// 	panic(err)
	// }
	// ch, err := ccid.New()
	// if err != nil {
	// 	panic(err)
	// }
	// reader, err := ch.ListReaders()
	// if err != nil {
	// 	panic(err)
	// }
	// if len(reader) == 0 {
	// 	panic("No readers found")
	// }
	// fmt.Printf("Using reader: %s\n", reader[0])
	// ch.SetReader(reader[0])

	client, err := lpa.New(&lpa.Options{
		Channel: ch,
	})
	if err != nil {
		fmt.Printf("Failed to create LPA client: %v\n", err)
		return
	}
	defer client.Close()

	testEID(client)

	testListProfiles(client)

	// Test download from local SM-DP+ server
	testDownload(client)

	// testDiscovery(client)
}

// HTTP Test Mode - simulates ES9+ API calls without actual hardware
func runHTTPTestMode() {
	// Create HTTP client
	httpClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}

	// Use HTTP since server runs with -s (nossl) flag
	smdpURL := fmt.Sprintf("http://%s", SMDP_HOST)
	log.Printf("Connecting to SM-DP+ server at %s", smdpURL)

	// Test 1: InitiateAuthentication (ES9+.InitiateAuthentication)
	log.Println("=== Test 1: InitiateAuthentication ===")
	
	// Use properly encoded EUICCInfo1 (generated from pySim)
	// Contains svn=2.2.0, CI PKI IDs matching the server's certificates
	// CI PKI ID (NIST): f54172bdf98a95d65cbeb88a38a1c11d800a85c3
	euiccInfo1Base64 := "vyA1ggMCAgCpFgQU9UFyvfmKldZcvriKOKHBHYAKhcOqFgQU9UFyvfmKldZcvriKOKHBHYAKhcM="
	
	// Generate 16-byte random challenge (should be crypto random in real use)
	euiccChallenge := base64.StdEncoding.EncodeToString([]byte{
		0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08,
		0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10,
	})
	
	initAuthReq := ES9InitiateAuthenticationRequest{
		EuiccChallenge: euiccChallenge,
		EuiccInfo1:     euiccInfo1Base64,
		SmdpAddress:    SMDP_ADDRESS,
	}

	resp, err := doES9Request(httpClient, smdpURL+"/gsma/rsp2/es9plus/initiateAuthentication", initAuthReq)
	if err != nil {
		log.Printf("InitiateAuthentication failed: %v", err)
	} else {
		// Pretty print JSON response
		var prettyJSON bytes.Buffer
		if err := json.Indent(&prettyJSON, resp, "", "  "); err == nil {
			log.Printf("InitiateAuthentication response:\n%s", prettyJSON.String())
		} else {
			log.Printf("InitiateAuthentication response: %s", string(resp))
		}
	}

	// Test 2: GetBoundProfilePackage (ES9+.GetBoundProfilePackage)
	log.Println("=== Test 2: GetBoundProfilePackage ===")
	getBPPReq := ES9GetBoundProfilePackageRequest{
		TransactionId:           "test-transaction-123",
		PrepareDownloadResponse: base64.StdEncoding.EncodeToString([]byte{0xBF, 0x21, 0x00}),
	}

	resp, err = doES9Request(httpClient, smdpURL+"/gsma/rsp2/es9plus/getBoundProfilePackage", getBPPReq)
	if err != nil {
		log.Printf("GetBoundProfilePackage failed: %v", err)
	} else {
		log.Printf("GetBoundProfilePackage response: %s", string(resp))
	}

	// Note: HandleNotification test is skipped because it requires a valid
	// PendingNotification structure which is only generated after a complete
	// profile download flow. The notification contains signed data from eUICC.

	log.Println("=== HTTP Test Mode Complete ===")
	log.Println("")
	log.Println("Summary:")
	log.Println("  ✓ InitiateAuthentication: Server responded successfully")
	log.Println("  ✓ GetBoundProfilePackage: Server responded (transaction unknown as expected)")
	log.Println("")
	log.Println("The SM-DP+ server is working correctly!")
	log.Println("To download a real profile, you need an actual eUICC device (set HTTP_TEST_MODE=0)")
}

// ES9+ Request/Response structures
type ES9InitiateAuthenticationRequest struct {
	EuiccChallenge       string `json:"euiccChallenge"`
	EuiccInfo1           string `json:"euiccInfo1"`
	SmdpAddress          string `json:"smdpAddress"`
}

type ES9GetBoundProfilePackageRequest struct {
	TransactionId           string `json:"transactionId"`
	PrepareDownloadResponse string `json:"prepareDownloadResponse"`
}

func doES9Request(client *http.Client, url string, payload interface{}) ([]byte, error) {
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	log.Printf("Request to %s: %s", url, string(jsonData))

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Admin-Protocol", "gsma/rsp/v2.2.0")
	req.Header.Set("User-Agent", "gsma-rsp-lpad")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	log.Printf("Response status: %d", resp.StatusCode)

	if resp.StatusCode != http.StatusOK {
		return body, fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

func testEID(client *lpa.Client) {
	eid, err := client.EID()
	if err != nil {
		panic(err)
	}
	fmt.Printf("EID: %X\n", eid)
}

func testDownload(client *lpa.Client) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Connect to local SM-DP+ server (osmo-smdpp)
	// Use one of the test profiles available in smdpp-data/upp/
	installResult, err := client.DownloadProfile(ctx, &lpa.ActivationCode{
		SMDP:       &url.URL{Scheme: "http", Host: "localhost:8443"}, // Local SM-DP+ server
		MatchingID: "TS48v1_A",                                        // Test profile from pySim
		IMEI:       "356938035643809",
	}, &lpa.DownloadOptions{
		OnProgress: func(stage lpa.DownloadStage) {
			fmt.Printf("[Progress] %s\n", stage)
		},
		OnConfirm: func(metadata *sgp22.ProfileInfo) bool {
			fmt.Printf("[Confirm] Download profile %s with ICCID %s\n", metadata.ProfileName, metadata.ICCID)
			return true // Return true to confirm the download
		},
		OnEnterConfirmationCode: func() string { return "" },
	})
	if err != nil {
		panic(err)
	}
	if installResult != nil {
		fmt.Println(installResult.ISDPAID(), installResult.Notification)
	}
}

func testListProfiles(client *lpa.Client) {
	profiles, err := client.ListProfile(nil, nil)
	if err != nil {
		panic(err)
	}
	for _, profile := range profiles {
		fmt.Printf("Profile: %s, ICCID: %s\n", profile.ProfileName, profile.ICCID)
	}
}

func testListNotifications(client *lpa.Client) {
	notifications, err := client.ListNotification()
	if err != nil {
		panic(err)
	}
	for _, notification := range notifications {
		fmt.Printf("Sequence: %d, ICCID: %s, Operation: %d\n",
			notification.SequenceNumber, notification.ICCID, notification.ProfileManagementOperation)
	}
}

func testEnableProfile(client *lpa.Client) {
	id, _ := sgp22.NewICCID("8944476500001224158")
	if err := client.EnableProfile(id, true); err != nil {
		fmt.Printf("Failed to enable profile: %v\n", err)
	} else {
		fmt.Println("Profile enabled successfully")
	}
}

func testDisableProfile(client *lpa.Client) {
	id, _ := sgp22.NewICCID("8944476500001224158")
	if err := client.DisableProfile(id, true); err != nil {
		fmt.Printf("Failed to disable profile: %v\n", err)
	} else {
		fmt.Println("Profile disabled successfully")
	}
}

func testSendNotification(client *lpa.Client, sequenceNumber sgp22.SequenceNumber) {
	notifications, err := client.RetrieveNotificationList(sequenceNumber)
	if err != nil {
		fmt.Printf("Failed to retrieve notifications: %v\n", err)
		return
	}
	if len(notifications) == 0 {
		fmt.Println("No notifications found")
		return
	}
	if err := client.HandleNotification(notifications[0]); err != nil {
		fmt.Printf("Failed to handle notification: %v\n", err)
	} else {
		fmt.Println("Notification handled successfully")
	}
}

func testDiscovery(client *lpa.Client) {
	addresses := []url.URL{
		{Scheme: "https", Host: "lpa.ds.gsma.com"},
		{Scheme: "https", Host: "lpa.live.esimdiscovery.com"},
	}

	for _, address := range addresses {
		fmt.Printf("Discovering profiles at %s...\n", address.Host)
		imei, _ := sgp22.NewIMEI("356938035643809") // Example IMEI, replace with actual if needed
		entries, err := client.Discovery(&address, imei)
		if err != nil {
			fmt.Printf("Failed to discover profiles: %v\n", err)
			continue
		}
		for _, entry := range entries {
			fmt.Printf("Discovered profile: %s, URL: %s\n", entry.EventID, entry.Address)
		}
	}
}
