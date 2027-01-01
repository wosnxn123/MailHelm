// Send a single message with the Go standard library.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func required(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("missing %s", name)
	}
	return value
}

func send() error {
	body, err := json.Marshal(map[string]any{
		"from": required("MAILHELM_FROM"), "to": []string{required("MAILHELM_TO")},
		"subject": "Hello", "text": "MailHelm",
	})
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(required("MAILHELM_URL"), "/") + "/api/v1/send"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+required("MAILHELM_API_KEY"))
	req.Header.Set("Idempotency-Key", required("MAILHELM_IDEMPOTENCY_KEY"))
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("HTTP %s: %s", resp.Status, message)
	}
	_, err = io.Copy(os.Stdout, resp.Body)
	return err
}

func main() {
	if err := send(); err != nil {
		log.Fatal(err)
	}
}
