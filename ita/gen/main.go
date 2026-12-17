//go:build ignore

// Generate the ita fixtures: sign the kind=0 event of each CASE with fixed test keys and write it to CASE-NNN/input/request.json.
// Run: go run ita/gen/main.go
// Fixed private keys -> deterministic public keys; although the signature contains a random aux, it is always a valid signature (CheckSignature passes).
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nbd-wtf/go-nostr"
)

const (
	skA = "0000000000000000000000000000000000000000000000000000000000000001"
	skB = "0000000000000000000000000000000000000000000000000000000000000002"
)

type reqEvent struct {
	ID        string     `json:"id"`
	Pubkey    string     `json:"pubkey"`
	CreatedAt int64      `json:"created_at"`
	Kind      int        `json:"kind"`
	Content   string     `json:"content"`
	Sig       string     `json:"sig"`
	Tags      [][]string `json:"tags"`
}

func sign(sk, content string, createdAt int64) reqEvent {
	ev := nostr.Event{Kind: 0, Content: content, CreatedAt: nostr.Timestamp(createdAt), Tags: nostr.Tags{}}
	if err := ev.Sign(sk); err != nil {
		panic(err)
	}
	tags := make([][]string, 0, len(ev.Tags))
	for _, t := range ev.Tags {
		tags = append(tags, []string(t))
	}
	return reqEvent{ID: ev.ID, Pubkey: ev.PubKey, CreatedAt: int64(ev.CreatedAt), Kind: ev.Kind, Content: ev.Content, Sig: ev.Sig, Tags: tags}
}

func writeReq(apiDir, caseID string, ev reqEvent) {
	body := map[string]any{"metadata": ev}
	b, _ := json.MarshalIndent(body, "", "  ")
	dir := filepath.Join("ita", apiDir, caseID, "input")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "request.json"), append(b, '\n'), 0o644); err != nil {
		panic(err)
	}
}

func main() {
	pkA, _ := nostr.GetPublicKey(skA)
	pkB, _ := nostr.GetPublicKey(skB)
	fmt.Println("pkA=", pkA)
	fmt.Println("pkB=", pkB)

	// ---- API-002 updateMyProfile (events are all signed by skA -> metadata.pubkey=pkA) ----
	const api2 = "API-002-updateMyProfile"
	writeReq(api2, "CASE-001", sign(skA, `{"name":"new-name","picture":"http://x/a.png"}`, 2000))
	writeReq(api2, "CASE-002", sign(skA, `{"name":"alice"}`, 1000))
	writeReq(api2, "CASE-003", sign(skA, `{"picture":"http://x/a.png"}`, 1000)) // name missing
	writeReq(api2, "CASE-004", sign(skA, `not-json`, 1000))                     // content is invalid JSON
	writeReq(api2, "CASE-005", sign(skA, `{"name":"alice"}`, 1000))             // the test does not send the header
	writeReq(api2, "CASE-006", sign(skA, `{"name":"alice"}`, 1000))             // the test uses the pkB header
	writeReq(api2, "CASE-007", sign(skA, `{"name":"alice"}`, 1000))             // brokenEngine
	writeReq(api2, "CASE-008", sign(skA, `{"name":"alice"}`, 1000))             // deadEngine

	// ---- API-001 createMyProfile ----
	const api1 = "API-001-createMyProfile"
	writeReq(api1, "CASE-001", sign(skA, `{"name":"nickname","picture":"http://x/a.png","about":"bio"}`, 1000))
	writeReq(api1, "CASE-002", sign(skA, `{"name":"nickname"}`, 1000)) // name only
	writeReq(api1, "CASE-003", sign(skA, `{"about":"x"}`, 1000))       // name missing
	writeReq(api1, "CASE-004", sign(skA, `not-json`, 1000))            // content is invalid JSON
	writeReq(api1, "CASE-005", sign(skA, `{"name":"nickname"}`, 1000)) // the test does not send the header
	writeReq(api1, "CASE-006", sign(skA, `{"name":"nickname"}`, 1000)) // the test uses the pkB header
	writeReq(api1, "CASE-007", sign(skA, `{"name":"nickname"}`, 1000)) // the user already exists
	writeReq(api1, "CASE-008", sign(skA, `{"name":"nickname"}`, 1000)) // brokenEngine
	writeReq(api1, "CASE-009", sign(skA, `{"name":"nickname"}`, 1000)) // deadEngine
	writeReq(api1, "CASE-010", sign(skA, `{"name":"nickname"}`, 1000)) // partialEngine
}
